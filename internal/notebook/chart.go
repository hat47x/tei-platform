package notebook

import (
	"encoding/xml"
	"fmt"
	"math"
	"strings"
)

// ChartSpec selects one figure from a table. X names the category column for
// bar, line and pie and the horizontal numeric column for scatter; Y names the
// numeric column that bar, line and scatter measure and that pie divides by its
// total. Series is an optional extra column whose distinct values become
// separate bars, lines or point colours; it is not used by pie, which draws one
// wedge per row. Width and Height zero mean 640 and 360 so a notebook need not
// size a figure it does not care about.
type ChartSpec struct {
	Kind   string // "bar", "line", "pie", "scatter"
	X      string // category column name, or numeric x column for scatter (required)
	Y      string // numeric column name (required for bar/line/scatter; for pie it is the value)
	Series string // optional series column for bar/line/scatter
	Title  string
	Width  int // 0 -> 640
	Height int // 0 -> 360
}

// chartPalette is a fixed qualitative palette. Colours are chosen by position,
// never by a map, so a re-render of the same table draws the same figure.
var chartPalette = []string{
	"#4e79a7", "#f28e2b", "#e15759", "#76b7b2", "#59a14f",
	"#edc948", "#b07aa1", "#ff9da7", "#9c755f", "#bab0ac",
}

const (
	chartDefaultWidth  = 640
	chartDefaultHeight = 360
	chartTitleY        = 24.0
	chartLegendFirstY  = 42.0
	chartLegendLineGap = 16.0
)

// chartCategory is one distinct X value. Key is kind-aware so text "1" and
// number 1 stay separate categories even though both print as 1.
type chartCategory struct {
	key   string
	label string
}

// chartSeries is one distinct Series value, or the empty default series a
// single-series chart draws without a legend.
type chartSeries struct {
	key   string
	label string
}

// chartCell is the value at one category/series intersection. Later rows win,
// which keeps duplicate category/row combinations deterministic.
type chartCell struct {
	category int
	series   int
}

// chartLegendEntry is one legend swatch and its label.
type chartLegendEntry struct {
	label string
	color string
}

// chartRows is the common shape bar and line charts draw: categories and
// series in first-seen order, with values looked up by position rather than by
// iterating a map, which would make output depend on map order.
type chartRows struct {
	categories []chartCategory
	series     []chartSeries
	values     map[chartCell]float64
}

// RenderChart draws one figure from t as a complete standalone SVG document.
// The result names no time, random id or host fact, so the same table and spec
// always produce the same bytes; a notebook may hash or compare a figure.
func RenderChart(t *Table, spec ChartSpec) (string, error) {
	if t == nil {
		return "", fmt.Errorf("chart: table is nil")
	}
	if err := t.Validate(); err != nil {
		return "", fmt.Errorf("chart: %w", err)
	}
	kind := strings.TrimSpace(spec.Kind)
	switch kind {
	case "bar", "line", "pie", "scatter":
	default:
		return "", fmt.Errorf("chart: unknown kind %q (want bar, line, pie or scatter)", spec.Kind)
	}
	width, err := chartDimension("width", spec.Width, chartDefaultWidth, 200, 2000)
	if err != nil {
		return "", err
	}
	height, err := chartDimension("height", spec.Height, chartDefaultHeight, 150, 2000)
	if err != nil {
		return "", err
	}
	if len(t.Rows) == 0 {
		return "", fmt.Errorf("chart: table has no data rows")
	}
	xIndex, ok := t.ColumnIndex(spec.X)
	if !ok {
		if strings.TrimSpace(spec.X) == "" {
			return "", fmt.Errorf("chart: X column is required")
		}
		return "", fmt.Errorf("chart: X column %q is unknown", spec.X)
	}
	yIndex, ok := t.ColumnIndex(spec.Y)
	if !ok {
		if strings.TrimSpace(spec.Y) == "" {
			return "", fmt.Errorf("chart: Y column is required")
		}
		return "", fmt.Errorf("chart: Y column %q is unknown", spec.Y)
	}
	if t.Columns[yIndex].Kind != KindNumber {
		return "", fmt.Errorf("chart: Y column %q has kind %q; chart needs a number column", t.Columns[yIndex].Name, t.Columns[yIndex].Kind)
	}
	if kind == "scatter" && t.Columns[xIndex].Kind != KindNumber {
		return "", fmt.Errorf("chart: X column %q has kind %q; scatter needs a number column", t.Columns[xIndex].Name, t.Columns[xIndex].Kind)
	}
	if kind == "pie" {
		return renderPieChart(t, spec, width, height, xIndex, yIndex)
	}
	seriesIndex := -1
	if spec.Series != "" {
		var found bool
		seriesIndex, found = t.ColumnIndex(spec.Series)
		if !found {
			return "", fmt.Errorf("chart: series column %q is unknown", spec.Series)
		}
	}
	if kind == "scatter" {
		return renderScatterChart(t, spec, width, height, xIndex, yIndex, seriesIndex)
	}
	rows, err := chartBuildRows(t, xIndex, yIndex, seriesIndex)
	if err != nil {
		return "", err
	}
	if kind == "bar" {
		return renderBarChart(spec, rows, seriesIndex >= 0, width, height), nil
	}
	return renderLineChart(spec, rows, seriesIndex >= 0, width, height), nil
}

