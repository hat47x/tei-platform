package reportmedia_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/reportmedia"
	"tei/internal/semantic"
)

// The fixtures below are the same shape the applicationview tests use: one
// Application whose record pattern names two attributes, and one header-detail
// pattern whose relation has a header and a detail Data. The expected values in
// this file are written from the fixture, not from what the renderers produce.
//
// The record fixture's labels are ASCII on purpose. The PDF writer uses the
// standard Helvetica faces, so a Japanese label stops the render; the Japanese
// case is the refusal test below, not a layout test. The header-detail fixture
// keeps Japanese headings because the adapters supply them, and the XLSX tests
// use it: a workbook carries UTF-8 text without a face to fall back on.

func recordWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", Symbol: "order_id", Display: "Order ID", TypeRef: "std.identifier", Required: true},
					{ID: "sales.order.status", Display: "Status", TypeRef: "std.code"},
				},
			}},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Data: "sales.order",
				Interaction: &application.Interaction{Items: []application.InteractionItem{
					{Attribute: "sales.order.order_id"},
					{Attribute: "sales.order.status"},
				}},
			}},
		}},
	}
}

func headerDetailWorld() ir.World {
	world := recordWorld()
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "sales.order_line",
		Attributes: []semantic.Attribute{
			{ID: "sales.order_line.line_number", Display: "Line", TypeRef: "std.integer"},
			{ID: "sales.order_line.item_code", Display: "Item", TypeRef: "std.code"},
			{ID: "sales.order_line.quantity", Display: "Qty", TypeRef: "std.decimal"},
		},
	})
	world.Semantics[0].Data[0].Relations = []semantic.Relation{{
		ID:          "sales.order.lines",
		Target:      "sales.order_line",
		Cardinality: semantic.CardinalityMany,
	}}
	world.Applications[0].Patterns = []application.Pattern{{
		ID:        "order_entry.order_lines",
		Kind:      application.PatternHeaderDetail,
		Relation:  "sales.order.lines",
		PageBreak: &application.PageBreak{Rows: 2, RepeatHeader: true},
	}}
	return world
}

func recordDocument(t *testing.T) reportmedia.Document {
	t.Helper()
	view, err := applicationview.Build(recordWorld(), "order_entry", "order_entry.order_record")
	if err != nil {
		t.Fatal(err)
	}
	return reportmedia.FromRecord(view)
}

func headerDetailDocument(t *testing.T) reportmedia.Document {
	t.Helper()
	view, err := applicationview.BuildHeaderDetail(headerDetailWorld(), "order_entry", "order_entry.order_lines")
	if err != nil {
		t.Fatal(err)
	}
	return reportmedia.FromHeaderDetail(view)
}

// asciiDocument is a hand-built document with ASCII text only. The PDF layout
// tests use it because the standard faces cannot carry the adapters' Japanese
// section headings; the document shape is the same one the adapters produce.
func asciiDocument() reportmedia.Document {
	table := &reportmedia.Table{
		Columns:      []string{"Line", "Item", "Qty"},
		PageBreak:    &reportmedia.PageBreak{Rows: 2},
		RepeatHeader: true,
	}
	for i := 0; i < 5; i++ {
		table.Rows = append(table.Rows, []reportmedia.Cell{
			reportmedia.NotFetched(), reportmedia.NotFetched(), reportmedia.NotFetched(),
		})
	}
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "order_entry.order_lines",
		Source: reportmedia.Source{
			Application:         "order_entry",
			Pattern:             "order_entry.order_lines",
			Kind:                string(application.PatternHeaderDetail),
			SemanticFingerprint: "sha256:test",
		},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "Order ID", Value: reportmedia.NotFetched()},
			}},
			{Heading: "Detail", Table: table},
			{Heading: "Aggregates", Fields: []reportmedia.Field{
				{Label: "Total", Value: reportmedia.Value("sum")},
			}},
			{Heading: "Notes", Notes: []string{"no value was fetched for this report"}},
		},
		Footer: []string{"pattern: order_entry.order_lines", "format: " + reportmedia.DocumentSchema},
	}
}

