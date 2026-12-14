package render

import (
	"fmt"
	"html"
	"log/slog"
	"math"
	"strings"

	internalmodel "github.com/agoodkind/stats/internal/model"
	internalsnake "github.com/agoodkind/stats/internal/snake"
)

const (
	// wideWidth matches two card columns and the space between them.
	wideWidth   = 2*columnWidth + 4
	weekdays    = 7
	darkSVGRule = "#gh-dark-mode-only:target "
)

// contributionPalette lists one color for each GitHub contribution level.
type contributionPalette [5]string

var (
	lightPalette = contributionPalette{"#ebedf0", "#9be9a8", "#40c463", "#30a14e", "#216e39"}
	darkPalette  = contributionPalette{"#161b22", "#0e4429", "#006d32", "#26a641", "#39d353"}
)

// The 3D graph draws each day as a block on a slanted grid. One week moves
// right and down, and one weekday moves left and down.
const (
	blockWeekX    = 13.4
	blockWeekY    = 4.0
	blockWeekdayX = -10.0
	blockWeekdayY = 6.5
	// blockSize leaves a gap between neighboring blocks.
	blockSize       = 0.86
	blockFloor      = 2.5
	blockMaxHeight  = 90.0
	blockOriginX    = 97.0
	blockOriginY    = 112.0
	blockBottom     = 24.0
	frontFaceShade  = 0.78
	sideFaceShade   = 0.58
	hexColorFormat  = "#%02x%02x%02x"
	dateLabelFormat = "Jan 2, 2006"
	titleInset      = 26
)

func openWideSVG(builder *strings.Builder, height int, style string) {
	fmt.Fprintf(
		builder,
		`<svg id="gh-dark-mode-only" width="%d" height="%d" viewBox="0 0 %d %d" xmlns="http://www.w3.org/2000/svg">`,
		wideWidth,
		height,
		wideWidth,
		height,
	)
	builder.WriteString("\n<style>\n")
	builder.WriteString(
		".background { fill: white; stroke: rgb(225, 228, 232); stroke-width: 1px; }\n" +
			darkSVGRule + ".background { fill: #0d1117; stroke-width: 0.5px; }\n",
	)
	builder.WriteString(style)
	fmt.Fprintf(
		builder,
		"</style>\n<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"6\" class=\"background\" />\n",
		cardMargin,
		cardMargin,
		wideWidth-2*cardMargin,
		height-2*cardMargin,
	)
}

// renderContributions3D draws one block for each day, from back to front.
func renderContributions3D(name string, calendar internalmodel.ContributionCalendar) string {
	busiest := 0

	for _, day := range calendar.Days {
		busiest = max(busiest, day.Count)
	}

	height := int(
		math.Ceil(
			blockOriginY + float64(
				calendar.Weeks,
			)*blockWeekY + weekdays*blockWeekdayY + blockBottom,
		),
	)

	var builder strings.Builder
	openWideSVG(&builder, height, blockStyle())
	fmt.Fprintf(
		&builder,
		"<text x=\"%d\" y=\"36\" class=\"title\">%s&#39;s Contributions</text>\n",
		titleInset,
		html.EscapeString(strings.TrimSpace(name)),
	)

	if len(calendar.Days) > 0 {
		first := calendar.Days[0].Date.Format(dateLabelFormat)
		last := calendar.Days[len(calendar.Days)-1].Date.Format(dateLabelFormat)
		fmt.Fprintf(
			&builder,
			"<text x=\"%d\" y=\"36\" class=\"dates\">%s to %s</text>\n",
			wideWidth-titleInset,
			first,
			last,
		)
	}

	for _, day := range calendar.Days {
		writeBlock(&builder, day, blockHeight(day.Count, busiest))
	}

	builder.WriteString("</svg>\n")

	return builder.String()
}

// blockHeight uses a square-root scale, which keeps quiet days visible beside
// the busiest day.
func blockHeight(count int, busiest int) float64 {
	if busiest <= 0 || count <= 0 {
		return blockFloor
	}

	return blockFloor + blockMaxHeight*math.Sqrt(float64(count)/float64(busiest))
}

