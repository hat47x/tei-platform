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

// A customer who placed an order can read what their receipt shows: the order,
// how many lines it holds, and the total. The aggregates are evaluated on the
// SQL side, in the one statement the Query declares — the adopted policy for
// derived values (#1640). The Query's SQL names only the lines table and the
// orders table, and no join that could duplicate a line, so the row set it
// reads is exact.
//
// The expected totals are hand-written from the Seed in
// testdata/shop-catalog/. They are not copied from the CLI output: order 501
// has two lines (2 × 1200 = 2400, and 1 × 150 = 150, total 2550), and order
// 503 has no line (total 0, which the Query's COALESCE decides).
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopOrderViewShowsTheReceiptTotalsFromRealPostgres(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order view real PostgreSQL read was not run")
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

	read := func(t *testing.T, orderID string) map[string]string {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.order_view",
			"-environment", "development",
			"-input", "order_id="+orderID,
			"-format", "json")
		if got.code != 0 {
			t.Fatalf("order view read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		if strings.Contains(got.stdout, dsn) {
			t.Fatal("the database connection string appeared in the JSON output")
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Rows []struct {
					Fields map[string]struct {
						State string `json:"state"`
						Value any    `json:"value"`
					} `json:"fields"`
				} `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		if !report.OK {
			t.Fatalf("the order view did not succeed: %s", got.stdout)
		}
		if len(report.Result.Rows) != 1 {
			t.Fatalf("an order view returns one row, got %d", len(report.Result.Rows))
		}
		fields := map[string]string{}
		for name, field := range report.Result.Rows[0].Fields {
			fields[name] = catalogText(t, field.Value)
		}
		return fields
	}

	t.Run("order 501 totals two lines", func(t *testing.T) {
		fields := read(t, "501")
		// The Seed fixes the two lines: 2 × 1200 = 2400 and 1 × 150 = 150.
		if fields["shop.order.line_count"] != "2" {
			t.Fatalf("line_count=%q, the Seed gives order 501 two lines", fields["shop.order.line_count"])
		}
		if fields["shop.order.order_total"] != "2550" {
			t.Fatalf("order_total=%q, 2400 + 150 is 2550", fields["shop.order.order_total"])
		}
	})

	t.Run("order 503 with no line totals zero", func(t *testing.T) {
		fields := read(t, "503")
		if fields["shop.order.line_count"] != "0" {
			t.Fatalf("line_count=%q, order 503 holds no line", fields["shop.order.line_count"])
		}
		if fields["shop.order.order_total"] != "0" {
			t.Fatalf("order_total=%q, an order with no line totals zero", fields["shop.order.order_total"])
		}
	})

	// The same receipt, as a page a customer reads.
	t.Run("the page shows the receipt", func(t *testing.T) {
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.order_view",
			"-environment", "development",
			"-input", "order_id=501",
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		for _, want := range []string{
			"shop.order.order_total",
			"2550",
		} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
	})
}
