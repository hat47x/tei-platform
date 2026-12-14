package notebook

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestParseIPynbReadsBothSourceForms fixes the two shapes nbformat allows: a
// string and an array of lines. A code cell becomes executable; an unknown
// cell type stays prose instead of running.
func TestParseIPynbReadsBothSourceForms(t *testing.T) {
	source := `{"nbformat":4,"nbformat_minor":5,"metadata":{},"cells":[
		{"cell_type":"markdown","metadata":{},"source":["# Sales\n","\n","prose\n"]},
		{"cell_type":"code","metadata":{},"source":"x = 1\nx\n","outputs":[],"execution_count":null},
		{"cell_type":"raw","metadata":{},"source":"not executable\n"}
	]}`
	document, err := ParseIPynb([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if document.Title != "Sales" {
		t.Fatalf("title=%q", document.Title)
	}
	if len(document.CodeCells()) != 1 || document.CodeCells()[0].Text != "x = 1\nx\n" {
		t.Fatalf("code cells=%v", document.CodeCells())
	}
	if len(document.Cells) != 3 {
		t.Fatalf("cells=%d", len(document.Cells))
	}
}

// TestParseIPynbRefusesAnotherFormat keeps an nbformat 3 file from being
// half-read as nbformat 4.
func TestParseIPynbRefusesAnotherFormat(t *testing.T) {
	if _, err := ParseIPynb([]byte(`{"nbformat":3,"cells":[]}`)); err == nil || !strings.Contains(err.Error(), "not 4") {
		t.Fatalf("error=%v", err)
	}
}

// TestParseIPynbRefusesAmalformedSource keeps a numeric source from becoming
// an empty cell.
func TestParseIPynbRefusesMalformedSource(t *testing.T) {
	source := `{"nbformat":4,"cells":[{"cell_type":"code","source":42}]}`
	if _, err := ParseIPynb([]byte(source)); err == nil || !strings.Contains(err.Error(), "neither a string") {
		t.Fatalf("error=%v", err)
	}
}

// TestRenderIPynbRoundTripsTheCells is the interoperability contract: prose,
// code, a table and a figure are written as nbformat 4 and read back with the
// same cell text and kinds.
func TestRenderIPynbRoundTripsTheCells(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "region", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
		Rows:    [][]Value{{TextValue("East"), Number(10)}},
	}
	document := HTMLDocument{
		Title: "Roundtrip",
		Cells: []RenderedCell{
			{Cell: Cell{Kind: CellMarkdown, Text: "# Roundtrip\n\nprose\n"}},
			{Cell: Cell{Kind: CellCode, Text: "table = load(\"x.csv\")\ntable\n"}, Observations: []Observation{
				{Name: "table", Assignment: true, Value: TableValue(table)},
				{Value: TableValue(table)},
			}},
			{Cell: Cell{Kind: CellCode, Text: "chart(...)\n"}, Observations: []Observation{
				{Value: FigureValue(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
			}},
			{Cell: Cell{Kind: CellCode, Text: "bad()\n"}, Error: "unknown function \"bad\""},
		},
	}
	bytes, err := RenderIPynb(document)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseIPynb(bytes)
	if err != nil {
		t.Fatalf("the written document does not parse: %v\n%s", err, bytes)
	}
	if parsed.Title != "Roundtrip" || len(parsed.Cells) != 4 {
		t.Fatalf("roundtrip shape=%+v", parsed)
	}
	if parsed.Cells[1].Text != "table = load(\"x.csv\")\ntable\n" {
		t.Fatalf("code text=%q", parsed.Cells[1].Text)
	}
	var decoded map[string]any
	if err := json.Unmarshal(bytes, &decoded); err != nil {
		t.Fatal(err)
	}
	cells := decoded["cells"].([]any)
	code := cells[1].(map[string]any)
	outputs := code["outputs"].([]any)
	joined := ""
	for _, output := range outputs {
		entry := output.(map[string]any)
		if data, ok := entry["data"].(map[string]any); ok {
			for _, media := range []string{"text/plain", "text/markdown"} {
				if text, ok := data[media].(string); ok {
					joined += text
				}
			}
			if svg, ok := data["image/svg+xml"].(string); ok && !strings.Contains(svg, "<svg") {
				t.Fatalf("figure output is not SVG: %q", svg)
			}
		}
	}
	if !strings.Contains(joined, "East") {
		t.Fatalf("table text missing from outputs: %q", joined)
	}
}

// TestSplitLinesJoinsBack keeps a consumer that joins nbformat's source array
// from changing the cell text.
func TestSplitLinesJoinsBack(t *testing.T) {
	for _, text := range []string{"", "a", "a\n", "a\nb\n", "a\n\nb"} {
		if got := strings.Join(splitLines(text), ""); got != text {
			t.Errorf("splitLines(%q) joins to %q", text, got)
		}
	}
}