// chartDimension resolves the default and refuses a size outside the range a
// figure can be drawn legibly in.
func chartDimension(name string, value, fallback, minimum, maximum int) (int, error) {
	if value == 0 {
		return fallback, nil
	}
	if value < minimum || value > maximum {
		return 0, fmt.Errorf("chart: %s %d is outside [%d,%d]", name, value, minimum, maximum)
	}
	return value, nil
}

// chartValueKey names a value for category and series identity. The kind is
// part of the key so a number and text with the same printed form are different
// inputs, as they are everywhere else in the notebook.
func chartValueKey(value Value) string {
	switch value.Kind {
	case KindNull:
		return "null:"
	case KindNumber:
		return "number:" + FormatNumber(value.Number)
	case KindText:
		return "text:" + value.Text
	case KindTruth:
		if value.Truth {
			return "truth:true"
		}
		return "truth:false"
	}
	return string(value.Kind) + ":" + value.String()
}

// chartNumberCell reads one Y cell and refuses anything that cannot be placed
// on an axis. The diagnostic names both the row (1-based, for a person reading
// the table) and the column, so a bad cell can be found without guessing.
func chartNumberCell(t *Table, row, column int) (float64, error) {
	name := t.Columns[column].Name
	value := t.Cell(row, column)
	if value.Kind != KindNumber {
		return 0, fmt.Errorf("chart: row %d column %q holds %s; chart needs a number", row+1, name, value.Kind)
	}
	if math.IsNaN(value.Number) || math.IsInf(value.Number, 0) {
		return 0, fmt.Errorf("chart: row %d column %q is not finite", row+1, name)
	}
	return value.Number, nil
}

// chartBuildRows collects categories and series in first-seen row order. Map
// lookups only find a position; iteration is always over the ordered slices.
func chartBuildRows(t *Table, xIndex, yIndex, seriesIndex int) (*chartRows, error) {
	rows := &chartRows{values: map[chartCell]float64{}}
	categoryLookup := map[string]int{}
	seriesLookup := map[string]int{}
	if seriesIndex < 0 {
		rows.series = []chartSeries{{key: "", label: ""}}
	}
	for rowIndex := range t.Rows {
		xValue := t.Cell(rowIndex, xIndex)
		key := chartValueKey(xValue)
		categoryIndex, found := categoryLookup[key]
		if !found {
			categoryIndex = len(rows.categories)
			categoryLookup[key] = categoryIndex
			rows.categories = append(rows.categories, chartCategory{key: key, label: xValue.String()})
		}
		seriesSlot := 0
		if seriesIndex >= 0 {
			seriesValue := t.Cell(rowIndex, seriesIndex)
			seriesKey := chartValueKey(seriesValue)
			slot, found := seriesLookup[seriesKey]
			if !found {
				slot = len(rows.series)
				seriesLookup[seriesKey] = slot
				rows.series = append(rows.series, chartSeries{key: seriesKey, label: seriesValue.String()})
			}
			seriesSlot = slot
		}
		value, err := chartNumberCell(t, rowIndex, yIndex)
		if err != nil {
			return nil, err
		}
		rows.values[chartCell{category: categoryIndex, series: seriesSlot}] = value
	}
	return rows, nil
}

// chartValueRange returns a domain that always contains both the data and the
// zero baseline, so a bar chart can grow downward from zero and a line chart
// has the baseline its ticks promise.
func chartValueRange(rows *chartRows) (float64, float64) {
	minimum := math.Inf(1)
	maximum := math.Inf(-1)
	// Iterating the map is safe here: min and max do not depend on order.
	for _, value := range rows.values {
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	if math.IsInf(minimum, 1) && math.IsInf(maximum, -1) {
		return 0, 0
	}
	if minimum > 0 {
		minimum = 0
	}
	if maximum < 0 {
		maximum = 0
	}
	return minimum, maximum
}

// chartNiceStep rounds a raw tick interval up to a 1, 2 or 5 times a power of
// ten. This is the usual "nice number" rule; it keeps labels readable without
// looking at the data twice.
func chartNiceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 1
	}
	exponent := math.Floor(math.Log10(raw))
	fraction := raw / math.Pow(10, exponent)
	nice := 10.0
	switch {
	case fraction <= 1:
		nice = 1
	case fraction <= 2:
		nice = 2
	case fraction <= 5:
		nice = 5
	}
	return nice * math.Pow(10, exponent)
}

