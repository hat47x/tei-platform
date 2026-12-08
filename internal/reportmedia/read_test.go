package reportmedia_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/reportmedia"
)

// The rows below are written by hand, not produced by this package. They state
// the three states a read can report and the values it observed, so the expected
// printed text comes from the fixture rather than from the adapter's output.
//
// The three constants are named directly as well as used as text, so a rename of
// a read state is a failing test rather than a document that silently stops
// mapping one state to a drawn value.
func TestReadStateConstantsAreTheThreeStatesTheDocumentDraws(t *testing.T) {
	if reportmedia.ReadStatePresent != "present" ||
		reportmedia.ReadStateNull != "null" ||
		reportmedia.ReadStateNotFetched != "not-fetched" {
		t.Fatalf("read states = %q, %q, %q",
			reportmedia.ReadStatePresent, reportmedia.ReadStateNull, reportmedia.ReadStateNotFetched)
	}
	if reportmedia.StateValue != "value" || reportmedia.StateNull != "null" || reportmedia.StateNotFetched != "not-fetched" {
		t.Fatalf("document states = %q, %q, %q",
			reportmedia.StateValue, reportmedia.StateNull, reportmedia.StateNotFetched)
	}
}
func readRowsFixture() reportmedia.ReadRows {
	return reportmedia.ReadRows{
		KeyAttributes: []string{"sales.order.order_id"},
		Rows: []reportmedia.ReadRow{
			{
				Key: "1001",
				Fields: map[string]reportmedia.ReadField{
					"sales.order_line.line_number": {State: "present", Value: "1"},
					"sales.order_line.item_code":   {State: "present", Value: "A-100"},
					"sales.order_line.quantity":    {State: "present", Value: "2.500"},
				},
			},
			{
				Key: "1002",
				Fields: map[string]reportmedia.ReadField{
					"sales.order_line.line_number": {State: "present", Value: "2"},
					"sales.order_line.item_code":   {State: "null"},
					"sales.order_line.quantity":    {State: "not-fetched"},
				},
			},
		},
	}
}

func headerDetailReadDocument(t *testing.T) reportmedia.Document {
	t.Helper()
	view, err := applicationview.BuildHeaderDetail(headerDetailWorld(), "order_entry", "order_entry.order_lines")
	if err != nil {
		t.Fatal(err)
	}
	return reportmedia.FromHeaderDetailRead(view, readRowsFixture())
}

// A cell the read observed carries its value; a NULL carries the NULL marker; a
// value the read did not return carries the not-fetched marker. The three must
// not collapse into one blank.
func TestReadDocumentKeepsTheThreeCellStatesApart(t *testing.T) {
	document := headerDetailReadDocument(t)
	var table *reportmedia.Table
	for _, section := range document.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if table == nil {
		t.Fatal("the read-backed document has no detail table")
	}
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %d, want the read's two rows", len(table.Rows))
	}
	// Column 0 is the key, then line_number, item_code, quantity.
	first := table.Rows[0]
	if first[1].Display() != "1" || first[2].Display() != "A-100" || first[3].Display() != "2.500" {
		t.Fatalf("the first row lost the observed values: %+v", first)
	}
	// The decimal keeps the text the read produced: 2.500 must not become 2.5.
	if first[3].Text != "2.500" {
		t.Fatalf("a decimal was reformatted: %q", first[3].Text)
	}
	second := table.Rows[1]
	if second[2].State != reportmedia.StateNull || second[2].Display() != "(null)" {
		t.Fatalf("a NULL cell became %+v", second[2])
	}
	if second[3].State != reportmedia.StateNotFetched || second[3].Display() != "—" {
		t.Fatalf("a not-fetched cell became %+v", second[3])
	}
	// All three states are visibly different on paper.
	displays := map[string]bool{
		first[1].Display():  true,
		second[2].Display(): true,
		second[3].Display(): true,
	}
	if len(displays) != 3 {
		t.Fatalf("the three states print the same: %v", displays)
	}
}

// The key is printed even when the read did not also return it as a field: the
// row was identified by it, so it is observed.
func TestReadDocumentPrintsTheRowKey(t *testing.T) {
	document := headerDetailReadDocument(t)
	var table *reportmedia.Table
	for _, section := range document.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if table.Rows[0][0].Display() != "1001" || table.Rows[1][0].Display() != "1002" {
		t.Fatalf("the key column does not carry the read's keys: %+v", table.Rows)
	}
}

