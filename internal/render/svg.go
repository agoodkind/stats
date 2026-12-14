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
	cardPadding = 16
	// overviewCardHeight fits the title and the seven rows of totals.
	overviewCardHeight = 240
	// languagesChromeHeight covers the h2, the progress bar, and the
	// foreignObject vertical chrome above and below the language pills.
	languagesChromeHeight = 90
	// languagesItemRowHeight sets both the li height in the template and the
	// height reserved for each row of the card.
	languagesItemRowHeight = 22
	// languagesMaxRowHeight limits how far rows spread when the card grows to
	// match the left column.
	languagesMaxRowHeight = 40
	// languagesContainerWidth is the inner width of the foreignObject the
	// language list flows inside.
	languagesContainerWidth = columnWidth - 2*(cardMargin+cardPadding)
	// languagesItemBasePx covers the octicon, its margin, the lang span's
	// trailing margin, and the li margin-right so the rest of the width is
	// just the label + percent text.
	languagesItemBasePx = 48
	// languagesCharPx is a pessimistic 12px sans-serif char width. We
	// overestimate so the packing simulation always produces at least as many
	// rows as the browser will, never fewer.
	languagesCharPx       = 7
	languagesMinSVGHeight = 140
	// languagesVerticalPadding is the space above and below the card content.
	languagesVerticalPadding = 12
	topReposFrameHeight      = 42
	topReposTitleHeight      = 34
	topReposCardHeight       = 74
	topReposGridGap          = 8
	topReposMinSVGHeight     = 150
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type svgTemplateData interface {
	svgTemplateMarker()
}

// cardFrame positions one card inside a column image.
type cardFrame struct {
	Top           int
	Width         int
	Height        int
	ContentTop    int
	ContentWidth  int
	ContentHeight int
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
	Frame         cardFrame
	Name          string
	Items         []languageTemplateItem
	RowHeight     int
	ListMaxHeight int
}

type languageTemplateItem struct {
	Name              string
	Color             string
	PercentageValue   float64
	PercentageDisplay string
	AnimationDelayMs  int
}

type topRepoView struct {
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

const animationDelayStepMs = 150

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
	overview.Frame = newCardFrame(0, overviewCardHeight, cardPadding)
	topRepos := buildTopReposTemplateData(summary.Overview.Name, summary.TopRepos)
	topReposHeight := topReposSVGHeight(len(topRepos.Repos))
	topRepos.Frame = newCardFrame(overviewCardHeight, topReposHeight, cardPadding)

	return columnLeftData{
		Width:    columnWidth,
		Height:   overviewCardHeight + topReposHeight,
		Overview: overview,
		TopRepos: topRepos,
	}
}

// newCardFrame places a card in a slot of the column. The slot starts at
// offset and includes the empty margin around the card.
func newCardFrame(offset int, slotHeight int, verticalPadding int) cardFrame {
	width := columnWidth - 2*cardMargin
	height := slotHeight - 2*cardMargin

	return cardFrame{
		Top:           offset + cardMargin,
		Width:         width,
		Height:        height,
		ContentTop:    offset + cardMargin + verticalPadding,
		ContentWidth:  width - 2*cardPadding,
		ContentHeight: height - 2*verticalPadding,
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

	items := make([]languageTemplateItem, 0, len(languages))
	for index, language := range languages {
		percentage := 0.0
		if totalCompressed > 0 {
			percentage = clampPercentage(100 * compress(language.Weighted) / totalCompressed)
		}

		items = append(
			items,
			languageTemplateItem{
				Name:              strings.TrimSpace(language.Name),
				Color:             sanitizeColor(language.Color),
				PercentageValue:   percentage,
				PercentageDisplay: fmt.Sprintf("%.2f", percentage),
				AnimationDelayMs:  index * animationDelayStepMs,
			},
		)
	}

	rows := packLanguageRows(items)
	svgHeight := max(
		languagesChromeHeight+rows*languagesItemRowHeight,
		languagesMinSVGHeight,
		minimumHeight,
	)
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = topRepositoryNameDefault
	}

	return languageTemplateData{
		Frame:         newCardFrame(0, svgHeight, languagesVerticalPadding),
		Name:          displayName,
		Items:         items,
		RowHeight:     languagesItemRowHeight,
		ListMaxHeight: rows * languagesMaxRowHeight,
	}
}

// packLanguageRows simulates the browser's first-fit inline-flex wrap so the
// SVG can be sized to the actual row count rather than a fixed estimate. Each
// item's width is approximated from the visible character count; widths are
// pessimistic on purpose so the simulation never undercounts rows.
func packLanguageRows(items []languageTemplateItem) int {
	if len(items) == 0 {
		return 0
	}

	rows := 1
	rowWidth := 0

	for _, item := range items {
		itemWidth := languagesItemBasePx + languagesCharPx*(len(
			item.Name,
		)+len(item.PercentageDisplay)+1)
		if rowWidth > 0 && rowWidth+itemWidth > languagesContainerWidth {
			rows++
			rowWidth = itemWidth
			continue
		}

		rowWidth += itemWidth
	}

	return rows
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
				RepositoryName:   stripOwnerPrefix(strings.TrimSpace(repo.RepositoryName)),
				Description:      truncateString(strings.TrimSpace(repo.Description), 38),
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

	rowCount := (repoCount + 1) / 2
	contentHeight := topReposTitleHeight + rowCount*topReposCardHeight
	if rowCount > 1 {
		contentHeight += (rowCount - 1) * topReposGridGap
	}

	return max(topReposFrameHeight+contentHeight, topReposMinSVGHeight)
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

func truncateString(value string, maxLen int) string {
	if len(value) <= maxLen {
		return value
	}

	if maxLen <= 1 {
		return value[:maxLen]
	}

	return value[:maxLen-1] + "…"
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