// chartTicks picks about five round tick values and widens the domain to the
// nearest multiples. Zero is always a tick because every step is a multiple of
// itself, and a value within rounding distance of zero is snapped to it so the
// label is "0" rather than "-0" or a tiny exponent.
func chartTicks(minimum, maximum float64) (float64, float64, []float64) {
	if minimum == maximum {
		maximum = minimum + 1
	}
	span := maximum - minimum
	step := chartNiceStep(span / 4)
	if math.Abs(minimum) < step*1e-9 {
		minimum = 0
	}
	if math.Abs(maximum) < step*1e-9 {
		maximum = 0
	}
	lower := math.Floor(minimum/step+1e-9) * step
	upper := math.Ceil(maximum/step-1e-9) * step
	if upper <= lower {
		upper = lower + step
	}
	count := int(math.Round((upper - lower) / step))
	if count < 1 {
		count = 1
	}
	if count > 12 {
		// A pathological span should not draw a dense wall of labels.
		step = (upper - lower) / 6
		count = 6
	}
	ticks := make([]float64, count+1)
	for i := 0; i <= count; i++ {
		tick := chartSnapTick(lower+float64(i)*step, step)
		if math.Abs(tick) < step*1e-9 {
			tick = 0
		}
		ticks[i] = tick
	}
	return lower, upper, ticks
}

// chartSnapTick removes binary floating-point dust from a tick so labels read
// "0.3" rather than "0.30000000000000004". The number of decimals follows the
// step's magnitude; a step is always 1, 2 or 5 times a power of ten.
func chartSnapTick(value, step float64) float64 {
	if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
		return value
	}
	decimals := int(math.Ceil(-math.Log10(step)))
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 12 {
		decimals = 12
	}
	factor := math.Pow(10, float64(decimals))
	return math.Round(value*factor) / factor
}

// chartLayout holds the plot rectangle and legend rows. Margins are fixed
// except for the legend, whose height follows the number of wrapped lines.
type chartLayout struct {
	width, height int
	left, right   float64
	top, bottom   float64
	legendLines   [][]chartLegendEntry
}

// chartLayoutFor reserves a left margin for y labels, a top area for the title
// and legend, and a bottom area for x labels. When the figure is too short for
// all three, the plot keeps at least 50 units and the legend may overlap it
// rather than shrinking the plot to nothing.
func chartLayoutFor(width, height int, entries []chartLegendEntry, bottomPad float64) chartLayout {
	left := 62.0
	right := float64(width) - 20.0
	if right-left < 40 {
		left = float64(width) * 0.12
		right = float64(width) - 8
	}
	var lines [][]chartLegendEntry
	top := 44.0
	if len(entries) > 0 {
		lines = chartLegendLines(entries, int(right-left))
		top = chartLegendFirstY + float64(len(lines)-1)*chartLegendLineGap + 12
	}
	bottom := float64(height) - bottomPad
	if bottom-top < 50 {
		top = math.Max(30, bottom-50)
	}
	return chartLayout{
		width:       width,
		height:      height,
		left:        left,
		right:       right,
		top:         top,
		bottom:      bottom,
		legendLines: lines,
	}
}

// y maps a value to a pixel row. Upper and lower are the widened tick domain,
// not the raw data range, so gridlines and bars share one scale.
func (layout chartLayout) y(value, lower, upper float64) float64 {
	if upper == lower {
		return layout.bottom
	}
	return layout.bottom - (value-lower)/(upper-lower)*(layout.bottom-layout.top)
}

// chartLegendLines wraps legend entries into rows. Text width is estimated from
// rune count because the output must not depend on font metrics or measurement.
func chartLegendLines(entries []chartLegendEntry, available int) [][]chartLegendEntry {
	if available < 40 {
		available = 40
	}
	var lines [][]chartLegendEntry
	var current []chartLegendEntry
	used := 0
	for _, entry := range entries {
		width := 18 + chartTextWidth(entry.label)
		if len(current) > 0 && used+width > available {
			lines = append(lines, current)
			current = nil
			used = 0
		}
		current = append(current, entry)
		used += width
	}
	if len(current) > 0 {
		lines = append(lines, current)
	}
	return lines
}

// chartTextWidth is a deterministic width estimate: seven pixels per rune plus
// the swatch and gap.
func chartTextWidth(label string) int {
	return len([]rune(label))*7 + 18
}

