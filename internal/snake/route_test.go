package snake_test

import (
	"testing"

	"github.com/agoodkind/stats/internal/snake"
)

const (
	weeks    = 53
	weekdays = 7
)

func TestRouteEatsEveryDayInOneSafeLoop(t *testing.T) {
	var full, sparse []snake.Point

	for week := range weeks {
		for weekday := range weekdays {
			square := snake.Point{X: week, Y: weekday}
			full = append(full, square)
			if (week*5+weekday*3)%11 == 0 {
				sparse = append(sparse, square)
			}
		}
	}

	for name, food := range map[string][]snake.Point{
		"full year":    full,
		"sparse year":  sparse,
		"first square": {{X: 0, Y: 0}},
		"last square":  {{X: weeks - 1, Y: weekdays - 1}},
	} {
		t.Run(
			name,
			func(t *testing.T) {
				route, err := snake.Route(weeks, weekdays, food)
				if err != nil {
					t.Fatalf("Route returned error: %v", err)
				}

				visited := make(map[snake.Point]bool, len(route))
				for step, head := range route {
					visited[head] = true
					next := route[(step+1)%len(route)]
					if distance(head, next) != 1 {
						t.Fatalf("step %d jumps from %+v to %+v", step, head, next)
					}

					body := make(map[snake.Point]bool, snake.Length)
					for segment := range snake.Length {
						body[route[(step-segment+len(route))%len(route)]] = true
					}

					if len(body) != snake.Length {
						t.Fatalf("snake crosses itself at step %d near %+v", step, head)
					}
				}

				for _, square := range food {
					if !visited[square] {
						t.Fatalf("snake does not eat %+v", square)
					}
				}
			},
		)
	}
}

func TestRouteStaysStillWithoutFood(t *testing.T) {
	route, err := snake.Route(weeks, weekdays, nil)
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}

	if len(route) != 1 {
		t.Fatalf("route length = %d, want only the first position", len(route))
	}
}

func distance(from snake.Point, next snake.Point) int {
	horizontal := from.X - next.X
	vertical := from.Y - next.Y

	return horizontal*horizontal + vertical*vertical
}
