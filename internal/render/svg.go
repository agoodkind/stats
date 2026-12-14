// Package render turns a collected StatsSummary into the SVG files written
// under generated/: two card columns, a 3D contribution graph, and a snake.
package render

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	internalmodel "github.com/agoodkind/stats/internal/model"
)

//go:embed templates/*.svg.tmpl templates/cards/*.svg.tmpl
var embeddedTemplates embed.FS

const (
	generatedDirectory       = "generated"
	columnLeftTemplate       = "column_left.svg.tmpl"
	columnRightTemplate      = "column_right.svg.tmpl"
	fallbackColor            = "#586069"
	topRepositoryNameDefault = "Top GitHub Repos"
	// columnWidth lets two columns and the space between them fit in the
	// 846px README area of a GitHub profile.
	columnWidth = 415
	cardMargin  = 5
	// contentLeft and contentWidth describe the area inside the card padding.
	contentLeft  = 21
	contentWidth = columnWidth - 2*contentLeft
	// overviewCardHeight fits the title and the seven rows of totals.
	overviewCardHeight = 240

	topReposColumns      = 2
	topReposGridTop      = 45
	topReposCardHeight   = 74
	topReposGridGap      = 8
	topReposBottom       = 21
	topReposMinSVGHeight = 150
	repoCardWidth        = (contentWidth - topReposGridGap) / topReposColumns
	repoNameSize         = 12
	repoNameInset        = 32
	repoDescriptionSize  = 10
	repoDescriptionInset = 18

	languagesColumns     = 2
	languagesColumnGap   = 28
	languagesColumnWidth = (contentWidth - languagesColumnGap) / languagesColumns
	// languagesFirstRow is the text baseline of the first row below the bar.
	languagesFirstRow     = 80
	languagesBottom       = 20
	languagesMinRowHeight = 22
	languagesMaxRowHeight = 34
	languagesMinSVGHeight = 140
	// languagesBarGap separates neighboring colors in the bar.
	languagesBarGap      = 1.5
	languagesBarMinWidth = 0.5
	percentScale         = 100
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type svgTemplateData interface {
	svgTemplateMarker()
}

// cardFrame positions one card inside a column image.
type cardFrame struct {
	Top    int
	Width  int
	Height int
}

type columnLeftData struct {
	Width    int
	Height   int
	Overview overviewTemplateData
	TopRepos topReposTemplateData
}

func (columnLeftData) svgTemplateMarker() {}

type columnRightData struct {
	Width     int
	Height    int
	Languages languageTemplateData
}

func (columnRightData) svgTemplateMarker() {}

type overviewTemplateData struct {
	Frame                   cardFrame
	Name                    string
	Stars                   string
	Forks                   string
	TotalContributions      string
	LinesChanged            string
	Views                   string
	OwnedRepositories       string
	ContributedRepositories string
}

type languageTemplateData struct {
	Frame    cardFrame
	Name     string
	BarWidth int
	Items    []languageTemplateItem
}

type languageTemplateItem struct {
	Name              string
	Color             string
	PercentageDisplay string
	AnimationDelayMs  int
	X                 int
	Y                 float64
	PercentX          int
	BarX              float64
	BarWidth          float64
}

type topRepoView struct {
	X                int
	Y                int
	Width            int
	RepositoryName   string
	Description      string
	LangColor        string
	StarsDisplay     string
	UpdatedAgo       string
	AnimationDelayMs int
}

type topReposTemplateData struct {
	Frame cardFrame
	Name  string
	Repos []topRepoView
}

const animationDelayStepMs = 40

// Options controls render-time behavior that is not part of the data model
// (e.g. percentage-compression shape for the languages chart).
type Options struct {
	// LanguagesCompression selects how language byte totals are mapped to
	// displayed percentages: "linear", "sqrt", or "log". Empty defaults to
	// "sqrt".
	LanguagesCompression string
}

// WriteSVGs renders every profile image into the generated/ directory.
//
// It writes column_left.svg, column_right.svg, contributions_3d.svg, and
// snake.svg. Both columns have the same height unless the languages need more
// space than the left column. It returns an error when it cannot plan the
// snake's path, render a template, or write a file.
//
// For example:
//
//	err := render.WriteSVGs(summary, render.Options{LanguagesCompression: "sqrt"})
//	if err != nil {
//		return err
//	}
//	_, err = os.Stat("generated/snake.svg") // err is nil because the file exists
func WriteSVGs(summary internalmodel.StatsSummary, opts Options) error {
	if err := os.MkdirAll(generatedDirectory, 0o755); err != nil {
		slog.Error("create generated directory", "directory", generatedDirectory, "error", err)
		return fmt.Errorf("create generated directory: %w", err)
	}

	left := buildColumnLeft(summary)
	if err := writeTemplate("column_left.svg", columnLeftTemplate, left); err != nil {
		return err
	}

	languages := buildLanguageTemplateData(
		summary.Overview.Name,
		summary.Languages,
		opts.LanguagesCompression,
		left.Height,
	)
	right := columnRightData{
		Width:     columnWidth,
		Height:    languages.Frame.Height + 2*cardMargin,
		Languages: languages,
	}
	if err := writeTemplate("column_right.svg", columnRightTemplate, right); err != nil {
		return err
	}

	if err := writeSVG(
		"contributions_3d.svg",
		renderContributions3D(summary.Overview.Name, summary.Calendar),
	); err != nil {
		return err
	}

	snakeSVG, err := renderSnake(summary.Calendar)
	if err != nil {
		return err
	}

	return writeSVG("snake.svg", snakeSVG)
}

func buildColumnLeft(summary internalmodel.StatsSummary) columnLeftData {
	overview := buildOverviewTemplateData(summary.Overview)
	overview.Frame = newCardFrame(0, overviewCardHeight)
	topRepos := buildTopReposTemplateData(summary.Overview.Name, summary.TopRepos)
	topReposHeight := topReposSVGHeight(len(topRepos.Repos))
	topRepos.Frame = newCardFrame(overviewCardHeight, topReposHeight)

	return columnLeftData{
		Width:    columnWidth,
		Height:   overviewCardHeight + topReposHeight,
		Overview: overview,
		TopRepos: topRepos,
	}
}

// newCardFrame places a card in a slot of the column. The slot starts at
// offset and includes the empty margin around the card.
func newCardFrame(offset int, slotHeight int) cardFrame {
	return cardFrame{
		Top:    offset + cardMargin,
		Width:  columnWidth - 2*cardMargin,
		Height: slotHeight - 2*cardMargin,
	}
}

func writeTemplate(filename string, templateName string, data svgTemplateData) error {
	parsedTemplate, err := template.ParseFS(
		embeddedTemplates,
		"templates/*.svg.tmpl",
		"templates/cards/*.svg.tmpl",
	)
	if err != nil {
		slog.Error("parse svg templates", "error", err)
		return fmt.Errorf("parse svg templates: %w", err)
	}

	var buffer bytes.Buffer
	if err := parsedTemplate.ExecuteTemplate(&buffer, templateName, data); err != nil {
		slog.Error("execute svg template", "template", templateName, "error", err)
		return fmt.Errorf("execute template %q: %w", templateName, err)
	}

	return writeSVG(filename, buffer.String())
}

func writeSVG(filename string, content string) error {
	outputPath := filepath.Join(generatedDirectory, filename)
	if err := os.WriteFile(outputPath, []byte(content), 0o600); err != nil {
		slog.Error("write svg", "path", outputPath, "error", err)
		return fmt.Errorf("write svg %q: %w", outputPath, err)
	}

	return nil
}

func buildOverviewTemplateData(overview internalmodel.OverviewStats) overviewTemplateData {
	return overviewTemplateData{
		Name:                    strings.TrimSpace(overview.Name),
		Stars:                   formatInteger(overview.Stars),
		Forks:                   formatInteger(overview.Forks),
		TotalContributions:      formatInteger(overview.TotalContributions),
		LinesChanged:            formatInteger(overview.LinesChanged),
		Views:                   formatInteger(overview.Views),
		OwnedRepositories:       formatInteger(overview.OwnedRepositories),
		ContributedRepositories: formatInteger(overview.ContributedRepositories),
	}
}

func buildLanguageTemplateData(
	name string,
	languages []internalmodel.LanguageStat,
	compression string,
	minimumHeight int,
) languageTemplateData {
	// Display percentages are compressed before normalization so a single
	// dominant language does not crowd out smaller-but-still-substantive
	// ones. The model's untransformed .Percentage stays unchanged so
	// diagnostics still report the raw distribution.
	compress := compressionFor(compression)
	totalCompressed := 0.0

	for _, language := range languages {
		totalCompressed += compress(language.Weighted)
	}

	rows := (len(languages) + languagesColumns - 1) / languagesColumns
	svgHeight := max(languagesSVGHeight(rows), languagesMinSVGHeight, minimumHeight)
	rowHeight := languageRowHeight(rows, svgHeight)
	items := make([]languageTemplateItem, 0, len(languages))
	barX := float64(contentLeft)

	for index, language := range languages {
		share := 0.0
		if totalCompressed > 0 {
			share = compress(language.Weighted) / totalCompressed
		}

		barWidth := share * contentWidth
		items = append(
			items,
			languageTemplateItem{
				Name:              strings.TrimSpace(language.Name),
				Color:             sanitizeColor(language.Color),
				PercentageDisplay: fmt.Sprintf("%.2f", clampPercentage(percentScale*share)),
				AnimationDelayMs:  index * animationDelayStepMs,
				X:                 contentLeft + index/rows*(languagesColumnWidth+languagesColumnGap),
				Y:                 languagesFirstRow + float64(index%rows)*rowHeight,
				PercentX:          languagesColumnWidth,
				BarX:              barX,
				BarWidth:          max(barWidth-languagesBarGap, languagesBarMinWidth),
			},
		)
		barX += barWidth
	}

	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = topRepositoryNameDefault
	}

	return languageTemplateData{
		Frame:    newCardFrame(0, svgHeight),
		Name:     displayName,
		BarWidth: contentWidth,
		Items:    items,
	}
}