// chartEscape encodes text for both element content and attribute values. It
// turns quotes into character references, which is valid in both positions and
// keeps one helper from having two subtly different escape rules.
func chartEscape(text string) string {
	var escaped strings.Builder
	if err := xml.EscapeText(&escaped, []byte(text)); err != nil {
		// EscapeText only fails on a writer error, and a strings.Builder
		// never fails; fall back to the original text defensively.
		return text
	}
	return escaped.String()
}

// chartWriteHeader opens a standalone SVG document. It starts with <svg so a
// consumer can recognise the figure without stripping an XML declaration.
func chartWriteHeader(builder *strings.Builder, width, height int) {
	fmt.Fprintf(builder, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\" font-family=\"sans-serif\">\n",
		width, height, width, height)
	fmt.Fprintf(builder, "<rect class=\"chart-background\" x=\"0\" y=\"0\" width=\"%d\" height=\"%d\" fill=\"#ffffff\"/>\n", width, height)
}

// chartWriteTitle draws the optional title at the top centre. It is text, not
// a <title> element, so a reader sees it without hovering and a test can find
// it in the same token walk as every other label.
func chartWriteTitle(builder *strings.Builder, width int, title string) {
	if title == "" {
		return
	}
	fmt.Fprintf(builder, "<text class=\"chart-title\" x=\"%s\" y=\"%s\" text-anchor=\"middle\" font-size=\"16\" font-weight=\"bold\" fill=\"#222222\">%s</text>\n",
		FormatNumber(float64(width)/2), FormatNumber(chartTitleY), chartEscape(title))
}

// chartWriteLegend draws the wrapped legend rows produced by chartLayoutFor.
func chartWriteLegend(builder *strings.Builder, layout chartLayout) {
	if len(layout.legendLines) == 0 {
		return
	}
	baseline := chartLegendFirstY
	for _, line := range layout.legendLines {
		x := layout.left
		for _, entry := range line {
			fmt.Fprintf(builder, "<rect class=\"legend-swatch\" x=\"%s\" y=\"%s\" width=\"10\" height=\"10\" fill=\"%s\"/>\n",
				FormatNumber(x), FormatNumber(baseline-9), entry.color)
			fmt.Fprintf(builder, "<text class=\"legend-label\" x=\"%s\" y=\"%s\" font-size=\"11\" fill=\"#333333\">%s</text>\n",
				FormatNumber(x+14), FormatNumber(baseline), chartEscape(entry.label))
			x += float64(chartTextWidth(entry.label))
		}
		baseline += chartLegendLineGap
	}
}

// chartWriteAxes draws gridlines and y tick labels plus the two axis rules.
// The zero gridline is always present because the domain always contains zero.
func chartWriteAxes(builder *strings.Builder, layout chartLayout, lower, upper float64, ticks []float64) {
	for _, tick := range ticks {
		y := layout.y(tick, lower, upper)
		fmt.Fprintf(builder, "<line class=\"gridline\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#e3e3e3\" stroke-width=\"1\"/>\n",
			FormatNumber(layout.left), FormatNumber(y), FormatNumber(layout.right), FormatNumber(y))
		fmt.Fprintf(builder, "<text class=\"y-tick\" x=\"%s\" y=\"%s\" text-anchor=\"end\" font-size=\"11\" fill=\"#333333\">%s</text>\n",
			FormatNumber(layout.left-8), FormatNumber(y+4), chartEscape(FormatNumber(tick)))
	}
	fmt.Fprintf(builder, "<line class=\"y-axis\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#333333\" stroke-width=\"1\"/>\n",
		FormatNumber(layout.left), FormatNumber(layout.top), FormatNumber(layout.left), FormatNumber(layout.bottom))
	fmt.Fprintf(builder, "<line class=\"x-axis\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#333333\" stroke-width=\"1\"/>\n",
		FormatNumber(layout.left), FormatNumber(layout.bottom), FormatNumber(layout.right), FormatNumber(layout.bottom))
}