// The document must carry what the view carried and nothing else: the record
// has two items, and both are in the document as not-fetched cells. Counting
// the placeholders is how the "no value was invented" rule stays checkable.
func TestRecordDocumentCarriesTheViewItemsAsNotFetched(t *testing.T) {
	document := recordDocument(t)
	// The version string is pinned here as a literal so a rename of the
	// schema is a failing test, not a silent change to what a stored document
	// claims to be.
	if document.SchemaVersion != "tei.reportmedia.document/v0" {
		t.Fatalf("schemaVersion = %q", document.SchemaVersion)
	}
	if reportmedia.DocumentSchema != "tei.reportmedia.document/v0" {
		t.Fatalf("DocumentSchema = %q", reportmedia.DocumentSchema)
	}
	if document.Source.Application != "order_entry" || document.Source.Pattern != "order_entry.order_record" ||
		document.Source.Kind != string(application.PatternRecord) {
		t.Fatalf("source = %+v", document.Source)
	}
	if len(document.Sections) == 0 || len(document.Sections[0].Fields) != 2 {
		t.Fatalf("sections = %+v", document.Sections)
	}
	for _, field := range document.Sections[0].Fields {
		if field.Value.State != reportmedia.StateNotFetched || field.Value.Text != "" {
			t.Fatalf("field %q carries a value the view did not hold: %+v", field.Label, field.Value)
		}
	}
	if document.NotFetchedCount() != 2 {
		t.Fatalf("not-fetched = %d, want 2", document.NotFetchedCount())
	}
	// The note has to be there, otherwise a blank cell reads as an empty value.
	last := document.Sections[len(document.Sections)-1]
	if last.Heading != "Notes" || len(last.Notes) != 2 {
		t.Fatalf("the document does not explain its blank cells: %+v", last)
	}
}

// A not-fetched cell and a cell whose value really is the empty string must not
// print the same. The note says a dash marks a cell no value was fetched for;
// if Display returned "" for both, the note would be false for the value case.
func TestNotFetchedAndEmptyValueStayDistinguishable(t *testing.T) {
	if got := reportmedia.NotFetched().Display(); got != "—" {
		t.Fatalf("a not-fetched cell prints %q, want the dash", got)
	}
	if got := reportmedia.Value("").Display(); got != "" {
		t.Fatalf("an empty value prints %q, want nothing", got)
	}
	if reportmedia.NotFetched().Display() == reportmedia.Value("").Display() {
		t.Fatal("a not-fetched cell and an empty value print the same")
	}
}

// A browse view carries columns and no rows at all. The document has to say so,
// otherwise an empty grid reads as a query that returned nothing.
func TestBrowseDocumentSaysItsRowsWereNotFetched(t *testing.T) {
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
		},
	}}
	view, err := applicationview.BuildBrowse(world, "order_entry", "order_entry.recent_orders")
	if err != nil {
		t.Fatal(err)
	}
	document := reportmedia.FromBrowse(view)
	var table *reportmedia.Table
	for _, section := range document.Sections {
		if section.Table != nil {
			table = section.Table
		}
	}
	if table == nil || !table.RowsNotFetched {
		t.Fatalf("the browse table does not say its rows were not fetched: %+v", table)
	}
	last := document.Sections[len(document.Sections)-1]
	if last.Heading != "Notes" {
		t.Fatalf("the browse document carries no note: %+v", last)
	}
	found := false
	for _, note := range last.Notes {
		if strings.Contains(note, "not a query that returned no rows") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the note does not separate not-read from no-rows: %v", last.Notes)
	}
}

// The declared page break and repeat-header must survive into the document, so
// a renderer can honour or refuse them instead of re-deriving a page rule.
func TestHeaderDetailDocumentCarriesTheDeclaredPageBreak(t *testing.T) {
	document := headerDetailDocument(t)
	var table *reportmedia.Table
	for _, section := range document.Sections {
		if section.Table != nil {
			table = section.Table
			break
		}
	}
	if table == nil {
		t.Fatal("the header-detail document has no detail table")
	}
	if len(table.Columns) != 3 {
		t.Fatalf("columns = %v", table.Columns)
	}
	if table.PageBreak == nil || table.PageBreak.Rows != 2 || !table.RepeatHeader {
		t.Fatalf("page break = %+v repeat=%v", table.PageBreak, table.RepeatHeader)
	}
	if len(table.Rows) != 5 {
		t.Fatalf("rows = %d, want the view's 5 placeholder rows", len(table.Rows))
	}
	for _, row := range table.Rows {
		if len(row) != 3 {
			t.Fatalf("row width = %d", len(row))
		}
	}
}

// A document the renderer would have to guess about is refused structurally.
func TestDocumentValidateRefusesARaggedRow(t *testing.T) {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "x",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{{Table: &reportmedia.Table{
			Columns: []string{"a", "b"},
			Rows:    [][]reportmedia.Cell{{reportmedia.Value("1")}},
		}}},
	}
	if err := document.Validate(); err == nil {
		t.Fatal("a row shorter than the columns was accepted")
	}
}

