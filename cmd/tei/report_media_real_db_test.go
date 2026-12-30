package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test takes one real PostgreSQL read all the way to the two media.
//
// It is the link the design document named as missing: the read produced rows,
// the document adapters could carry them, and the renderers could print them,
// but nothing joined all four in one run. The expected values are hand-written
// from testdata/destination-order-change/'s seed, not copied from any medium's
// output.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestReadValuesReachTheMediaFromRealPostgres(t *testing.T) {
	// The workflow that runs this file creates one disposable database and
	// names it in TEI_VIEW_PG_CONFIRM_ISOLATED. Both real-database tests in this
	// package read the same one: they reset and seed the same two tables, and
	// the Go test binary runs them one after another, so a second database would
	// only add a second thing to keep in step.
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the report media real PostgreSQL path was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspace := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// The browse test that runs before this one resets and seeds the same two
	// tables. Reset them here too: a test must not depend on another test's
	// leftovers, and the seeded values the expectations below are written from
	// must be the ones this run put there.
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// The browse Pattern reads the three seeded orders through the product CLI
	// and writes a workbook. The values below come from the seed: order 1001 has
	// total 12500.00, 1002 has 8300.00 and 1003 has 6200.00.
	workbook := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "xlsx",
	)
	if workbook.code != 0 {
		t.Fatalf("the workbook render failed: code=%d stderr=%s", workbook.code, workbook.stderr)
	}
	if strings.Contains(workbook.stdout, dsn) {
		t.Fatal("the database connection string appeared in the workbook")
	}
	pdf := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "pdf",
	)
	if pdf.code != 0 {
		t.Fatalf("the PDF render failed: code=%d stderr=%s", pdf.code, pdf.stderr)
	}

	sheet := workbookSheetText(t, []byte(workbook.stdout))
	// The declarations prepend the row key to the five Query columns.
	// The seed and ORDER BY fix the three data rows in descending date order.
	// Inspect the actual worksheet structure, not just substrings: the
	// declared read bounds must include the amount, and each amount must
	// belong to its own order (as text with both decimal digits).
	var parsed struct {
		Dimension struct {
			Ref string `xml:"ref,attr"`
		} `xml:"dimension"`
		Rows []struct {
			Number int `xml:"r,attr"`
			Cells  []struct {
				Ref  string `xml:"r,attr"`
				Type string `xml:"t,attr"`
				Text string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(sheet), &parsed); err != nil {
		t.Fatal(err)
	}
	if want := "A1:F" + strconv.Itoa(len(parsed.Rows)); parsed.Dimension.Ref != want {
		t.Fatalf("worksheet dimension = %q, want %q", parsed.Dimension.Ref, want)
	}
	wantRows := [][4]string{
		{"1001", "11", "draft", "12500.00"},
		{"1002", "12", "draft", "8300.00"},
		{"1003", "13", "draft", "6200.00"},
	}
	matched := 0
	for _, row := range parsed.Rows {
		cells := row.Cells
		if len(cells) == 0 || (cells[0].Text != "1001" && cells[0].Text != "1002" && cells[0].Text != "1003") {
			continue
		}
		if matched >= len(wantRows) || len(cells) != 6 {
			t.Fatalf("unexpected data row: %+v", cells)
		}
		for i, cell := range cells {
			if want := string(rune('A'+i)) + strconv.Itoa(row.Number); cell.Ref != want {
				t.Fatalf("cell reference = %q, want %q", cell.Ref, want)
			}
		}
		want := wantRows[matched]
		if cells[0].Text != want[0] || cells[1].Text != want[0] ||
			cells[2].Text != want[1] || cells[4].Text != want[2] ||
			cells[5].Text != want[3] || cells[5].Type != "inlineStr" {
			t.Fatalf("data row %d = %+v, want order/customer/status/amount %v", matched, cells, want)
		}
		matched++
	}
	if matched != len(wantRows) {
		t.Fatalf("matched %d seeded rows, want %d", matched, len(wantRows))
	}
	page := pdfPageText(t, []byte(pdf.stdout))
	for _, want := range []string{"1001", "12500.00"} {
		if !strings.Contains(page, want) {
			t.Fatalf("the PDF does not carry the seeded value %q:\n%s", want, page)
		}
	}
}

// realRowsFillSheet is the fixture asset's form for the real read: the table's
// header row names the columns the browse read document carries, in its order —
// the read's key column (order_no, displayed as 受注番号) is prepended to the
// columns the Query declares, so the header row carries it twice, exactly as
// the read document does. The fixed area keeps the record's field labels.
const realRowsFillSheet = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
	`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>` +
	`<row r="2"><c r="B2" t="inlineStr"><is><t>受注番号</t></is></c></row>` +
	`<row r="3"><c r="B3" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>受注番号</t></is></c><c r="B4" t="inlineStr"><is><t>受注番号</t></is></c><c r="C4" t="inlineStr"><is><t>item</t></is></c><c r="D4" t="inlineStr"><is><t>quantity</t></is></c></row>` +
	`</sheetData></worksheet>`

// TestTheDeclaredTemplateReceivesTheRealRows joins the two merged contracts in
// one run: one real PostgreSQL read fills the Pattern's declared template asset
// with the real rows. The browse Pattern order_entry.lines declares
// `print-template order-lines`, and the fixture's development environment binds
// its datasource to a PostgreSQL instance, so the issued workbook must keep the
// asset's own form and carry the seeded values in the rows appended under the
// asset's header.
//
// Like its sibling, it is DSN-gated: a missing DSN skips the test, and a skip
// is not a pass.
func TestTheDeclaredTemplateReceivesTheRealRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the declared template real PostgreSQL fill was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	// The Pattern's declared asset is committed in the fixture with exactly
	// the shape the real read produces (the row key's display name doubled,
	// then the mapped columns). The fill runs against a temporary copy of the
	// fixture workspace, not the tracked one: the fill's bytes are not
	// byte-identical to the committed ones, and writing them in place left the
	// checkout dirty, which tripped the CI step that refuses a verification
	// that changed the tree (every PR lane hit that exit 1).
	workspace := fillWorkspaceWithTemplate(t, realRowsFillSheet)

	// This read seeds its own table, which the sibling tests never touch. The
	// table is new, so dropping it in the cleanup restores the siblings' world.
	// order_no is the row key the persistence mapping declares.
	if _, err := db.Exec("create table if not exists orders (order_no text, item text, quantity numeric)"); err != nil {
		t.Fatalf("cannot create the orders table: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.orders"); err != nil {
			t.Errorf("cannot clean up the orders table: %v", err)
		}
	})
	for _, seed := range []struct{ orderNo, item, quantity string }{
		{orderNo: "ORD-1", item: "bolt", quantity: "3.5"},
		{orderNo: "ORD-2", item: "nut", quantity: "12"},
	} {
		if _, err := db.Exec("insert into orders (order_no, item, quantity) values ($1, $2, $3)", seed.orderNo, seed.item, seed.quantity); err != nil {
			t.Fatalf("cannot seed the orders table: %v", err)
		}
	}

	binary := buildCLIForLifecycle(t)
	workbook := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.lines",
		"-environment", "development",
		"-format", "xlsx",
		"-report-issued-at", "2026-12-09T00:00:00Z",
	)
	// The failure envelope travels on standard output, so it is kept in the
	// message: a refusal of the workspace must be readable from the log.
	if workbook.code != 0 {
		t.Fatalf("the declared template fill failed: code=%d stdout=%s stderr=%s", workbook.code, workbook.stdout, workbook.stderr)
	}
	if strings.Contains(workbook.stdout, dsn) {
		t.Fatal("the database connection string appeared in the workbook")
	}

	// The issued bytes carry the issuance envelope first: it names the report
	// and the media, and the workbook follows as the bytes a reader opens.
	parts := bytes.SplitN([]byte(workbook.stdout), []byte("%\n"), 2)
	if len(parts) != 2 || !bytes.HasPrefix(parts[0], []byte("%TEI-REPORT-ISSUANCE/1\n")) || !bytes.HasPrefix(parts[1], []byte("PK")) {
		t.Fatalf("invalid issuance envelope: %q", workbook.stdout[:minIntForMedia(len(workbook.stdout), 300)])
	}
	envelope := string(parts[0])
	for _, want := range []string{"report=order_entry.lines", "media=xlsx"} {
		if !strings.Contains(envelope, want) {
			t.Fatalf("the issuance envelope does not name %q: %q", want, envelope)
		}
	}

	// The workbook keeps the asset's own title and header rows, and the rows
	// appended under the header carry the values this test seeded, not
	// placeholders: the read's rows are the only source of ORD-1 bolt 3.5 and
	// ORD-2 nut 12. The key column stands first, as the read document orders
	// its columns.
	sheet := workbookSheetText(t, parts[1])
	for _, want := range []string{
		`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>`,
		`<c r="A4" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="B4" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="C4" t="inlineStr"><is><t>item</t></is></c>`,
		`<c r="D4" t="inlineStr"><is><t>quantity</t></is></c>`,
		`<row r="5"><c r="A5" t="inlineStr"><is><t xml:space="preserve">ORD-1</t></is></c><c r="B5" t="inlineStr"><is><t xml:space="preserve">ORD-1</t></is></c><c r="C5" t="inlineStr"><is><t xml:space="preserve">bolt</t></is></c><c r="D5" t="inlineStr"><is><t xml:space="preserve">3.5</t></is></c></row>`,
		`<row r="6"><c r="A6" t="inlineStr"><is><t xml:space="preserve">ORD-2</t></is></c><c r="B6" t="inlineStr"><is><t xml:space="preserve">ORD-2</t></is></c><c r="C6" t="inlineStr"><is><t xml:space="preserve">nut</t></is></c><c r="D6" t="inlineStr"><is><t xml:space="preserve">12</t></is></c></row>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the issued workbook does not carry %q:\n%s", want, sheet)
		}
	}
	// A real read carries rows, so the not-fetched note the projection adds
	// must be absent.
	if strings.Contains(sheet, "The row set of this table was not fetched") {
		t.Fatalf("the workbook carries a not-fetched note although the read returned rows:\n%s", sheet)
	}
}

// TestTheRealRowsReachTheFontSuppliedBook completes the acceptance the
// declared-template fill left open: the same real PostgreSQL read reaches the
// font-supplied book, not only the declared template's workbook. One
// continuous scenario issues both media from one seeded table, and every
// assertion reads the produced bytes at the CLI boundary: the two issuance
// envelopes, the sheet the rows were appended to, and the book's page count.
//
// The layout options the caller names flow into the real-read medium, so the
// book carries the supplied face in its envelope and the page count the book
// form reserves, exactly as the synthetic walkthrough's font-supplied book
// does on its not-fetched document.
//
// Like its sibling, it is DSN-gated: a missing DSN skips the test, and a skip
// is not a pass.
func TestTheRealRowsReachTheFontSuppliedBook(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the real rows' font-supplied book was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	// Like the sibling test, use a temporary copy of the declared asset.
	workspace := fillWorkspaceWithTemplate(t, realRowsFillSheet)

	// This read seeds its own rows, different from the sibling's, so the two
	// tests cannot pass on each other's values. The table is the sibling's
	// too: the drop in the cleanup restores the world the sibling seeds its
	// own rows into, whether it runs before or after this test.
	if _, err := db.Exec("create table if not exists orders (order_no text, item text, quantity numeric)"); err != nil {
		t.Fatalf("cannot create the orders table: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.orders"); err != nil {
			t.Errorf("cannot clean up the orders table: %v", err)
		}
	})
	for _, seed := range []struct{ orderNo, item, quantity string }{
		{orderNo: "ORD-5", item: "gear", quantity: "9.25"},
		{orderNo: "ORD-6", item: "bolt", quantity: "2"},
	} {
		if _, err := db.Exec("insert into orders (order_no, item, quantity) values ($1, $2, $3)", seed.orderNo, seed.item, seed.quantity); err != nil {
			t.Fatalf("cannot seed the orders table: %v", err)
		}
	}

	binary := buildCLIForLifecycle(t)
	workbook := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.lines",
		"-environment", "development",
		"-format", "xlsx",
		"-report-issued-at", "2026-12-11T00:00:00Z",
	)
	if workbook.code != 0 {
		t.Fatalf("the workbook render failed: code=%d stdout=%s stderr=%s", workbook.code, workbook.stdout, workbook.stderr)
	}

	// The workbook's envelope names the report, the medium and the moment of
	// issue, and no face: the template fill renders the workbook without
	// passing through the renderer that names one.
	workEnvelope := walkthroughEnvelope(t, []byte(workbook.stdout))
	if workEnvelope["report"] != "order_entry.lines" || workEnvelope["media"] != "xlsx" || workEnvelope["issuedAt"] != "2026-12-11T00:00:00Z" {
		t.Fatalf("the workbook envelope is not the issuance identity: %v", workEnvelope)
	}
	if _, hasFace := workEnvelope["face"]; hasFace {
		t.Fatalf("the fill envelope names a face the fill never carried: %v", workEnvelope)
	}

	// The rows appended under the asset's header carry the values this read
	// seeded: ORD-5 gear 9.25, then ORD-6 bolt 2. The key column stands
	// first, as the read document orders its columns.
	_, workbookBytes, _ := bytes.Cut([]byte(workbook.stdout), []byte("\n%\n"))
	sheet := workbookSheetText(t, workbookBytes)
	for _, want := range []string{
		`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>`,
		`<c r="A4" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="B4" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="C4" t="inlineStr"><is><t>item</t></is></c>`,
		`<c r="D4" t="inlineStr"><is><t>quantity</t></is></c>`,
		`<row r="5"><c r="A5" t="inlineStr"><is><t xml:space="preserve">ORD-5</t></is></c><c r="B5" t="inlineStr"><is><t xml:space="preserve">ORD-5</t></is></c><c r="C5" t="inlineStr"><is><t xml:space="preserve">gear</t></is></c><c r="D5" t="inlineStr"><is><t xml:space="preserve">9.25</t></is></c></row>`,
		`<row r="6"><c r="A6" t="inlineStr"><is><t xml:space="preserve">ORD-6</t></is></c><c r="B6" t="inlineStr"><is><t xml:space="preserve">ORD-6</t></is></c><c r="C6" t="inlineStr"><is><t xml:space="preserve">bolt</t></is></c><c r="D6" t="inlineStr"><is><t xml:space="preserve">2</t></is></c></row>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the issued workbook does not carry %q:\n%s", want, sheet)
		}
	}

	// The book form, with the face the caller supplies, issued through the
	// real-read path: the rows the database returned reach the book the way
	// the walkthrough's not-fetched document reaches its own. A machine
	// without the face skips: the book's steps run where the face the caller
	// chose exists.
	font := os.Getenv("TEI_VIEW_TEST_FONT")
	if font == "" {
		font = filepath.Join("C:\\Windows\\Fonts", "yumin.ttf")
		if _, err := os.Stat(font); err != nil {
			t.Skip("no supplied Japanese TrueType font; set TEI_VIEW_TEST_FONT")
		}
	}
	fontBytes, err := os.ReadFile(font)
	if err != nil || len(fontBytes) == 0 {
		t.Fatalf("cannot read the supplied test font: %v", err)
	}
	book := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.lines",
		"-environment", "development",
		"-format", "pdf",
		"-report-book",
		"-report-font", font,
		"-report-issued-at", "2026-12-11T12:00:00Z",
	)
	if book.code != 0 {
		t.Fatalf("the font-supplied book render failed: code=%d stdout=%s stderr=%s", book.code, book.stdout, book.stderr)
	}
	bookEnvelope := walkthroughEnvelope(t, []byte(book.stdout))
	if bookEnvelope["report"] != "order_entry.lines" || bookEnvelope["media"] != "pdf" {
		t.Fatalf("the book envelope does not name the report and its medium: %v", bookEnvelope)
	}
	if bookEnvelope["face"] == "" || bookEnvelope["face"] == "Helvetica" || bookEnvelope["issuedAt"] != "2026-12-11T12:00:00Z" {
		t.Fatalf("the book envelope does not carry the supplied face and the later issuedAt: %v", bookEnvelope)
	}
	// The font-supplied book's drawn text is Identity-H hex, so the page
	// count is what this run pins for the real read: cover + contents + body
	// + index + colophon, five pages for the small document (two rows, four
	// columns). A different count is a finding to stop for review on, not an
	// expectation to adjust silently.
	_, pdfBytes, found := bytes.Cut([]byte(book.stdout), []byte("\n%\n"))
	if !found || !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.7")) {
		t.Fatal("the book does not carry a PDF")
	}
	if !bytes.Contains(pdfBytes, fontBytes) {
		t.Fatal("the book does not embed the caller's font bytes")
	}
	// The font stream is not a page. Check the page tree and the font object
	// references independently of the count of content streams.
	for _, want := range []string{
		"/Type /Pages /Count 5 /Kids [",
		"/FontFile2 6 0 R",
		"/FontDescriptor 7 0 R",
		"/DescendantFonts [8 0 R]",
		"/F4 9 0 R",
		"/BaseFont /" + bookEnvelope["face"],
	} {
		if !bytes.Contains(pdfBytes, []byte(want)) {
			t.Errorf("the supplied-font book does not contain %q", want)
		}
	}

	// The cross-media facts: both envelopes name the same report, each
	// carries its own content digest because the two media are two byte
	// sequences, and the same workbook run again is byte-identical, the fill
	// being deterministic.
	if bookEnvelope["report"] != workEnvelope["report"] {
		t.Fatalf("the two media name different reports: %q vs %q", workEnvelope["report"], bookEnvelope["report"])
	}
	if workEnvelope["contentDigest"] == "" || bookEnvelope["contentDigest"] == "" {
		t.Fatalf("one of the two media carries no content digest: workbook=%q book=%q", workEnvelope["contentDigest"], bookEnvelope["contentDigest"])
	}
	if bookEnvelope["contentDigest"] == workEnvelope["contentDigest"] {
		t.Fatal("the two media carry one content digest although their bytes differ")
	}
	rerun := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.lines",
		"-environment", "development",
		"-format", "xlsx",
		"-report-issued-at", "2026-12-11T00:00:00Z",
	)
	if rerun.code != 0 {
		t.Fatalf("the workbook rerun failed: code=%d stdout=%s stderr=%s", rerun.code, rerun.stdout, rerun.stderr)
	}
	if rerun.stdout != workbook.stdout {
		t.Fatal("the same fill issued twice produced different bytes; the fill is not deterministic")
	}
}

// workbookSheetText reads the sheet part out of a workbook the CLI wrote to
// stdout. It reads the produced bytes, not the renderer's internals.
func workbookSheetText(t *testing.T, archive []byte) string {
	t.Helper()
	if len(archive) == 0 {
		t.Fatal("the workbook is empty")
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("stdout is not a workbook: %v", err)
	}
	for _, file := range reader.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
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
	t.Fatal("the workbook has no sheet part")
	return ""
}

// pdfPageText pulls the drawn text out of a PDF the CLI wrote to stdout.
func pdfPageText(t *testing.T, rendered []byte) string {
	t.Helper()
	if !bytes.HasPrefix(rendered, []byte("%PDF-")) {
		t.Fatalf("stdout is not a PDF: %q", string(rendered[:minIntForMedia(len(rendered), 40)]))
	}
	var out strings.Builder
	rest := rendered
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

func minIntForMedia(a, b int) int {
	if a < b {
		return a
	}
	return b
}