func languagesSVGHeight(rows int) int {
	return 2*cardMargin + languagesFirstRow + (rows-1)*languagesMinRowHeight + languagesBottom
}

// languageRowHeight spreads the rows over the card, up to a comfortable limit.
func languageRowHeight(rows int, svgHeight int) float64 {
	if rows <= 1 {
		return languagesMinRowHeight
	}

	extra := float64(svgHeight-languagesSVGHeight(rows)) / float64(rows-1)

	return min(languagesMinRowHeight+extra, languagesMaxRowHeight)
}

func buildTopReposTemplateData(
	name string,
	repos []internalmodel.RepoActivity,
) topReposTemplateData {
	rows := make([]topRepoView, 0, len(repos))
	for index, repo := range repos {
		rows = append(
			rows,
			topRepoView{
				X:     contentLeft + index%topReposColumns*(repoCardWidth+topReposGridGap),
				Y:     topReposGridTop + index/topReposColumns*(topReposCardHeight+topReposGridGap),
				Width: repoCardWidth,
				RepositoryName: fitText(
					stripOwnerPrefix(strings.TrimSpace(repo.RepositoryName)),
					repoNameSize,
					repoCardWidth-repoNameInset,
				),
				Description: fitText(
					strings.TrimSpace(repo.Description),
					repoDescriptionSize,
					repoCardWidth-repoDescriptionInset,
				),
				LangColor:        sanitizeColor(repo.LangColor),
				StarsDisplay:     formatInteger(repo.Stars),
				UpdatedAgo:       repo.UpdatedAgo,
				AnimationDelayMs: index * animationDelayStepMs,
			},
		)
	}

	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = topRepositoryNameDefault
	}

	return topReposTemplateData{Name: displayName, Repos: rows}
}