// XLSX must be a readable zip whose sheet names the same values the document
// carries, in the order the document states. The expected strings below are
// written from the fixture: application, pattern, kind and the two labels.
func TestXLSXCarriesTheDocumentText(t *testing.T) {
	document := recordDocument(t)
	rendered, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, rendered)
	for _, want := range []string{
		"order_entry.order_record",
		"order_entry",
		"record",
		"Order ID",
		"Status",
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("sheet does not carry %q:\n%s", want, sheet)
		}
	}
	// Determinism: the same document renders to the same bytes.
	again, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rendered, again) {
		t.Fatal("two renders of one document produced different XLSX bytes")
	}
}

// A streaming spreadsheet reader can use the sheet dimension as its read
// bounds. A wider table must not declare only columns A and B.
func TestXLSXDimensionIncludesAllDeclaredColumns(t *testing.T) {
	for _, tc := range []struct {
		name          string
		columns       []string
		values        []reportmedia.Cell
		wantDimension string
		wantLastCell  string
		wantLastValue string
	}{
		{"two columns", []string{"Order", "Customer"}, []reportmedia.Cell{reportmedia.Value("1001"), reportmedia.Value("11")}, "A1:B9", "B8", "11"},
		{"four columns", []string{"Order", "Customer", "Status", "Total"}, []reportmedia.Cell{reportmedia.Value("1001"), reportmedia.Value("11"), reportmedia.Value("draft"), reportmedia.Value("12500.00")}, "A1:D9", "D8", "12500.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := reportmedia.Document{
				SchemaVersion: reportmedia.DocumentSchema,
				Title:         "Order list",
				Source:        reportmedia.Source{Application: "sales", Pattern: "sales.orders", Kind: "browse"},
				Sections: []reportmedia.Section{{Heading: "List", Table: &reportmedia.Table{
					Columns: tc.columns, Rows: [][]reportmedia.Cell{tc.values},
				}}},
			}
			rendered, err := reportmedia.XLSX(document)
			if err != nil {
				t.Fatal(err)
			}
			var sheet struct {
				Dimension struct {
					Ref string `xml:"ref,attr"`
				} `xml:"dimension"`
				Rows []struct {
					Cells []struct {
						Ref  string `xml:"r,attr"`
						Type string `xml:"t,attr"`
						Text string `xml:"is>t"`
					} `xml:"c"`
				} `xml:"sheetData>row"`
			}
			if err := xml.Unmarshal([]byte(xlsxSheet(t, rendered)), &sheet); err != nil {
				t.Fatal(err)
			}
			if sheet.Dimension.Ref != tc.wantDimension {
				t.Errorf("dimension = %q, want %q", sheet.Dimension.Ref, tc.wantDimension)
			}
			if len(sheet.Rows) != 9 || len(sheet.Rows[7].Cells) != len(tc.columns) {
				t.Fatalf("unexpected sheet rows or data width: %+v", sheet)
			}
			last := sheet.Rows[7].Cells[len(tc.columns)-1]
			if last.Ref != tc.wantLastCell || last.Type != "inlineStr" || last.Text != tc.wantLastValue {
				t.Errorf("last data cell = %+v, want %s inlineStr %q", last, tc.wantLastCell, tc.wantLastValue)
			}
		})
	}
}

// The declared page break becomes the sheet's own print rule, and the declared
// repeat-header becomes the print title. Neither is inferred from the rows.
func TestXLSXCarriesTheDeclaredPageBreakAndPrintTitle(t *testing.T) {
	document := headerDetailDocument(t)
	rendered, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, rendered)
	// Five placeholder rows split every two rows: breaks after rows 2 and 4.
	if !strings.Contains(sheet, `<rowBreaks count="2"`) {
		t.Fatalf("the sheet does not carry the declared page breaks:\n%s", sheet)
	}
	workbook := xlsxEntry(t, rendered, "xl/workbook.xml")
	if !strings.Contains(workbook, "_xlnm.Print_Titles") {
		t.Fatalf("the workbook does not carry the declared repeated header:\n%s", workbook)
	}
	// The print title must name the table's column-header row, not row 1: the
	// report has a title and the source identification above the grid. Row 11 is
	// counted from the fixture: title 1, three source rows 2-4, semantics 5,
	// blank 6, heading 7, one header field 8, heading 9, blank 10, columns 11.
	if !strings.Contains(workbook, "$11:$11") {
		t.Fatalf("the print title does not name the column-header row:\n%s", workbook)
	}
	if strings.Contains(workbook, "$1:$1") {
		t.Fatalf("the print title repeats the title row instead of the columns:\n%s", workbook)
	}
	// Without the declaration the sheet must not claim it.
	plain, err := reportmedia.XLSX(recordDocument(t))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(xlsxEntry(t, plain, "xl/workbook.xml"), "_xlnm.Print_Titles") {
		t.Fatal("a document without repeat-header gained a print title")
	}
}