func writeBlock(builder *strings.Builder, day internalmodel.ContributionDay, height float64) {
	week := float64(day.Week)
	weekday := float64(day.Weekday)
	backX, backY := projectBlock(week, weekday, height)
	rightX, rightY := projectBlock(week+blockSize, weekday, height)
	frontX, frontY := projectBlock(week+blockSize, weekday+blockSize, height)
	leftX, leftY := projectBlock(week, weekday+blockSize, height)

	fmt.Fprintf(
		builder,
		`<g class="day l%d"><path d="M%.1f %.1fL%.1f %.1fL%.1f %.1fL%.1f %.1fZ"/>`+
			`<path d="M%.1f %.1fL%.1f %.1fv%.1fL%.1f %.1fZ"/>`+
			`<path d="M%.1f %.1fL%.1f %.1fv%.1fL%.1f %.1fZ"/></g>`+"\n",
		day.Level,
		backX,
		backY,
		rightX,
		rightY,
		frontX,
		frontY,
		leftX,
		leftY,
		leftX,
		leftY,
		frontX,
		frontY,
		height,
		leftX,
		leftY+height,
		rightX,
		rightY,
		frontX,
		frontY,
		height,
		rightX,
		rightY+height,
	)
}

func projectBlock(week float64, weekday float64, height float64) (float64, float64) {
	return blockOriginX + week*blockWeekX + weekday*blockWeekdayX,
		blockOriginY + week*blockWeekY + weekday*blockWeekdayY - height
}

func blockStyle() string {
	var builder strings.Builder
	builder.WriteString(
		"text { font-family: -apple-system, BlinkMacSystemFont, Segoe UI, Helvetica, Arial, sans-serif; }\n" +
			".title { font-size: 14px; font-weight: 600; fill: rgb(3, 102, 214); }\n" +
			darkSVGRule + ".title { fill: #58a6ff; }\n" +
			".dates { font-size: 12px; text-anchor: end; fill: rgb(88, 96, 105); }\n" +
			darkSVGRule + ".dates { fill: #8b949e; }\n",
	)

	for _, theme := range []struct {
		prefix  string
		palette contributionPalette
	}{
		{prefix: "", palette: lightPalette},
		{prefix: darkSVGRule, palette: darkPalette},
	} {
		for level, color := range theme.palette {
			for face, shade := range []float64{1, frontFaceShade, sideFaceShade} {
				fmt.Fprintf(
					&builder,
					"%s.l%d path:nth-child(%d) { fill: %s; }\n",
					theme.prefix,
					level,
					face+1,
					shadeColor(color, shade),
				)
			}
		}
	}

	return builder.String()
}

func shadeColor(color string, shade float64) string {
	var red, green, blue int
	if _, err := fmt.Sscanf(color, hexColorFormat, &red, &green, &blue); err != nil {
		return color
	}

	return fmt.Sprintf(
		hexColorFormat,
		int(float64(red)*shade),
		int(float64(green)*shade),
		int(float64(blue)*shade),
	)
}

const (
	snakeCell        = 15
	snakeSquare      = 12
	snakeMarginX     = 12
	snakeMarginY     = 14
	snakeStepSeconds = 0.1
	// snakeBiteTime is the part of the loop, in percent, that a day takes to
	// disappear.
	snakeBiteTime = 0.01
	// snakeBorder counts the empty rows above and below the graph.
	snakeBorder = 2
	// snakeRegrowShare is the part of the snake's trip back to its start that
	// passes before the days reappear.
	snakeRegrowShare = 0.5
	fullLoop         = 100.0
)

// snakeInsets shrinks the body squares near the tail.
var snakeInsets = [internalsnake.Length]int{0, 0, 1, 2}