// A read whose row set is absent says so, and a read that returned zero rows
// says something different from a read that returned nothing at all.
func TestReadDocumentSeparatesNoRowsFromNotRead(t *testing.T) {
	view, err := applicationview.BuildHeaderDetail(headerDetailWorld(), "order_entry", "order_entry.order_lines")
	if err != nil {
		t.Fatal(err)
	}
	notRead := reportmedia.FromHeaderDetailRead(view, reportmedia.ReadRows{})
	var table *reportmedia.Table
	for _, section := range notRead.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if !table.RowsNotFetched {
		t.Fatal("a read that returned no row set did not mark the table")
	}

	zero := reportmedia.FromHeaderDetailRead(view, reportmedia.ReadRows{Rows: []reportmedia.ReadRow{}})
	for _, section := range zero.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if table.RowsNotFetched {
		t.Fatal("a read that returned zero rows claimed its rows were not fetched")
	}
	note := zero.Sections[len(zero.Sections)-1]
	if note.Heading != "Notes" {
		t.Fatalf("a zero-row read carries no note: %+v", note)
	}
	found := false
	for _, text := range note.Notes {
		if strings.Contains(text, "No row was returned") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the note does not separate no-rows from not-read: %v", note.Notes)
	}
}

// A browse read carries the rows the query returned, under the view's columns.
func TestBrowseReadDocumentCarriesTheRows(t *testing.T) {
	view, err := applicationview.BuildBrowse(browseReadWorld(), "order_entry", "order_entry.recent_orders")
	if err != nil {
		t.Fatal(err)
	}
	rows := reportmedia.ReadRows{
		KeyAttributes: []string{"sales.order.order_id"},
		Rows: []reportmedia.ReadRow{{
			Key: "1001",
			Fields: map[string]reportmedia.ReadField{
				"sales.order.status": {State: "present", Value: "confirmed"},
			},
		}},
	}
	document := reportmedia.FromBrowseRead(view, rows)
	var table *reportmedia.Table
	for _, section := range document.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if table == nil || len(table.Rows) != 1 {
		t.Fatalf("the browse document lost the read's row: %+v", table)
	}
	if table.Rows[0][0].Display() != "1001" {
		t.Fatalf("the browse row does not carry the key: %+v", table.Rows[0])
	}
	if !strings.Contains(document.Sections[0].Heading, "List") {
		t.Fatalf("the browse document has no list section: %+v", document.Sections[0])
	}
}

// The workbook and the PDF must carry the read's values, not the placeholders.
func TestReadDocumentReachesBothMediaWithItsValues(t *testing.T) {
	view, err := applicationview.BuildHeaderDetail(headerDetailWorld(), "order_entry", "order_entry.order_lines")
	if err != nil {
		t.Fatal(err)
	}
	document := reportmedia.FromHeaderDetailRead(view, readRowsFixture())
	// Use ASCII-only headings for the PDF; the adapters' headings are already
	// ASCII, and the fixture's labels are ASCII too.
	bytes, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, bytes)
	for _, want := range []string{"1001", "A-100", "2.500", "(null)", "—"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the workbook does not carry %q:\n%s", want, sheet)
		}
	}
	pdf, err := reportmedia.PDF(document)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, pdf)
	for _, want := range []string{"1001", "A-100", "2.500"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PDF does not carry %q:\n%s", want, text)
		}
	}
}

// browseReadWorld is the record fixture with one browse Pattern whose query
// declares one result column, which is what BuildBrowse requires.
func browseReadWorld() ir.World {
	world := recordWorld()
	world.Applications[0].Patterns = []application.Pattern{{
		ID:    "order_entry.recent_orders",
		Kind:  application.PatternBrowse,
		Data:  "sales.order",
		Query: "order_entry.recent_orders",
	}}
	world.Queries = []query.EmbeddedSQL{{
		ID:          "order_entry.recent_orders",
		Application: "order_entry",
		ResultColumns: []query.ResultColumnMapping{
			{Column: "order_id", Attribute: "sales.order.order_id"},
			{Column: "status", Attribute: "sales.order.status"},
		},
	}}
	return world
}