func topReposSVGHeight(repoCount int) int {
	if repoCount <= 0 {
		return topReposMinSVGHeight
	}

	rowCount := (repoCount + topReposColumns - 1) / topReposColumns
	gridHeight := rowCount*(topReposCardHeight+topReposGridGap) - topReposGridGap

	return max(2*cardMargin+topReposGridTop+gridHeight+topReposBottom, topReposMinSVGHeight)
}

// compressionMode mirrors the LanguagesCompression enum from config but is
// kept local so the render package does not depend on the config package.
type compressionMode string

const (
	compressionLinear compressionMode = "linear"
	compressionSqrt   compressionMode = "sqrt"
	compressionLog    compressionMode = "log"
)

func compressionFor(mode string) func(float64) float64 {
	parsed := compressionMode(strings.ToLower(strings.TrimSpace(mode)))
	switch parsed {
	case compressionLinear:
		return func(value float64) float64 { return value }
	case compressionLog:
		return func(value float64) float64 {
			if value <= 0 {
				return 0
			}

			return math.Log10(1 + value)
		}
	case compressionSqrt:
		fallthrough
	default:
		return func(value float64) float64 {
			if value <= 0 {
				return 0
			}

			return math.Sqrt(value)
		}
	}
}

func stripOwnerPrefix(repositoryName string) string {
	if _, after, found := strings.Cut(repositoryName, "/"); found {
		return after
	}

	return repositoryName
}

func sanitizeColor(color string) string {
	trimmedColor := strings.TrimSpace(color)
	if hexColorPattern.MatchString(trimmedColor) {
		return trimmedColor
	}

	return fallbackColor
}

func formatInteger(value int) string {
	valueText := strconv.Itoa(value)
	if value < 0 {
		return "-" + formatPositiveInteger(valueText[1:])
	}

	return formatPositiveInteger(valueText)
}

func formatPositiveInteger(valueText string) string {
	if len(valueText) <= 3 {
		return valueText
	}

	prefixLength := len(valueText) % 3
	if prefixLength == 0 {
		prefixLength = 3
	}

	parts := []string{valueText[:prefixLength]}
	for index := prefixLength; index < len(valueText); index += 3 {
		parts = append(parts, valueText[index:index+3])
	}

	return strings.Join(parts, ",")
}

func clampPercentage(value float64) float64 {
	if value < 0 {
		return 0
	}

	if value > 100 {
		return 100
	}

	return value
}
