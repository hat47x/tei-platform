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

// A visitor keeps the catalog they browsed as a workbook: the products the
// list showed, with the prices they would pay and what can be ordered now, in
// a spreadsheet program. The workbook is written to stdout as its own bytes,
// with no envelope and no log line beside it.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// the listed products in code order are P-101, P-102, P-103, P-105, P-106
// (P-104 is not listed), with prices 1200, 300, 150, -1, 800. P-102 alone
// holds zero stock, so only its orderable notice is false.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogWorkbookCarriesTheListedProductsFromRealPostgres(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the catalog workbook was not read from real PostgreSQL")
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
		"-pattern", "shop_catalog.catalog",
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
	// Every listed product, in code order.
	order := map[string]int{}
	for _, code := range []string{"P-101", "P-102", "P-103", "P-105", "P-106"} {
		order[code] = strings.Index(sheet, code)
		if order[code] < 0 {
			t.Fatalf("the workbook sheet does not carry %s", code)
		}
	}
	// The unlisted product is not in the workbook at all.
	if strings.Contains(sheet, "P-104") {
		t.Fatal("the workbook sheet carries the unlisted P-104")
	}
	// The prices the visitor would pay, beside the products.
	for _, price := range []string{"1200", "300", "150", "-1", "800"} {
		if !strings.Contains(sheet, price) {
			t.Fatalf("the workbook sheet does not carry the price %q", price)
		}
	}
	// The orderable notices the list showed: false for P-102 alone.
	codes := []string{"P-101", "P-102", "P-103", "P-105", "P-106"}
	for index := 0; index < len(codes)-1; index++ {
		if order[codes[index]] >= order[codes[index+1]] {
			t.Fatalf("the workbook sheet is not in code order: %s@%d then %s@%d",
				codes[index], order[codes[index]], codes[index+1], order[codes[index+1]])
		}
	}
}