// chartWriteXLabels draws category labels under the plot. Above six
// categories the labels rotate to stop overlapping; above twenty-four they are
// thinned out, because a dense axis is less readable than a readable subset.
func chartWriteXLabels(builder *strings.Builder, categories []chartCategory, positions []float64, layout chartLayout) {
	n := len(categories)
	if n == 0 {
		return
	}
	rotate := false
	if n > 6 {
		rotate = true
	} else {
		for _, category := range categories {
			if len([]rune(category.label)) > 8 {
				rotate = true
				break
			}
		}
	}
	skip := 1
	if n > 24 {
		skip = (n + 23) / 24
	}
	for i, category := range categories {
		if i%skip != 0 {
			continue
		}
		x := positions[i]
		if rotate {
			y := layout.bottom + 8
			fmt.Fprintf(builder, "<text class=\"x-label\" x=\"%s\" y=\"%s\" text-anchor=\"end\" font-size=\"11\" fill=\"#333333\" transform=\"rotate(-45 %s %s)\">%s</text>\n",
				FormatNumber(x), FormatNumber(y), FormatNumber(x), FormatNumber(y), chartEscape(category.label))
			continue
		}
		fmt.Fprintf(builder, "<text class=\"x-label\" x=\"%s\" y=\"%s\" text-anchor=\"middle\" font-size=\"11\" fill=\"#333333\">%s</text>\n",
			FormatNumber(x), FormatNumber(layout.bottom+16), chartEscape(category.label))
	}
}

// renderBarChart draws one rect per category/series cell. Positive values grow
// up from the zero baseline and negative values grow down from it; a zero rule
// is added when any value is negative so the crossing is visible.
func renderBarChart(spec ChartSpec, rows *chartRows, hasSeries bool, width, height int) string {
	minimum, maximum := chartValueRange(rows)
	lower, upper, ticks := chartTicks(minimum, maximum)
	entries := chartLegendEntries(rows, hasSeries)
	layout := chartLayoutFor(width, height, entries, 56)

	var builder strings.Builder
	chartWriteHeader(&builder, width, height)
	chartWriteTitle(&builder, width, spec.Title)
	chartWriteLegend(&builder, layout)
	chartWriteAxes(&builder, layout, lower, upper, ticks)

	zeroY := layout.y(0, lower, upper)
	groupWidth := (layout.right - layout.left) / float64(len(rows.categories))
	seriesCount := 1
	if hasSeries {
		seriesCount = len(rows.series)
	}
	barWidth := groupWidth * 0.85 / float64(seriesCount)
	anyNegative := false
	builder.WriteString("<g class=\"bars\">\n")
	for categoryIndex := range rows.categories {
		groupStart := layout.left + float64(categoryIndex)*groupWidth
		for seriesIndex := 0; seriesIndex < seriesCount; seriesIndex++ {
			value, found := rows.values[chartCell{category: categoryIndex, series: seriesIndex}]
			if !found {
				continue
			}
			if value < 0 {
				anyNegative = true
			}
			valueY := layout.y(value, lower, upper)
			top := math.Min(valueY, zeroY)
			barHeight := math.Abs(valueY - zeroY)
			if value != 0 && barHeight < 1 {
				barHeight = 1
			}
			x := groupStart + groupWidth*0.075 + float64(seriesIndex)*barWidth
			fmt.Fprintf(&builder, "<rect class=\"bar\" x=\"%s\" y=\"%s\" width=\"%s\" height=\"%s\" fill=\"%s\" data-category=\"%s\"",
				FormatNumber(x), FormatNumber(top), FormatNumber(barWidth), FormatNumber(barHeight),
				chartPalette[seriesIndex%len(chartPalette)], chartEscape(rows.categories[categoryIndex].label))
			if hasSeries {
				fmt.Fprintf(&builder, " data-series=\"%s\"", chartEscape(rows.series[seriesIndex].label))
			}
			fmt.Fprintf(&builder, " data-value=\"%s\"/>\n", chartEscape(FormatNumber(value)))
		}
	}
	builder.WriteString("</g>\n")
	if anyNegative {
		fmt.Fprintf(&builder, "<line class=\"zero-line\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#333333\" stroke-width=\"1\"/>\n",
			FormatNumber(layout.left), FormatNumber(zeroY), FormatNumber(layout.right), FormatNumber(zeroY))
	}

	positions := make([]float64, len(rows.categories))
	for i := range rows.categories {
		positions[i] = layout.left + (float64(i)+0.5)*groupWidth
	}
	chartWriteXLabels(&builder, rows.categories, positions, layout)
	builder.WriteString("</svg>\n")
	return builder.String()
}

