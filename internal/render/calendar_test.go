package render_test

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	internalmodel "github.com/agoodkind/stats/internal/model"
	"github.com/agoodkind/stats/internal/render"
)

var blockHeightPattern = regexp.MustCompile(`class="day l\d".*?v([\d.]+)L`)

func TestContributionImagesShowEveryDay(t *testing.T) {
	temporaryDirectory := t.TempDir()
	t.Chdir(temporaryDirectory)
	start := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	counts := []int{0, 1, 4, 100, 25, 0, 9, 16}
	calendar := internalmodel.ContributionCalendar{Weeks: 2}
	activeDays := 0

	for index, count := range counts {
		level := 0
		if count > 0 {
			level = 1
			activeDays++
		}

		calendar.Days = append(
			calendar.Days,
			internalmodel.ContributionDay{
				Date:    start.AddDate(0, 0, index),
				Week:    index / 7,
				Weekday: index % 7,
				Count:   count,
				Level:   level,
			},
		)
	}

	summary := internalmodel.StatsSummary{
		Overview: internalmodel.OverviewStats{Name: `A <script> & "Owner"`},
		Calendar: calendar,
	}
	if err := render.WriteSVGs(summary, render.Options{LanguagesCompression: "sqrt"}); err != nil {
		t.Fatalf("WriteSVGs returned error: %v", err)
	}

	graph := readWideSVG(t, temporaryDirectory, "contributions_3d.svg")
	if !strings.Contains(graph, "Jan 4, 2026 to Jan 11, 2026") ||
		!strings.Contains(graph, "A &lt;script&gt; &amp;") {
		t.Fatalf("3D graph does not show the escaped name and date range: %s", graph)
	}

	blocks := blockHeightPattern.FindAllStringSubmatch(graph, -1)
	if len(blocks) != len(counts) {
		t.Fatalf("3D graph has %d blocks, want %d", len(blocks), len(counts))
	}

	heights := make([]float64, 0, len(blocks))
	for _, block := range blocks {
		height, err := strconv.ParseFloat(block[1], 64)
		if err != nil {
			t.Fatalf("parse block height %q: %v", block[1], err)
		}

		heights = append(heights, height)
	}

	for first := range counts {
		for second := range counts {
			if counts[first] > counts[second] && heights[first] <= heights[second] {
				t.Fatalf(
					"block heights %v do not increase with contribution counts %v",
					heights,
					counts,
				)
			}
		}
	}

	snakeGraph := readWideSVG(t, temporaryDirectory, "snake.svg")
	if eaten := strings.Count(snakeGraph, `class="s e l1"`); eaten != activeDays {
		t.Fatalf("snake eats %d days, want %d", eaten, activeDays)
	}

	if segments := strings.Count(snakeGraph, `class="snake"`); segments != 4 {
		t.Fatalf("snake has %d squares, want 4", segments)
	}

	if !strings.Contains(snakeGraph, "prefers-reduced-motion: reduce") {
		t.Fatal("snake does not stop for visitors who reduce motion")
	}
}

func readWideSVG(t *testing.T, directory string, filename string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(directory, "generated", filename))
	if err != nil {
		t.Fatalf("read generated SVG %s: %v", filename, err)
	}

	var document renderedSVG
	if err := xml.Unmarshal(contents, &document); err != nil {
		t.Fatalf("decode generated SVG %s: %v", filename, err)
	}

	if document.ID != "gh-dark-mode-only" || document.Width != 834 || document.Height <= 0 {
		t.Fatalf("generated SVG %s has invalid dimensions or root: %+v", filename, document)
	}

	return string(contents)
}