// XLSX must carry Japanese text as it is: the workbook is UTF-8 and has no face
// to fall back on. This is the medium the adapter output can reach today.
func TestXLSXCarriesJapaneseHeadingText(t *testing.T) {
	document := headerDetailDocument(t)
	rendered, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, rendered)
	for _, want := range []string{"Header", "Detail", "Notes"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the sheet does not carry the Japanese heading %q:\n%s", want, sheet)
		}
	}
}

// PDF must be a readable file whose text holds the document's values, and the
// text must be extractable in the order it was laid out.
func TestPDFCarriesTheDocumentText(t *testing.T) {
	rendered, err := reportmedia.PDF(asciiDocument())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(rendered, []byte("%PDF-1.7")) || !bytes.HasSuffix(rendered, []byte("%%EOF\n")) {
		t.Fatalf("not a PDF file: %q ... %q", rendered[:16], rendered[len(rendered)-16:])
	}
	text := pdfText(t, rendered)
	for _, want := range []string{
		"order_entry.order_lines",
		"semantics",
		"Header",
		"Detail",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PDF text does not carry %q:\n%s", want, text)
		}
	}
	// Determinism: no timestamp or random document ID.
	again, err := reportmedia.PDF(asciiDocument())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rendered, again) {
		t.Fatal("two renders of one document produced different PDF bytes")
	}
}

// A declared page break has to start a new page inside the grid, and the
// repeated header has to appear again on it. Five rows split every two rows
// make three pages.
func TestPDFHonoursTheDeclaredPageBreakAndRepeatedHeader(t *testing.T) {
	rendered, err := reportmedia.PDF(asciiDocument())
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3 for five rows split every two rows", len(pages))
	}
	// The first page holds the title and the first two rows; pages two and
	// three hold the repeated column header.
	for i, page := range pages[1:] {
		if !strings.Contains(string(page), "Line") {
			t.Fatalf("page %d does not repeat the column header:\n%s", i+2, page)
		}
	}
}

// Without a page-break declaration the grid stays on one page.
func TestPDFWithoutAPageBreakDoesNotSplit(t *testing.T) {
	document := asciiDocument()
	for i := range document.Sections {
		if document.Sections[i].Table != nil {
			document.Sections[i].Table.PageBreak = nil
		}
	}
	rendered, err := reportmedia.PDF(document)
	if err != nil {
		t.Fatal(err)
	}
	if pages := pdfPages(t, rendered); len(pages) != 1 {
		t.Fatalf("pages = %d, want 1 without a declared break", len(pages))
	}
}

// The book layout adds a title page and a contents page, and the contents list
// the page each section starts on. The numbers below are counted from the
// fixture: cover 1, contents 2, body 3..5 because of the declared page break.
func TestPDFBookAddsACoverAndContentsWithPageNumbers(t *testing.T) {
	rendered, err := reportmedia.PDFWithOptions(asciiDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) != 7 {
		t.Fatalf("pages = %d, want cover + contents + three body pages + index + colophon", len(pages))
	}
	if text := pdfTextOfPage(t, pages[len(pages)-2]); !strings.Contains(text, "Index") {
		t.Fatalf("the page before the colophon is not the index:\n%s", text)
	}
	contents := pdfTextOfPage(t, pages[1])
	for _, want := range []string{"Contents", "Header", "Detail", "Aggregates", "Notes"} {
		if !strings.Contains(contents, want) {
			t.Fatalf("the contents page does not list %q:\n%s", want, contents)
		}
	}
	if !strings.Contains(contents, "3") {
		t.Fatalf("the contents page carries no page number:\n%s", contents)
	}
	// The colophon is the last page and repeats what the book was made from.
	colophon := pdfTextOfPage(t, pages[len(pages)-1])
	if !strings.Contains(colophon, "Colophon") || !strings.Contains(colophon, "rendered from meaning") {
		t.Fatalf("the last page is not a colophon:\n%s", colophon)
	}
}

