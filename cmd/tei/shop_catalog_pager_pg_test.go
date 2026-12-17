package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A visitor pages through the catalog: the first page shows the first products
// in code order, and "continue after P-10x" shows the products after it. The
// page size the caller asks for is the number of rows a page holds; leaving it
// out shows every remaining product, as before.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// the listed products in code order are P-101, P-102, P-103, P-105, P-106
// (P-104 is not listed). A page of 2 starting fresh shows P-101 and P-102;
// continuing after P-102 shows P-103, P-105, P-106 (no page size, so every
// remaining row).
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogPagesThroughTheListedProducts(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the catalog paging real PostgreSQL read was not run")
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

	read := func(t *testing.T, inputs ...string) []string {
		t.Helper()
		args := []string{
			"-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.catalog",
			"-environment", "development",
		}
		for _, input := range inputs {
			args = append(args, "-input", input)
		}
		args = append(args, "-format", "json")
		got := runCLIProcessWithStreams(t, binary, append([]string{"view"}, args...)...)
		if got.code != 0 {
			t.Fatalf("catalog read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		if strings.Contains(got.stdout, dsn) {
			t.Fatal("the database connection string appeared in the JSON output")
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Rows []struct {
					Key    string `json:"key"`
					Fields map[string]struct {
						State string `json:"state"`
						Value any    `json:"value"`
					} `json:"fields"`
				} `json:"rows"`
				RowsRead    int `json:"rowsRead"`
				RowsPrinted int `json:"rowsPrinted"`
				RowsOmitted int `json:"rowsOmitted"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		if !report.OK {
			t.Fatalf("the catalog read did not succeed: %s", got.stdout)
		}
		if report.Result.RowsRead != len(report.Result.Rows) || report.Result.RowsOmitted != 0 {
			t.Fatalf("the row counts disagree with the rows: %+v", report.Result)
		}
		codes := make([]string, 0, len(report.Result.Rows))
		for _, row := range report.Result.Rows {
			codes = append(codes, catalogText(t, row.Fields["shop.product.code"].Value))
		}
		return codes
	}

	t.Run("a page of two shows the first two products", func(t *testing.T) {
		codes := read(t, "page_size=2")
		// The Seed fixes the listed products in code order: P-101, P-102, ...
		if len(codes) != 2 || codes[0] != "P-101" || codes[1] != "P-102" {
			t.Fatalf("a page of two is %v, expected independently [P-101 P-102] (code order)", codes)
		}
	})

	t.Run("continuing after the last shown code reads the next page", func(t *testing.T) {
		codes := read(t, "after=P-102")
		// Continuing after P-102 shows the rest, with no page size: every
		// remaining row.
		want := []string{"P-103", "P-105", "P-106"}
		if len(codes) != len(want) {
			t.Fatalf("the next page is %v, expected independently %v", codes, want)
		}
		for index, wantCode := range want {
			if codes[index] != wantCode {
				t.Fatalf("row %d is %q, expected independently %q", index, codes[index], wantCode)
			}
		}
	})

	t.Run("a page of two continued to the end lists every product once", func(t *testing.T) {
		first := read(t, "page_size=2")
		second := read(t, "after=P-102", "page_size=2")
		third := read(t, "after=P-105", "page_size=2")
		// The Seed fixes 5 listed products: two pages of two, then one.
		if len(first)+len(second)+len(third) != 5 {
			t.Fatalf("the pages hold %d rows, the Seed lists 5 products", len(first)+len(second)+len(third))
		}
		seen := map[string]bool{}
		for _, code := range append(append(append([]string{}, first...), second...), third...) {
			if seen[code] {
				t.Fatalf("the code %q appears on two pages", code)
			}
			seen[code] = true
		}
	})

	t.Run("no inputs shows every listed product", func(t *testing.T) {
		codes := read(t)
		if len(codes) != 5 {
			t.Fatalf("the unfiltered catalog lists %d products, the Seed has 5 listed", len(codes))
		}
	})
	t.Run("a page resumes after a code written with a leading zero", func(t *testing.T) {
		if _, err := db.Exec("INSERT INTO public.products (product_id, code, name, price, stock, category, listed) VALUES (107, '0012345', 'A', 10, 1, 'DRINK', true), (108, '12345', 'B', 10, 1, 'DRINK', true)"); err != nil {
			t.Fatal(err)
		}
		first := read(t, "page_size=1")
		second := read(t, "after=0012345", "page_size=1")
		if len(first) != 1 || first[0] != "0012345" || len(second) != 1 || second[0] != "12345" {
			t.Fatalf("first=%v, second=%v; want [0012345] then [12345] in code order", first, second)
		}
	})
}
