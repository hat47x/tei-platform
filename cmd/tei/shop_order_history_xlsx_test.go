package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A customer keeps their order history as a workbook: the receipt totals the
// history page shows, in a spreadsheet program. The workbook is written to
// stdout as its own bytes, with no envelope and no log line beside it.
//
// The expected rows are hand-written from the Seed in testdata/shop-catalog/:
// three orders on 2026-12-01 (501 at 09:30, 502 at 10:15, 503 at 11:00) with
// totals 2550, 2400 and 0. The workbook's sheet carries one row per order in
// the order the Query declared (newest first).
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopOrderHistoryWorkbookCarriesTheReceiptFromRealPostgres(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order history workbook was not read from real PostgreSQL")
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

	workspace := filepath.Join("..", "..", "examples", "shop-catalog")
	fixtures := filepath.Join("..", "..", "testdata", "shop-catalog")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "shop_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.order_lines", "public.orders", "public.products"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.order_lines", "public.orders", "public.products"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	for _, statement := range splitSQLStatements(t, ddl.stdout) {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("a printed statement did not apply: %v\nstatement:\n%s", err, statement)
		}
	}
	for _, seed := range []string{"seed.sql", "seed-orders.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot apply %s: %v", seed, err)
		}
	}

	// The workbook itself: raw bytes on stdout, nothing beside them.
	command := exec.Command(binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.order_history",
		"-environment", "development",
		"-format", "xlsx")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("the workbook command did not run: %v", err)
		}
		t.Fatalf("the workbook command failed: exit=%d stderr=%q", exit.ExitCode(), stderr.String())
	}
	workbook := stdout.Bytes()
	if len(workbook) == 0 {
		t.Fatal("the workbook is empty")
	}
	// A workbook is a zip; a JSON envelope on stdout would not be.
	if _, err := zip.NewReader(bytes.NewReader(workbook), int64(len(workbook))); err != nil {
		t.Fatalf("the stdout bytes are not a workbook: %v (first bytes %q)",
			err, string(workbook[:minInt(len(workbook), 60)]))
	}
	if stderr.Len() != 0 {
		t.Fatalf("the workbook command wrote to stderr: %q", stderr.String())
	}

	sheet := xlsxSheetOf(t, workbook)
	for _, want := range []string{"2550", "2400"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the workbook sheet does not carry the total %q", want)
		}
	}
	// The order keys the history shows, newest first: 503, 502, 501.
	first := strings.Index(sheet, "503")
	second := strings.Index(sheet, "502")
	third := strings.Index(sheet, "501")
	if first < 0 || second < 0 || third < 0 {
		t.Fatalf("the workbook sheet does not carry every order key: 503=%d 502=%d 501=%d",
			first, second, third)
	}
	if !(first < second && second < third) {
		t.Fatalf("the workbook sheet is not newest first: 503@%d 502@%d 501@%d", first, second, third)
	}
}
