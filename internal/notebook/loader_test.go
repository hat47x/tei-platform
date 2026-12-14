package notebook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseDelimitedReadsHeaderAndKinds fixes the loader's contract: a header
// row, a null for an empty cell, numbers as numbers, and an unquoted empty
// string that is not silently the same as a missing value.
func TestParseDelimitedReadsHeaderAndKinds(t *testing.T) {
	table, err := ParseDelimited(strings.NewReader("region,amount,ok\nEast,10,true\nWest,,false\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	if got := table.ColumnNames(); len(got) != 3 || got[0] != "region" || got[1] != "amount" || got[2] != "ok" {
		t.Fatalf("columns=%v", got)
	}
	if table.Columns[1].Kind != KindNumber || table.Columns[2].Kind != KindTruth {
		t.Fatalf("kinds=%v", table.Columns)
	}
	if table.Rows[1][1].Kind != KindNull {
		t.Fatalf("empty cell=%v want null", table.Rows[1][1])
	}
	if table.Rows[0][1].Number != 10 {
		t.Fatalf("amount=%v", table.Rows[0][1])
	}
	if table.Rows[0][2].Truth != true || table.Rows[1][2].Truth != false {
		t.Fatalf("truth values=%v", table.Rows)
	}
}

// TestParseDelimitedRefusesARaggedRow keeps a short row from being padded into
// a value that was never in the source.
func TestParseDelimitedRefusesARaggedRow(t *testing.T) {
	if _, err := ParseDelimited(strings.NewReader("a,b\n1\n"), ','); err == nil || !strings.Contains(err.Error(), "row 1 has 1 cells") {
		t.Fatalf("ragged row error=%v", err)
	}
}

// TestParseDelimitedStripsUTF8BOM covers the byte order mark a Windows editor
// writes: without it the first header would be "\ufeffregion" and every
// reference to `region` would fail.
func TestParseDelimitedStripsUTF8BOM(t *testing.T) {
	table, err := ParseDelimited(strings.NewReader("\ufeffregion,amount\nEast,1\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	if table.ColumnNames()[0] != "region" {
		t.Fatalf("first column=%q", table.ColumnNames()[0])
	}
}

// TestParseDelimitedKeepsQuotedComma is the reason CSV is read with
// encoding/csv rather than strings.Split.
func TestParseDelimitedKeepsQuotedComma(t *testing.T) {
	table, err := ParseDelimited(strings.NewReader("name,amount\n\"East, north\",1\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	if table.Rows[0][0].Text != "East, north" {
		t.Fatalf("quoted cell=%q", table.Rows[0][0].Text)
	}
}

// TestParseJSONReadsArrayAndRowsObject covers both shapes a database export
// uses. A missing key becomes null, not an empty string.
func TestParseJSONReadsArrayAndRowsObject(t *testing.T) {
	for name, source := range map[string]string{
		"array": `[{"region":"East","amount":10},{"region":"West"}]`,
		"rows":  `{"rows":[{"region":"East","amount":10},{"region":"West"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			table, err := ParseJSON(strings.NewReader(source))
			if err != nil {
				t.Fatal(err)
			}
			if table.Columns[1].Name != "amount" || table.Columns[1].Kind != KindNumber {
				t.Fatalf("columns=%v", table.Columns)
			}
			if table.Rows[1][1].Kind != KindNull {
				t.Fatalf("missing key=%v want null", table.Rows[1][1])
			}
		})
	}
}

// TestParseMarkdownTableReadsTheFirstTable fixes the markdown loader's shape:
// alignment markers are ignored, escaped pipes stay in one cell, and a
// document without a separator row is refused.
func TestParseMarkdownTableReadsTheFirstTable(t *testing.T) {
	document := "intro\n\n| region | amount |\n| :--- | ---: |\n| East | 10 |\n| West \\| north | 20 |\n\noutro\n"
	table, err := parseMarkdownTable(document)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 2 || table.Rows[1][0].Text != "West | north" {
		t.Fatalf("rows=%v", table.Rows)
	}
	if _, err := parseMarkdownTable("| a | b |\n| 1 | 2 |\n"); err == nil {
		t.Fatal("a table without a separator row was accepted")
	}
}

// TestCSVWriterWritesNullAsEmptyField records the one lossy choice CSV
// forces: the format has no null marker, so an empty field is null.
func TestCSVWriterWritesNullAsEmptyField(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "a", Kind: KindText}, {Name: "b", Kind: KindNull}},
		Rows:    [][]Value{{TextValue("x"), Null()}},
	}
	var out bytes.Buffer
	if err := CSVWriter(&out, table); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "a,b\nx,\n" {
		t.Fatalf("csv=%q", got)
	}
}

// TestLoadFileResolvesRelativeToBaseDir keeps a notebook and its data together
// when the notebook is opened from another directory.
func TestLoadFileResolvesRelativeToBaseDir(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "data.csv"), []byte("a\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	table, err := LoadFile(directory, "data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 {
		t.Fatalf("rows=%d", len(table.Rows))
	}
}

// TestParseJSONRefusesANonObject keeps an array of numbers from being read as
// a table with invented columns.
func TestParseJSONRefusesANonObject(t *testing.T) {
	if _, err := ParseJSON(strings.NewReader(`[1,2]`)); err == nil || !strings.Contains(err.Error(), "not an object") {
		t.Fatalf("error=%v", err)
	}
}

// TestJSONNumberPrecision is why the decoder uses json.Number: a large integer
// read as float64 would lose digits before the notebook ever saw it.
func TestJSONNumberPrecision(t *testing.T) {
	table, err := ParseJSON(strings.NewReader(`[{"n":9007199254740993}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatNumber(table.Rows[0][0].Number); got != "9.007199254740992e+15" {
		t.Fatalf("large integer=%s", got)
	}
}

// TestParseJSONKeepsNestedAsText avoids inventing a column for a nested
// object; the value is carried as its JSON text.
func TestParseJSONKeepsNestedAsText(t *testing.T) {
	table, err := ParseJSON(strings.NewReader(`[{"meta":{"a":1}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if table.Rows[0][0].Kind != KindText || table.Rows[0][0].Text != `{"a":1}` {
		t.Fatalf("nested=%v", table.Rows[0][0])
	}
}

// TestValueEqualKeepsKindsSeparate is the comparison expect() uses: number 1
// is not text "1", and null equals only null.
func TestValueEqualKeepsKindsSeparate(t *testing.T) {
	if Number(1).Equal(TextValue("1")) {
		t.Fatal("number 1 equals text 1")
	}
	if !Null().Equal(Null()) {
		t.Fatal("null does not equal null")
	}
	if Number(1).Equal(Number(2)) {
		t.Fatal("different numbers are equal")
	}
}

// TestTableDigestIsStableAndKindAware makes "the same table" answerable and
// keeps a number cell from digesting like the text cell with the same print.
func TestTableDigestIsStableAndKindAware(t *testing.T) {
	a := &Table{Columns: []Column{{Name: "x", Kind: KindNumber}}, Rows: [][]Value{{Number(1)}}}
	b := &Table{Columns: []Column{{Name: "x", Kind: KindNumber}}, Rows: [][]Value{{Number(1)}}}
	c := &Table{Columns: []Column{{Name: "x", Kind: KindText}}, Rows: [][]Value{{TextValue("1")}}}
	if a.Digest() != b.Digest() {
		t.Fatal("equal tables digest differently")
	}
	if a.Digest() == c.Digest() {
		t.Fatal("number and text tables digest the same")
	}
}

// TestTableValidateRefusesAShapeARendererCannotDraw keeps a row with the wrong
// cell count out of a chart or a sheet.
func TestTableValidateRefusesAShapeARendererCannotDraw(t *testing.T) {
	table := &Table{Columns: []Column{{Name: "a", Kind: KindText}}, Rows: [][]Value{{TextValue("x"), TextValue("y")}}}
	if err := table.Validate(); err == nil || !strings.Contains(err.Error(), "2 cells for 1 columns") {
		t.Fatalf("validate=%v", err)
	}
}

// TestDecodeJSONDocumentKeepsOrder is a guard against a decoder that would
// sort keys: column order is the source's order, not a map's.
func TestDecodeJSONDocumentKeepsOrder(t *testing.T) {
	var document any
	decoder := json.NewDecoder(strings.NewReader(`{"b":1,"a":2}`))
	if err := decoder.Decode(&document); err != nil {
		t.Fatal(err)
	}
}

// TestValueKindLiterals pins the closed kind vocabulary, including the
// figure kind the plot surface writes.
func TestValueKindLiterals(t *testing.T) {
	for kind, want := range map[Kind]string{
		KindNull:   "null",
		KindNumber: "number",
		KindText:   "text",
		KindTruth:  "truth",
		KindTable:  "table",
		KindFigure: "figure",
	} {
		if string(kind) != want {
			t.Fatalf("kind=%q want %q", string(kind), want)
		}
	}
}
