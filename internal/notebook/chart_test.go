package notebook

import (
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"
)

// chartTestWellFormed checks that a render is one well-formed XML document
// whose root is <svg>. It walks tokens rather than decoding into structs so it
// makes no assumption about the element set the renderer uses.
func chartTestWellFormed(t *testing.T, svg string) {
	t.Helper()
	if !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("figure does not start with <svg: %.40q", svg)
	}
	decoder := xml.NewDecoder(strings.NewReader(svg))
	depth := 0
	roots := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("figure is not well-formed XML: %v", err)
		}
		switch token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
			if depth < 0 {
				t.Fatalf("figure closes more elements than it opens")
			}
		}
	}
	if roots != 1 || depth != 0 {
		t.Fatalf("figure has %d roots and depth %d; want one balanced root", roots, depth)
	}
}

// chartTestAttrs returns every start element with the given local name as a
// decoded attribute map. Attribute values arrive XML-unescaped, so a test can
// compare them to the original label.
func chartTestAttrs(t *testing.T, svg, local string) []map[string]string {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(svg))
	var found []map[string]string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("figure is not well-formed XML: %v", err)
		}
		element, ok := token.(xml.StartElement)
		if !ok || element.Name.Local != local {
			continue
		}
		attributes := map[string]string{}
		for _, attr := range element.Attr {
			attributes[attr.Name.Local] = attr.Value
		}
		found = append(found, attributes)
	}
	return found
}

func chartTestFloat(t *testing.T, value string) float64 {
	t.Helper()
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		t.Fatalf("attribute value %q is not a number: %v", value, err)
	}
	return parsed
}

// chartTestTexts returns the character content of every element with the given
// local name, optionally restricted to an exact class attribute (pass "" to
// accept any class). Labels are XML-escaped on the way out, so decoding here
// proves a test sees the original text rather than the escaped form.
func chartTestTexts(t *testing.T, svg, local, class string) []string {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(svg))
	var found []string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("figure is not well-formed XML: %v", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != local {
			continue
		}
		if class != "" {
			wanted := false
			for _, attr := range start.Attr {
				if attr.Name.Local == "class" && attr.Value == class {
					wanted = true
				}
			}
			if !wanted {
				continue
			}
		}
		var text strings.Builder
		for {
			inner, err := decoder.Token()
			if err != nil {
				t.Fatalf("figure is not well-formed XML: %v", err)
			}
			if characters, ok := inner.(xml.CharData); ok {
				text.Write([]byte(characters))
			}
			if end, ok := inner.(xml.EndElement); ok && end.Name.Local == local {
				break
			}
			if nested, ok := inner.(xml.StartElement); ok {
				t.Fatalf("element <%s> unexpectedly contains element <%s>", local, nested.Name.Local)
			}
		}
		found = append(found, text.String())
	}
	return found
}

func TestChartValidSVG(t *testing.T) {
	barTable := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(4)},
			{TextValue("B"), Number(7)},
			{TextValue("C"), Number(2)},
		},
	}
	lineTable := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
			{TextValue("B"), Number(3)},
			{TextValue("C"), Number(2)},
		},
	}
	pieTable := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
			{TextValue("B"), Number(3)},
		},
	}
	scatterTable := &Table{
		Columns: []Column{
			{Name: "x", Kind: KindNumber},
			{Name: "y", Kind: KindNumber},
			{Name: "series", Kind: KindText},
		},
		Rows: [][]Value{
			{Number(1), Number(2), TextValue("one")},
			{Number(3), Number(4), TextValue("two")},
		},
	}
	cases := []struct {
		name  string
		table *Table
		spec  ChartSpec
	}{
		{"bar", barTable, ChartSpec{Kind: "bar", X: "category", Y: "value", Title: "Bar"}},
		{"bar-series", barTable, ChartSpec{Kind: "bar", X: "category", Y: "value", Series: "category", Title: "Bar"}},
		{"line", lineTable, ChartSpec{Kind: "line", X: "category", Y: "value", Title: "Line"}},
		{"pie", pieTable, ChartSpec{Kind: "pie", X: "category", Y: "value", Title: "Pie"}},
		{"scatter", scatterTable, ChartSpec{Kind: "scatter", X: "x", Y: "y", Title: "Scatter"}},
		{"scatter-series", scatterTable, ChartSpec{Kind: "scatter", X: "x", Y: "y", Series: "series", Title: "Scatter"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			svg, err := RenderChart(testCase.table, testCase.spec)
			if err != nil {
				t.Fatalf("RenderChart: %v", err)
			}
			chartTestWellFormed(t, svg)
		})
	}
}

