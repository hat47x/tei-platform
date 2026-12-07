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

// A customer who placed an order can look at it: one order with its lines, read
// from a real, disposable PostgreSQL database through the product CLI.
//
// The expected lines come from the Seed in testdata/shop-catalog/. They are not
// copied from the CLI output: the Query's SQL orders the lines by line id, and
// the Seed fixes their quantities and prices.
//
// A missing DSN skips the test; a skip is not a pass. The disposable-database
// name is confirmed before any DDL runs.
func TestShopOrderRecordReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order record real PostgreSQL read was not run")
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

	// The tables come from the same declarations the read uses.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "shop_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	if !strings.Contains(ddl.stdout, `"order_lines"`) {
		t.Fatalf("the generated DDL does not create order_lines: %s", ddl.stdout)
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

	// The Seed fixes order 501 with two lines: 9001 (P-101, quantity 2, price
	// 1200) and 9002 (P-103, quantity 1, price 150), in line-id order.
	wantLines := []struct{ lineID, productCode, quantity, unitPrice string }{
		{"9001", "P-101", "2", "1200"},
		{"9002", "P-103", "1", "150"},
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.order_record",
		"-environment", "development",
		"-input", "order_id=501",
		"-format", "json")
	if got.code != 0 {
		t.Fatalf("order record read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Application string `json:"application"`
			Pattern     string `json:"pattern"`
			Relation    string `json:"relation"`
			Coverage    string `json:"coverage"`
			Rows        []struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			} `json:"rows"`
			PerRow map[string]map[string]string `json:"perRow"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the order record read did not succeed: %s", got.stdout)
	}
	if report.Result.Relation != "shop.order.lines" {
		t.Fatalf("relation=%q, want shop.order.lines", report.Result.Relation)
	}
	if len(report.Result.Rows) != len(wantLines) {
		t.Fatalf("the record shows %d lines, the Seed has %d", len(report.Result.Rows), len(wantLines))
	}
	for index, want := range wantLines {
		row := report.Result.Rows[index]
		lineID := catalogText(t, row.Fields["shop.order_line.order_line_id"].Value)
		if lineID != want.lineID {
			t.Fatalf("line %d is %q, expected independently %q (ORDER BY order_line_id)",
				index, lineID, want.lineID)
		}
		if code := catalogText(t, row.Fields["shop.order_line.product_code"].Value); code != want.productCode {
			t.Fatalf("line %s product=%q, expected independently %q", lineID, code, want.productCode)
		}
		if quantity := catalogText(t, row.Fields["shop.order_line.quantity"].Value); quantity != want.quantity {
			t.Fatalf("line %s quantity=%q, expected independently %q", lineID, quantity, want.quantity)
		}
		if price := catalogText(t, row.Fields["shop.order_line.unit_price"].Value); price != want.unitPrice {
			t.Fatalf("line %s unit_price=%q, expected independently %q", lineID, price, want.unitPrice)
		}
		// The quantity rule is answered for every line of the order.
		if answer := report.Result.PerRow[row.Key]["shop.order_line.quantity_positive"]; answer != "satisfied" {
			t.Fatalf("line %s quantity_positive=%q, want satisfied", lineID, answer)
		}
	}

	// Order 503 holds no line: an empty result is reported as such, not as a
	// failure and not as a satisfied rule.
	empty := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.order_record",
		"-environment", "development",
		"-input", "order_id=503",
		"-format", "json")
	if empty.code != 0 {
		t.Fatalf("the empty order read failed: code=%d stdout=%s stderr=%s", empty.code, empty.stdout, empty.stderr)
	}
	var emptyReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Rows []json.RawMessage `json:"rows"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(empty.stdout), &emptyReport); err != nil {
		t.Fatalf("invalid empty read JSON: %v (%s)", err, empty.stdout)
	}
	if !emptyReport.OK || len(emptyReport.Result.Rows) != 0 {
		t.Fatalf("order 503 has no line; the read returned %s", empty.stdout)
	}

	// The page carries the line values, in a form a customer can read.
	page := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.order_record",
		"-environment", "development",
		"-input", "order_id=501",
		"-format", "html")
	if page.code != 0 {
		t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
	}
	for _, want := range []string{
		"shop_catalog.order_record",
		"shop.order_line.product_code",
		"P-101",
		"P-103",
	} {
		if !strings.Contains(page.stdout, want) {
			t.Fatalf("the page does not contain %q", want)
		}
	}
}
