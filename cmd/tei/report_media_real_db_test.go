package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"io"
	"os"
	"path/filepath"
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
	for _, want := range []string{"1001", "1002", "1003", "12500.00", "8300.00", "6200.00"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the workbook does not carry the seeded value %q:\n%s", want, sheet)
		}
	}
	// The decimal keeps the text the database returned: 12500.00 must not
	// become 12500 or 12500.0.
	if strings.Contains(sheet, "12500.0<") && !strings.Contains(sheet, "12500.00") {
		t.Fatalf("a decimal was reformatted in the workbook:\n%s", sheet)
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

	// The CLI must read the declared asset from a workspace this test may
	// write. Copying the committed fixture keeps the repository's working tree
	// unchanged: writing into testdata/ instead made the CI cleanup check count
	// the test's own output as a modification (measured 2026-12-09: every PR's
	// browse-read job failed at 検証後の変更を検出).
	fixtureRoot := filepath.Join("..", "..", "testdata", "template-fill")
	workspaceRoot := filepath.Join(t.TempDir(), "template-fill")
	copyTreeForDestination(t, fixtureRoot, workspaceRoot)
	asset := filepath.Join(workspaceRoot, "templates", "order-lines.xlsx")
	if err := os.WriteFile(asset, fillTemplate(t, realRowsFillSheet), 0644); err != nil {
		t.Fatal(err)
	}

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
		"view", "-workspace", workspaceRoot,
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