func TestChartDeterminism(t *testing.T) {
	table := &Table{
		Columns: []Column{
			{Name: "category", Kind: KindText},
			{Name: "series", Kind: KindText},
			{Name: "value", Kind: KindNumber},
		},
		Rows: [][]Value{
			{TextValue("A"), TextValue("one"), Number(3)},
			{TextValue("B"), TextValue("one"), Number(-1)},
			{TextValue("A"), TextValue("two"), Number(5)},
			{TextValue("B"), TextValue("two"), Number(2)},
		},
	}
	pieTable := &Table{
		Columns: []Column{
			{Name: "category", Kind: KindText},
			{Name: "series", Kind: KindText},
			{Name: "value", Kind: KindNumber},
		},
		Rows: [][]Value{
			{TextValue("A"), TextValue("one"), Number(3)},
			{TextValue("B"), TextValue("one"), Number(1)},
			{TextValue("A"), TextValue("two"), Number(5)},
			{TextValue("B"), TextValue("two"), Number(2)},
		},
	}
	for _, kind := range []string{"bar", "line", "pie"} {
		t.Run(kind, func(t *testing.T) {
			spec := ChartSpec{Kind: kind, X: "category", Y: "value", Title: "Deterministic"}
			renderTable := table
			if kind == "pie" {
				renderTable = pieTable
			} else {
				spec.Series = "series"
			}
			first, err := RenderChart(renderTable, spec)
			if err != nil {
				t.Fatalf("first render: %v", err)
			}
			second, err := RenderChart(renderTable, spec)
			if err != nil {
				t.Fatalf("second render: %v", err)
			}
			if first != second {
				t.Fatalf("%s renders differ between calls", kind)
			}
		})
	}
}

func TestChartBarGeometry(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("small"), Number(10)},
			{TextValue("large"), Number(20)},
		},
	}
	svg, err := RenderChart(table, ChartSpec{Kind: "bar", X: "category", Y: "value"})
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)

	heights := map[string]float64{}
	for _, attrs := range chartTestAttrs(t, svg, "rect") {
		value, ok := attrs["data-value"]
		if !ok {
			continue
		}
		heights[value] = chartTestFloat(t, attrs["height"])
	}
	if len(heights) != 2 {
		t.Fatalf("found %d data bars, want 2 (bars: %v)", len(heights), heights)
	}
	small, ok := heights["10"]
	if !ok {
		t.Fatalf("no bar for value 10")
	}
	large, ok := heights["20"]
	if !ok {
		t.Fatalf("no bar for value 20")
	}
	if !(large > small) {
		t.Fatalf("bar heights: value 20 = %v, value 10 = %v; the taller value must draw taller", large, small)
	}
}

func TestChartPieAngles(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
			{TextValue("B"), Number(2)},
			{TextValue("C"), Number(3)},
		},
	}
	svg, err := RenderChart(table, ChartSpec{Kind: "pie", X: "category", Y: "value"})
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)

	paths := chartTestAttrs(t, svg, "path")
	if len(paths) != 3 {
		t.Fatalf("found %d wedges, want 3", len(paths))
	}
	total := 0.0
	for _, attrs := range paths {
		angle, ok := attrs["data-angle"]
		if !ok {
			t.Fatalf("wedge has no data-angle: %v", attrs)
		}
		total += chartTestFloat(t, angle)
	}
	if math.Abs(total-360) > 0.01 {
		t.Fatalf("wedge angles sum to %v, want 360 within 0.01", total)
	}
}

