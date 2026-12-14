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
	cases := []struct {
		name  string
		table *Table
		spec  ChartSpec
	}{
		{"bar", barTable, ChartSpec{Kind: "bar", X: "category", Y: "value", Title: "Bar"}},
		{"bar-series", barTable, ChartSpec{Kind: "bar", X: "category", Y: "value", Series: "category", Title: "Bar"}},
		{"line", lineTable, ChartSpec{Kind: "line", X: "category", Y: "value", Title: "Line"}},
		{"pie", pieTable, ChartSpec{Kind: "pie", X: "category", Y: "value", Title: "Pie"}},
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
		{"unknown-kind", validTable, ChartSpec{Kind: "scatter", X: "x", Y: "y"}, "unknown kind"},
		{"unknown-x", validTable, ChartSpec{Kind: "bar", X: "missing", Y: "y"}, "X column"},
		{"text-y", textYTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "number column"},
		{"null-y", nullYTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "row 1 column \"y\""},
		{"negative-pie", negativePieTable, ChartSpec{Kind: "pie", X: "x", Y: "y"}, "negative"},
		{"empty-table", emptyTable, ChartSpec{Kind: "bar", X: "x", Y: "y"}, "no data rows"},
		{"unknown-series", validTable, ChartSpec{Kind: "line", X: "x", Y: "y", Series: "missing"}, "series column"},
		{"width-too-small", validTable, ChartSpec{Kind: "bar", X: "x", Y: "y", Width: 100}, "width"},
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
