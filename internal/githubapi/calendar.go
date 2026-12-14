package githubapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	internalmodel "github.com/agoodkind/stats/internal/model"
)

var (
	errCalendarResponse = errors.New("graphql error")
	errUnknownLevel     = errors.New("unknown contribution level")
)

type contributionCalendarResponse struct {
	User struct {
		ContributionsCollection struct {
			ContributionCalendar struct {
				Weeks []contributionWeekNode `json:"weeks"`
			} `json:"contributionCalendar"`
		} `json:"contributionsCollection"`
	} `json:"user"`
}

type contributionWeekNode struct {
	ContributionDays []contributionDayNode `json:"contributionDays"`
}

type contributionDayNode struct {
	Date              string            `json:"date"`
	Weekday           int               `json:"weekday"`
	ContributionCount int               `json:"contributionCount"`
	ContributionLevel contributionLevel `json:"contributionLevel"`
}

type contributionLevel string

const (
	levelNone           contributionLevel = "NONE"
	levelFirstQuartile  contributionLevel = "FIRST_QUARTILE"
	levelSecondQuartile contributionLevel = "SECOND_QUARTILE"
	levelThirdQuartile  contributionLevel = "THIRD_QUARTILE"
	levelFourthQuartile contributionLevel = "FOURTH_QUARTILE"
)

// FetchContributionCalendar returns the actor's contributions for each day of
// the last year.
//
// Each day includes its week and weekday position on the GitHub contribution
// graph and a level from 0 to 4. It returns an error when GitHub rejects the
// request or sends a date or level that it cannot read.
//
// For example:
//
//	calendar, err := client.FetchContributionCalendar(ctx)
//	if err != nil {
//		return err
//	}
//	fmt.Println(calendar.Weeks) // Output: 53
func (client *Client) FetchContributionCalendar(
	ctx context.Context,
) (internalmodel.ContributionCalendar, error) {
	query, err := loadGraphQLQuery("queries/contribution_calendar.graphql")
	if err != nil {
		return internalmodel.ContributionCalendar{}, err
	}

	variables, err := marshalVariables(loginVariables{Login: client.actor})
	if err != nil {
		return internalmodel.ContributionCalendar{}, err
	}

	envelope, err := client.doGraphQL(ctx, query, variables)
	if err != nil {
		slog.ErrorContext(ctx, "fetch contribution calendar", "error", err)

		return internalmodel.ContributionCalendar{}, fmt.Errorf(
			"fetch contribution calendar: %w",
			err,
		)
	}

	if len(envelope.Errors) > 0 {
		return internalmodel.ContributionCalendar{}, fmt.Errorf(
			"%w: %s",
			errCalendarResponse,
			envelope.Errors[0].Message,
		)
	}

	var data contributionCalendarResponse
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		slog.ErrorContext(ctx, "decode contribution calendar", "error", err)

		return internalmodel.ContributionCalendar{}, fmt.Errorf(
			"decode contribution calendar: %w",
			err,
		)
	}

	return mapContributionCalendar(data.User.ContributionsCollection.ContributionCalendar.Weeks)
}

func mapContributionCalendar(
	weeks []contributionWeekNode,
) (internalmodel.ContributionCalendar, error) {
	calendar := internalmodel.ContributionCalendar{Weeks: len(weeks), Days: nil}

	for weekIndex, week := range weeks {
		for _, day := range week.ContributionDays {
			date, err := time.Parse(time.DateOnly, day.Date)
			if err != nil {
				slog.Error("parse contribution date", "date", day.Date, "error", err)

				return internalmodel.ContributionCalendar{}, fmt.Errorf(
					"parse contribution date %q: %w",
					day.Date,
					err,
				)
			}

			level, err := day.ContributionLevel.number()
			if err != nil {
				return internalmodel.ContributionCalendar{}, err
			}

			calendar.Days = append(
				calendar.Days,
				internalmodel.ContributionDay{
					Date:    date,
					Week:    weekIndex,
					Weekday: day.Weekday,
					Count:   day.ContributionCount,
					Level:   level,
				},
			)
		}
	}

	return calendar, nil
}

func (level contributionLevel) number() (int, error) {
	levels := []contributionLevel{
		levelNone,
		levelFirstQuartile,
		levelSecondQuartile,
		levelThirdQuartile,
		levelFourthQuartile,
	}
	for number, candidate := range levels {
		if level == candidate {
			return number, nil
		}
	}

	err := fmt.Errorf("%w: %q", errUnknownLevel, string(level))
	slog.Error("read contribution level", "error", err)

	return 0, err
}