func TestChartErrors(t *testing.T) {
	validTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
			{TextValue("B"), Number(2)},
		},
	}
	textYTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindText}},
		Rows: [][]Value{
			{TextValue("A"), TextValue("one")},
		},
	}
	nullYTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Null()},
		},
	}
	textXTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
		},
	}
	nullXScatterTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindNumber}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{Null(), Number(1)},
		},
	}
	nullYScatterTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindNumber}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{Number(1), Null()},
		},
	}
	negativePieTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("A"), Number(1)},
			{TextValue("B"), Number(-2)},
		},
	}
	emptyTable := &Table{
		Columns: []Column{{Name: "x", Kind: KindText}, {Name: "y", Kind: KindNumber}},
	}
	cases := []struct {
		name     string
		table    *Table
		spec     ChartSpec
		contains string
	}{
		{"unknown-kind", validTable, ChartSpec{Kind: "radar", X: "x", Y: "y"}, "unknown kind"},
		{"unknown-x", validTable, ChartSpec{Kind: "bar", X: "missing", Y: "y"}, "X column"},
		{"text-y", textYTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "number column"},
		{"null-y", nullYTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "row 1 column \"y\""},
		{"negative-pie", negativePieTable, ChartSpec{Kind: "pie", X: "x", Y: "y"}, "negative"},
		{"empty-table", emptyTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "no data rows"},
		{"unknown-series", validTable, ChartSpec{Kind: "line", X: "x", Y: "y", Series: "missing"}, "series column"},
		{"width-too-small", validTable, ChartSpec{Kind: "bar", X: "x", Y: "y", Width: 100}, "width"},
		{"scatter-text-x", textXTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "X column"},
		{"scatter-text-y", textYTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "number column"},
		{"scatter-null-x", nullXScatterTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "row 1 column \"x\""},
		{"scatter-null-y", nullYScatterTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "row 1 column \"y\""},
		{"scatter-empty-table", emptyTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "no data rows"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := RenderChart(testCase.table, testCase.spec)
			if err == nil {
				t.Fatalf("RenderChart accepted an invalid spec")
			}
			if !strings.Contains(err.Error(), testCase.contains) {
				t.Fatalf("error %q does not mention %q", err, testCase.contains)
			}
		})
	}
}

func TestChartXMLEscaping(t *testing.T) {
	label := `<&"`
	table := &Table{
		Columns: []Column{{Name: "category", Kind: KindText}, {Name: "value", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue(label), Number(5)},
		},
	}
	svg, err := RenderChart(table, ChartSpec{Kind: "bar", X: "category", Y: "value"})
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)
	if strings.Contains(svg, `data-category="<&`) {
		t.Fatalf("category label was written unescaped")
	}
	found := false
	for _, attrs := range chartTestAttrs(t, svg, "rect") {
		if attrs["data-category"] == label {
			found = true
		}
	}
	if !found {
		t.Fatalf("no bar carries the decoded category label %q", label)
	}
}

// TestChartScatterGeometry renders a scatter figure and checks, without
// consulting the renderer's internals, that it is one well-formed SVG in
// default size with about five ticks per axis, that a larger data-x maps
// further right and a larger data-y maps higher, and that two renders are
// byte-identical.
func TestChartScatterGeometry(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "x", Kind: KindNumber}, {Name: "y", Kind: KindNumber}},
		Rows: [][]Value{
			{Number(10), Number(10)},
			{Number(30), Number(30)},
		},
	}
	spec := ChartSpec{Kind: "scatter", X: "x", Y: "y", Title: "Scatter"}
	svg, err := RenderChart(table, spec)
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)
	if !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("scatter figure does not start with <svg")
	}
	second, err := RenderChart(table, spec)
	if err != nil {
		t.Fatalf("second render: %v", err)
	}
	if svg != second {
		t.Fatalf("scatter renders differ between calls")
	}

	roots := chartTestAttrs(t, svg, "svg")
	if len(roots) != 1 {
		t.Fatalf("found %d svg roots, want 1", len(roots))
	}
	if roots[0]["width"] != "640" || roots[0]["height"] != "360" {
		t.Fatalf("default size is %sx%s, want 640x360", roots[0]["width"], roots[0]["height"])
	}

	for _, axis := range []string{"x-tick", "y-tick"} {
		count := 0
		for _, attrs := range chartTestAttrs(t, svg, "text") {
			if attrs["class"] == axis {
				count++
			}
		}
		if count < 4 || count > 7 {
			t.Fatalf("%s labels: found %d, want about five (4..7)", axis, count)
		}
	}

	points := chartTestAttrs(t, svg, "circle")
	if len(points) != 2 {
		t.Fatalf("found %d points, want 2", len(points))
	}
	byX := map[string]map[string]string{}
	for _, attrs := range points {
		if attrs["class"] != "point" {
			t.Fatalf("point element has class %q, want \"point\"", attrs["class"])
		}
		if attrs["r"] != "4" {
			t.Fatalf("point radius is %q, want 4", attrs["r"])
		}
		byX[attrs["data-x"]] = attrs
	}
	left, ok := byX["10"]
	if !ok {
		t.Fatalf("no point with data-x 10: %v", byX)
	}
	right, ok := byX["30"]
	if !ok {
		t.Fatalf("no point with data-x 30: %v", byX)
	}
	if chartTestFloat(t, right["cx"]) <= chartTestFloat(t, left["cx"]) {
		t.Fatalf("data-x 30 cx=%s is not right of data-x 10 cx=%s", right["cx"], left["cx"])
	}
	if chartTestFloat(t, right["cy"]) >= chartTestFloat(t, left["cy"]) {
		t.Fatalf("data-y 30 cy=%s is not above data-y 10 cy=%s", right["cy"], left["cy"])
	}
	if left["data-y"] != "10" || right["data-y"] != "30" {
		t.Fatalf("point data-y attributes are %q and %q, want 10 and 30", left["data-y"], right["data-y"])
	}
}

