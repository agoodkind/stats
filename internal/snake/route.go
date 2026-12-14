// Package snake plans a looping path that eats every contribution day on the
// calendar grid.
package snake

import (
	"errors"
	"slices"
)

// Length is the number of grid squares that the snake occupies.
const Length = 4

var errNoPath = errors.New("no path to the next snake square")

// Point is a square on the calendar grid. X is the week and Y is the weekday.
type Point struct {
	X int
	Y int
}

type direction Point

var (
	rightward = direction{X: 1, Y: 0}
	downward  = direction{X: 0, Y: 1}
	leftward  = direction{X: -1, Y: 0}
	upward    = direction{X: 0, Y: -1}
)

type pose struct {
	head    Point
	heading direction
}

type planner struct {
	weeks    int
	weekdays int
}

// Route returns the head position of the snake at each step of a closed loop.
//
// The snake starts outside the grid and repeatedly takes the shortest path to
// the nearest uneaten square in food. It then returns to its first position.
// The last position is one step from the first one, and body square k follows
// the head by k steps. Route returns an error when food contains a square
// outside the grid.
//
// For example:
//
//	route, err := snake.Route(1, 1, []snake.Point{{X: 0, Y: 0}})
//	if err != nil {
//		return err
//	}
//	fmt.Println(route[0]) // Output: {-1 -1}
func Route(weeks int, weekdays int, food []Point) ([]Point, error) {
	plan := planner{weeks: weeks, weekdays: weekdays}

	remaining := make(map[Point]struct{}, len(food))
	for _, square := range food {
		remaining[square] = struct{}{}
	}

	start := pose{head: Point{X: -1, Y: -1}, heading: rightward}
	route := []Point{start.head}
	current := start

	for len(remaining) > 0 {
		steps, err := plan.shortestPath(
			current,
			func(candidate pose) bool {
				_, found := remaining[candidate.head]

				return found
			},
		)
		if err != nil {
			return nil, err
		}

		for _, step := range steps {
			delete(remaining, step.head)
			route = append(route, step.head)
		}

		current = steps[len(steps)-1]
	}

	if len(route) == 1 {
		return route, nil
	}

	first := headingBetween(route[0], route[1])
	steps, err := plan.shortestPath(
		current,
		func(candidate pose) bool {
			return candidate.head == start.head && candidate.heading != first.reversed()
		},
	)
	if err != nil {
		return nil, err
	}

	for _, step := range steps[:len(steps)-1] {
		route = append(route, step.head)
	}

	return route, nil
}

// shortestPath runs a breadth-first search over head positions and headings.
// A grid path needs an even number of steps to return to the same square. A
// snake of four squares can therefore cross its own body only by reversing.
// The search skips the reversed heading.
func (plan planner) shortestPath(from pose, isGoal func(pose) bool) ([]pose, error) {
	previous := map[pose]pose{from: from}
	queue := []pose{from}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, heading := range current.heading.options() {
			next := pose{
				head:    Point{X: current.head.X + heading.X, Y: current.head.Y + heading.Y},
				heading: heading,
			}
			if _, visited := previous[next]; visited || !plan.contains(next.head) {
				continue
			}

			previous[next] = current
			if isGoal(next) {
				return collectPath(previous, from, next), nil
			}

			queue = append(queue, next)
		}
	}

	return nil, errNoPath
}

// contains allows one square outside each edge of the calendar.
func (plan planner) contains(square Point) bool {
	return square.X >= -1 && square.X <= plan.weeks &&
		square.Y >= -1 && square.Y <= plan.weekdays
}

func collectPath(previous map[pose]pose, from pose, goal pose) []pose {
	path := []pose{goal}
	for current := previous[goal]; current != from; current = previous[current] {
		path = append(path, current)
	}

	slices.Reverse(path)

	return path
}

func headingBetween(from Point, next Point) direction {
	return direction{X: next.X - from.X, Y: next.Y - from.Y}
}

func (heading direction) reversed() direction {
	return direction{X: -heading.X, Y: -heading.Y}
}

// options lists the current heading first, which keeps the path straight when
// several routes have the same length.
func (heading direction) options() []direction {
	choices := []direction{heading}

	for _, candidate := range []direction{rightward, downward, leftward, upward} {
		if candidate != heading && candidate != heading.reversed() {
			choices = append(choices, candidate)
		}
	}

	return choices
}