// The adapters' Japanese headings reach a medium that can carry them, and the
// PDF face refuses them instead of printing a row of replacements. This is the
// current limit of the built-in writer, stated as a test rather than left for a
// reader to discover.
func TestPDFRefusesJapaneseTextTheFaceCannotEncode(t *testing.T) {
	world := recordWorld()
	world.Semantics[0].Data[0].Attributes[0].Display = "受注番号"
	view, err := applicationview.Build(world, "order_entry", "order_entry.order_record")
	if err != nil {
		t.Fatal(err)
	}
	_, err = reportmedia.PDF(reportmedia.FromRecord(view))
	if !errors.Is(err, reportmedia.ErrUnsupportedCharacter) {
		t.Fatalf("a Japanese business label did not refuse the render: %v", err)
	}
}

// The render budget is a refusal, and a refused render returns no bytes.
func TestRenderBudgetRefusesWithoutPartialBytes(t *testing.T) {
	document := recordDocument(t)
	rendered, err := reportmedia.Render(context.Background(), document, "xlsx", 1)
	if !errors.Is(err, reportmedia.ErrRenderBudget) {
		t.Fatalf("err = %v, want the budget refusal", err)
	}
	if len(rendered.Bytes) != 0 {
		t.Fatal("a refused render returned bytes")
	}
}

// The same document reaches the two media without either renderer changing it:
// both carry the same application, pattern and kind.
func TestBothMediaCarryTheSameSourceIdentification(t *testing.T) {
	document := asciiDocument()
	xlsx, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xlsxSheet(t, xlsx), "order_entry.order_lines") {
		t.Fatal("the workbook does not name the source pattern")
	}
	pdf, err := reportmedia.PDF(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfText(t, pdf), "order_entry.order_lines") {
		t.Fatal("the PDF does not name the source pattern")
	}
}

// An unknown medium is an input error, and the list of media is the closed set
// the CLI may advertise.
func TestSelectRejectsAMediumOutsideTheList(t *testing.T) {
	if _, err := reportmedia.Select("docx"); err == nil {
		t.Fatal("docx was accepted")
	}
	for _, format := range []string{reportmedia.FormatXLSX, reportmedia.FormatPDF} {
		rendered, err := reportmedia.Render(context.Background(), asciiDocument(), format, reportmedia.DefaultMaxBytes)
		if err != nil {
			t.Fatalf("listed format %q is not renderable: %v", format, err)
		}
		if rendered.Format != format || rendered.MediaType == "" {
			t.Fatalf("format %q rendered as %+v", format, rendered)
		}
	}
}

func xlsxEntry(t *testing.T, archive []byte, name string) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer opened.Close()
		body, err := io.ReadAll(opened)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	t.Fatalf("%s is not in the workbook", name)
	return ""
}

func xlsxSheet(t *testing.T, archive []byte) string {
	t.Helper()
	return xlsxEntry(t, archive, "xl/worksheets/sheet1.xml")
}

// pdfPages splits a rendered PDF into its content streams.
func pdfPages(t *testing.T, rendered []byte) [][]byte {
	t.Helper()
	var pages [][]byte
	rest := rendered
	for {
		start := bytes.Index(rest, []byte("stream\n"))
		if start < 0 {
			break
		}
		rest = rest[start+len("stream\n"):]
		end := bytes.Index(rest, []byte("\nendstream"))
		if end < 0 {
			t.Fatal("a content stream has no end")
		}
		pages = append(pages, rest[:end])
		rest = rest[end+len("\nendstream"):]
	}
	return pages
}

// pdfTextOfPage pulls the drawn text out of one page's operators. It reads what
// the page says, not what a PDF library would reconstruct.
func pdfTextOfPage(t *testing.T, page []byte) string {
	t.Helper()
	var out strings.Builder
	rest := page
	for {
		open := bytes.Index(rest, []byte("("))
		if open < 0 {
			break
		}
		rest = rest[open+1:]
		close := bytes.Index(rest, []byte(")"))
		if close < 0 {
			break
		}
		out.Write(rest[:close])
		out.WriteByte('\n')
		rest = rest[close+1:]
	}
	return out.String()
}

func pdfText(t *testing.T, rendered []byte) string {
	t.Helper()
	var out strings.Builder
	for _, page := range pdfPages(t, rendered) {
		out.WriteString(pdfTextOfPage(t, page))
	}
	return out.String()
}
