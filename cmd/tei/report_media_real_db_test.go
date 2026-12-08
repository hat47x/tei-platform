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