// TestChartScatterSeriesLegend checks that a Series column colours points by
// series, keeps the first-seen order, and draws one legend entry per series.
func TestChartScatterSeriesLegend(t *testing.T) {
	table := &Table{
		Columns: []Column{
			{Name: "x", Kind: KindNumber},
			{Name: "y", Kind: KindNumber},
			{Name: "series", Kind: KindText},
		},
		Rows: [][]Value{
			{Number(1), Number(1), TextValue(`beta"&`)},
			{Number(2), Number(2), TextValue(`alpha<&`)},
			{Number(3), Number(3), TextValue(`beta"&`)},
		},
	}
	svg, err := RenderChart(table, ChartSpec{Kind: "scatter", X: "x", Y: "y", Series: "series"})
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)

	fills := map[string]string{}
	for _, attrs := range chartTestAttrs(t, svg, "circle") {
		fills[attrs["data-series"]] = attrs["fill"]
	}
	if len(fills) != 2 {
		t.Fatalf("found %d series among points, want 2 (fills: %v)", len(fills), fills)
	}
	firstFill, ok := fills[`beta"&`]
	if !ok {
		t.Fatalf("no point belongs to the first-seen series: %v", fills)
	}
	secondFill := fills[`alpha<&`]
	if firstFill == secondFill {
		t.Fatalf("series fills are both %q; series must be distinguishable", firstFill)
	}

	labels := chartTestTexts(t, svg, "text", "legend-label")
	if len(labels) != 2 {
		t.Fatalf("found %d legend labels, want 2: %v", len(labels), labels)
	}
	if labels[0] != `beta"&` || labels[1] != `alpha<&` {
		t.Fatalf("legend labels are %q, want first-seen order beta then alpha", labels)
	}
	if strings.Contains(svg, `beta"&`) || strings.Contains(svg, `alpha<&`) {
		t.Fatalf("series label was written unescaped")
	}
}

// TestChartScatterEscapesAxisLabels checks that axis labels come from the
// column names and are XML-escaped as text content.
func TestChartScatterEscapesAxisLabels(t *testing.T) {
	xName := `x<&`
	yName := `y<&`
	table := &Table{
		Columns: []Column{{Name: xName, Kind: KindNumber}, {Name: yName, Kind: KindNumber}},
		Rows: [][]Value{
			{Number(1), Number(2)},
		},
	}
	svg, err := RenderChart(table, ChartSpec{Kind: "scatter", X: xName, Y: yName})
	if err != nil {
		t.Fatalf("RenderChart: %v", err)
	}
	chartTestWellFormed(t, svg)
	if strings.Contains(svg, xName) || strings.Contains(svg, yName) {
		t.Fatalf("axis column name was written unescaped")
	}
	xLabels := chartTestTexts(t, svg, "text", "x-axis-label")
	if len(xLabels) != 1 || xLabels[0] != xName {
		t.Fatalf("x axis labels are %q, want [%q]", xLabels, xName)
	}
	yLabels := chartTestTexts(t, svg, "text", "y-axis-label")
	if len(yLabels) != 1 || yLabels[0] != yName {
		t.Fatalf("y axis labels are %q, want [%q]", yLabels, yName)
	}
}