// renderLineChart draws one polyline per series in category order. Missing
// cells for a series are skipped; the line still connects the points it has,
// which keeps a sparse series visible instead of erroring.
func renderLineChart(spec ChartSpec, rows *chartRows, hasSeries bool, width, height int) string {
	minimum, maximum := chartValueRange(rows)
	lower, upper, ticks := chartTicks(minimum, maximum)
	entries := chartLegendEntries(rows, hasSeries)
	layout := chartLayoutFor(width, height, entries, 56)

	var builder strings.Builder
	chartWriteHeader(&builder, width, height)
	chartWriteTitle(&builder, width, spec.Title)
	chartWriteLegend(&builder, layout)
	chartWriteAxes(&builder, layout, lower, upper, ticks)

	positions := make([]float64, len(rows.categories))
	if len(rows.categories) == 1 {
		positions[0] = (layout.left + layout.right) / 2
	} else {
		for i := range rows.categories {
			positions[i] = layout.left + float64(i)/float64(len(rows.categories)-1)*(layout.right-layout.left)
		}
	}
	builder.WriteString("<g class=\"lines\">\n")
	for seriesIndex, series := range rows.series {
		var points []string
		for categoryIndex := range rows.categories {
			value, found := rows.values[chartCell{category: categoryIndex, series: seriesIndex}]
			if !found {
				continue
			}
			points = append(points, FormatNumber(positions[categoryIndex])+","+FormatNumber(layout.y(value, lower, upper)))
		}
		if len(points) == 0 {
			continue
		}
		fmt.Fprintf(&builder, "<polyline class=\"line\" points=\"%s\" fill=\"none\" stroke=\"%s\" stroke-width=\"2\"",
			strings.Join(points, " "), chartPalette[seriesIndex%len(chartPalette)])
		if hasSeries {
			fmt.Fprintf(&builder, " data-series=\"%s\"", chartEscape(series.label))
		}
		builder.WriteString("/>\n")
	}
	builder.WriteString("</g>\n")
	chartWriteXLabels(&builder, rows.categories, positions, layout)
	builder.WriteString("</svg>\n")
	return builder.String()
}

// chartScatterPoint is one drawn point: its coordinates in data units and the
// series slot that chooses its colour.
type chartScatterPoint struct {
	x, y   float64
	series int
}

// chartScatterData is the scatter chart's shape: points in row order and series
// in first-seen order, so drawing never iterates a map.
type chartScatterData struct {
	points []chartScatterPoint
	series []chartSeries
}

// chartBuildScatter collects numeric x/y pairs and the optional series in
// first-seen row order. Every cell is read through chartNumberCell, so a null
// or text cell is refused with the row and column that holds it.
func chartBuildScatter(t *Table, xIndex, yIndex, seriesIndex int) (*chartScatterData, error) {
	data := &chartScatterData{}
	seriesLookup := map[string]int{}
	if seriesIndex < 0 {
		data.series = []chartSeries{{key: "", label: ""}}
	}
	for rowIndex := range t.Rows {
		x, err := chartNumberCell(t, rowIndex, xIndex)
		if err != nil {
			return nil, err
		}
		y, err := chartNumberCell(t, rowIndex, yIndex)
		if err != nil {
			return nil, err
		}
		seriesSlot := 0
		if seriesIndex >= 0 {
			seriesValue := t.Cell(rowIndex, seriesIndex)
			seriesKey := chartValueKey(seriesValue)
			slot, found := seriesLookup[seriesKey]
			if !found {
				slot = len(data.series)
				seriesLookup[seriesKey] = slot
				data.series = append(data.series, chartSeries{key: seriesKey, label: seriesValue.String()})
			}
			seriesSlot = slot
		}
		data.points = append(data.points, chartScatterPoint{x: x, y: y, series: seriesSlot})
	}
	return data, nil
}