// renderSnake draws the contribution graph and animates a snake that eats each
// day with contributions.
func renderSnake(calendar internalmodel.ContributionCalendar) (string, error) {
	food := make([]internalsnake.Point, 0, len(calendar.Days))
	for _, day := range calendar.Days {
		if day.Count > 0 {
			food = append(food, internalsnake.Point{X: day.Week, Y: day.Weekday})
		}
	}

	route, err := internalsnake.Route(calendar.Weeks, weekdays, food)
	if err != nil {
		slog.Error("plan snake route", "error", err)

		return "", fmt.Errorf("plan snake route: %w", err)
	}

	eatenAt, lastBite := planBites(route, food)
	regrowAt := lastBite + snakeRegrowShare*(fullLoop-lastBite)

	var style, squares strings.Builder
	writeSnakeStyle(&style, route)

	for index, day := range calendar.Days {
		square := internalsnake.Point{X: day.Week, Y: day.Weekday}
		left, top := snakePosition(square)
		fmt.Fprintf(&squares, "<rect x=\"%d\" y=\"%d\" class=\"s l0\"/>\n", left, top)
		if day.Count <= 0 {
			continue
		}

		eaten := eatenAt[square]
		fmt.Fprintf(
			&style,
			"@keyframes e%d { 0%%, %.2f%% { opacity: 1 } %.2f%%, %.2f%% { opacity: 0 } }\n",
			index,
			eaten,
			eaten+snakeBiteTime,
			regrowAt,
		)
		fmt.Fprintf(
			&squares,
			"<rect x=\"%d\" y=\"%d\" class=\"s e l%d\" style=\"animation-name:e%d\"/>\n",
			left,
			top,
			day.Level,
			index,
		)
	}

	var builder strings.Builder
	height := snakeMarginY + (weekdays+snakeBorder)*snakeCell + snakeMarginY
	openWideSVG(&builder, height, style.String())
	builder.WriteString(squares.String())

	for segment := internalsnake.Length - 1; segment >= 0; segment-- {
		inset := snakeInsets[segment]
		size := snakeSquare - inset - inset

		fmt.Fprintf(
			&builder,
			"<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"4\" class=\"snake\" style=\"animation-delay:%.1fs\"/>\n",
			inset,
			inset,
			size,
			size,
			-snakeStepSeconds*float64(len(route)-segment),
		)
	}

	builder.WriteString("</svg>\n")

	return builder.String(), nil
}

// planBites returns the time in the loop, in percent, when the snake first
// enters each square, and the time when it eats the last day.
func planBites(
	route []internalsnake.Point,
	food []internalsnake.Point,
) (map[internalsnake.Point]float64, float64) {
	eatenAt := make(map[internalsnake.Point]float64, len(route))
	for step, square := range route {
		if _, seen := eatenAt[square]; !seen {
			eatenAt[square] = routePercent(step, len(route))
		}
	}

	lastBite := 0.0

	for _, square := range food {
		lastBite = max(lastBite, eatenAt[square])
	}

	return eatenAt, lastBite
}

func writeSnakeStyle(style *strings.Builder, route []internalsnake.Point) {
	duration := snakeStepSeconds * float64(len(route))
	fmt.Fprintf(style, ".s { width: %dpx; height: %dpx; rx: 2px; }\n", snakeSquare, snakeSquare)
	fmt.Fprintf(style, ".e { animation: %.1fs linear infinite; }\n", duration)
	fmt.Fprintf(
		style,
		".snake { fill: #8250df; animation: move %.1fs linear infinite; }\n%s.snake { fill: #a371f7; }\n",
		duration,
		darkSVGRule,
	)

	for level := range lightPalette {
		fmt.Fprintf(style, ".l%d { fill: %s; }\n", level, lightPalette[level])
		fmt.Fprintf(style, "%s.l%d { fill: %s; }\n", darkSVGRule, level, darkPalette[level])
	}

	style.WriteString("@keyframes move {\n")

	for step, square := range route {
		if step > 0 && step < len(route)-1 && isStraight(route[step-1], square, route[step+1]) {
			continue
		}

		writeSnakeStop(style, routePercent(step, len(route)), square)
	}

	writeSnakeStop(style, fullLoop, route[0])
	style.WriteString("}\n")

	restX, restY := snakePosition(route[0])
	fmt.Fprintf(
		style,
		"@media (prefers-reduced-motion: reduce) { .e, .snake { animation: none; } "+
			".snake { transform: translate(%dpx, %dpx); } }\n",
		restX,
		restY,
	)
}

func writeSnakeStop(style *strings.Builder, percent float64, square internalsnake.Point) {
	x, y := snakePosition(square)
	fmt.Fprintf(style, "%.2f%% { transform: translate(%dpx, %dpx) }\n", percent, x, y)
}

// snakePosition leaves one empty square around the graph for the snake.
func snakePosition(square internalsnake.Point) (int, int) {
	return snakeMarginX + (square.X+1)*snakeCell, snakeMarginY + (square.Y+1)*snakeCell
}

func routePercent(step int, steps int) float64 {
	return fullLoop * float64(step) / float64(steps)
}

func isStraight(
	before internalsnake.Point,
	current internalsnake.Point,
	after internalsnake.Point,
) bool {
	return current.X-before.X == after.X-current.X && current.Y-before.Y == after.Y-current.Y
}