// chartScatterRange returns the data minimum and maximum of one coordinate. It
// deliberately does not widen to zero: a scatter plot shows the region the
// points occupy, and only the ticks decide where the axes land.
func chartScatterRange(data *chartScatterData, axis string) (float64, float64) {
	minimum := math.Inf(1)
	maximum := math.Inf(-1)
	for _, point := range data.points {
		value := point.x
		if axis == "y" {
			value = point.y
		}
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	if math.IsInf(minimum, 1) && math.IsInf(maximum, -1) {
		return 0, 0
	}
	return minimum, maximum
}

// chartScatterX maps an x value to a pixel column inside the plot rectangle.
func chartScatterX(value, lower, upper float64, layout chartLayout) float64 {
	if upper == lower {
		return layout.left
	}
	return layout.left + (value-lower)/(upper-lower)*(layout.right-layout.left)
}

// chartWriteScatterAxes draws the gridlines, the tick labels for both axes,
// the two axis rules and the axis labels taken from the column names. The two
// axes share the layout rectangle, so the horizontal and vertical gridlines
// meet at the tick intersections.
func chartWriteScatterAxes(builder *strings.Builder, layout chartLayout, xName, yName string,
	xLower, xUpper float64, xTicks []float64, yLower, yUpper float64, yTicks []float64) {
	for _, tick := range yTicks {
		y := layout.y(tick, yLower, yUpper)
		fmt.Fprintf(builder, "<line class=\"gridline\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#e3e3e3\" stroke-width=\"1\"/>\n",
			FormatNumber(layout.left), FormatNumber(y), FormatNumber(layout.right), FormatNumber(y))
		fmt.Fprintf(builder, "<text class=\"y-tick\" x=\"%s\" y=\"%s\" text-anchor=\"end\" font-size=\"11\" fill=\"#333333\">%s</text>\n",
			FormatNumber(layout.left-8), FormatNumber(y+4), chartEscape(FormatNumber(tick)))
	}
	for _, tick := range xTicks {
		x := chartScatterX(tick, xLower, xUpper, layout)
		fmt.Fprintf(builder, "<line class=\"gridline\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#e3e3e3\" stroke-width=\"1\"/>\n",
			FormatNumber(x), FormatNumber(layout.top), FormatNumber(x), FormatNumber(layout.bottom))
		fmt.Fprintf(builder, "<text class=\"x-tick\" x=\"%s\" y=\"%s\" text-anchor=\"middle\" font-size=\"11\" fill=\"#333333\">%s</text>\n",
			FormatNumber(x), FormatNumber(layout.bottom+16), chartEscape(FormatNumber(tick)))
	}
	fmt.Fprintf(builder, "<line class=\"y-axis\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#333333\" stroke-width=\"1\"/>\n",
		FormatNumber(layout.left), FormatNumber(layout.top), FormatNumber(layout.left), FormatNumber(layout.bottom))
	fmt.Fprintf(builder, "<line class=\"x-axis\" x1=\"%s\" y1=\"%s\" x2=\"%s\" y2=\"%s\" stroke=\"#333333\" stroke-width=\"1\"/>\n",
		FormatNumber(layout.left), FormatNumber(layout.bottom), FormatNumber(layout.right), FormatNumber(layout.bottom))
	centreX := (layout.left + layout.right) / 2
	fmt.Fprintf(builder, "<text class=\"x-axis-label\" x=\"%s\" y=\"%s\" text-anchor=\"middle\" font-size=\"12\" fill=\"#333333\">%s</text>\n",
		FormatNumber(centreX), FormatNumber(layout.bottom+36), chartEscape(xName))
	centreY := (layout.top + layout.bottom) / 2
	fmt.Fprintf(builder, "<text class=\"y-axis-label\" x=\"14\" y=\"%s\" text-anchor=\"middle\" font-size=\"12\" fill=\"#333333\" transform=\"rotate(-90 14 %s)\">%s</text>\n",
		FormatNumber(centreY), FormatNumber(centreY), chartEscape(yName))
}

// renderScatterChart draws one circle per row at its numeric x and y position.
// Each point carries data-x, data-y and data-series attributes so a test or a
// consumer can check the geometry without rendering pixels.
func renderScatterChart(t *Table, spec ChartSpec, width, height, xIndex, yIndex, seriesIndex int) (string, error) {
	data, err := chartBuildScatter(t, xIndex, yIndex, seriesIndex)
	if err != nil {
		return "", err
	}
	xMinimum, xMaximum := chartScatterRange(data, "x")
	yMinimum, yMaximum := chartScatterRange(data, "y")
	xLower, xUpper, xTicks := chartTicks(xMinimum, xMaximum)
	yLower, yUpper, yTicks := chartTicks(yMinimum, yMaximum)
	hasSeries := seriesIndex >= 0
	entries := chartSeriesLegendEntries(data.series, hasSeries)
	layout := chartLayoutFor(width, height, entries, 56)

	var builder strings.Builder
	chartWriteHeader(&builder, width, height)
	chartWriteTitle(&builder, width, spec.Title)
	chartWriteLegend(&builder, layout)
	chartWriteScatterAxes(&builder, layout, t.Columns[xIndex].Name, t.Columns[yIndex].Name,
		xLower, xUpper, xTicks, yLower, yUpper, yTicks)

	builder.WriteString("<g class=\"points\">\n")
	for _, point := range data.points {
		cx := chartScatterX(point.x, xLower, xUpper, layout)
		cy := layout.y(point.y, yLower, yUpper)
		seriesLabel := ""
		if hasSeries {
			seriesLabel = data.series[point.series].label
		}
		fmt.Fprintf(&builder, "<circle class=\"point\" cx=\"%s\" cy=\"%s\" r=\"4\" fill=\"%s\" data-x=\"%s\" data-y=\"%s\" data-series=\"%s\"/>\n",
			FormatNumber(cx), FormatNumber(cy), chartPalette[point.series%len(chartPalette)],
			chartEscape(FormatNumber(point.x)), chartEscape(FormatNumber(point.y)), chartEscape(seriesLabel))
	}
	builder.WriteString("</g>\n")
	builder.WriteString("</svg>\n")
	return builder.String(), nil
}

// chartSeriesLegendEntries lists one swatch per series, in first-seen order,
// when the chart actually has a series column.
func chartSeriesLegendEntries(series []chartSeries, hasSeries bool) []chartLegendEntry {
	if !hasSeries {
		return nil
	}
	entries := make([]chartLegendEntry, len(series))
	for i, item := range series {
		entries[i] = chartLegendEntry{label: item.label, color: chartPalette[i%len(chartPalette)]}
	}
	return entries
}

// chartLegendEntries lists the legend rows a chart needs. Bar and line charts
// only show a legend when a series column is set; pie always labels its
// categories because the wedge colours alone would not identify them.
func chartLegendEntries(rows *chartRows, hasSeries bool) []chartLegendEntry {
	return chartSeriesLegendEntries(rows.series, hasSeries)
}

// renderPieChart draws one wedge per data row in row order. The wedge's
// data-angle is its share in degrees; the last wedge is closed at exactly 360
// so a consumer summing the attributes gets a full turn.
func renderPieChart(t *Table, spec ChartSpec, width, height, xIndex, yIndex int) (string, error) {
	labels := make([]string, len(t.Rows))
	values := make([]float64, len(t.Rows))
	total := 0.0
	for rowIndex := range t.Rows {
		value, err := chartNumberCell(t, rowIndex, yIndex)
		if err != nil {
			return "", err
		}
		if value < 0 {
			return "", fmt.Errorf("chart: row %d column %q is negative (%s); pie needs non-negative values",
				rowIndex+1, t.Columns[yIndex].Name, FormatNumber(value))
		}
		labels[rowIndex] = t.Cell(rowIndex, xIndex).String()
		values[rowIndex] = value
		total += value
	}
	if total == 0 {
		return "", fmt.Errorf("chart: pie total is zero")
	}
	entries := make([]chartLegendEntry, len(labels))
	for i, label := range labels {
		entries[i] = chartLegendEntry{label: label, color: chartPalette[i%len(chartPalette)]}
	}
	layout := chartLayoutFor(width, height, entries, 24)
	cx := (layout.left + layout.right) / 2
	cy := (layout.top + layout.bottom) / 2
	radius := math.Min((layout.right-layout.left)/2, (layout.bottom-layout.top)/2) - 8
	if radius < 10 {
		radius = 10
	}

	var builder strings.Builder
	chartWriteHeader(&builder, width, height)
	chartWriteTitle(&builder, width, spec.Title)
	chartWriteLegend(&builder, layout)
	builder.WriteString("<g class=\"pie\">\n")
	start := 0.0
	for i, value := range values {
		end := 360.0
		if i < len(values)-1 {
			end = start + value/total*360
		}
		angle := end - start
		if angle < 0 {
			angle = 0
		}
		fmt.Fprintf(&builder, "<path class=\"wedge\" d=\"%s\" fill=\"%s\" data-category=\"%s\" data-value=\"%s\" data-angle=\"%s\"/>\n",
			chartWedgePath(cx, cy, radius, start, end, angle), chartPalette[i%len(chartPalette)],
			chartEscape(labels[i]), chartEscape(FormatNumber(value)), chartEscape(FormatNumber(angle)))
		start = end
	}
	builder.WriteString("</g>\n")
	builder.WriteString("</svg>\n")
	return builder.String(), nil
}

// chartWedgePath builds a centre-anchored wedge path. A full turn needs two
// half arcs because one arc cannot start and end at the same point; smaller
// wedges use a line to the rim, one arc and a close back to the centre.
func chartWedgePath(cx, cy, radius, start, end, angle float64) string {
	if angle >= 359.999 {
		top := FormatNumber(cx) + "," + FormatNumber(cy-radius)
		bottom := FormatNumber(cx) + "," + FormatNumber(cy+radius)
		arc := FormatNumber(radius) + "," + FormatNumber(radius)
		return "M " + top + " A " + arc + " 0 1 1 " + bottom + " A " + arc + " 0 1 1 " + top
	}
	startX := cx + radius*math.Sin(start*math.Pi/180)
	startY := cy - radius*math.Cos(start*math.Pi/180)
	endX := cx + radius*math.Sin(end*math.Pi/180)
	endY := cy - radius*math.Cos(end*math.Pi/180)
	largeArc := "0"
	if angle > 180 {
		largeArc = "1"
	}
	arc := FormatNumber(radius) + "," + FormatNumber(radius)
	return "M " + FormatNumber(cx) + "," + FormatNumber(cy) +
		" L " + FormatNumber(startX) + "," + FormatNumber(startY) +
		" A " + arc + " 0 " + largeArc + ",1 " + FormatNumber(endX) + "," + FormatNumber(endY) + " Z"
}
