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

// A customer can look back at their orders: every order with its line count
// and total, newest first, optionally from a day forward.
//
// The expected rows are hand-written from the Seed in testdata/shop-catalog/.
// They are not copied from the CLI output: the Seed fixes three orders on
// 2026-12-01 (501 at 09:30, 502 at 10:15, 503 at 11:00), the aggregates come
// from the Seed's lines (501: 2 lines / 2550, 502: 1 line / 2400, 503: no line
// / 0), and the Query orders by ordered_at DESC with the order id as the tie
// breaker.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopOrderHistoryReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order history real PostgreSQL read was not run")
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

	read := func(t *testing.T, since string) []struct {
		OrderID   string
		LineCount string
		Total     string
	} {
		t.Helper()
		args := []string{
			"-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.order_history",
			"-environment", "development",
		}
		if since != "" {
			args = append(args, "-input", "since="+since)
		}
		args = append(args, "-format", "json")
		got := runCLIProcessWithStreams(t, binary, append([]string{"view"}, args...)...)
		if got.code != 0 {
			t.Fatalf("order history read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
			t.Fatalf("the order history did not succeed: %s", got.stdout)
		}
		if report.Result.RowsRead != len(report.Result.Rows) || report.Result.RowsOmitted != 0 {
			t.Fatalf("the row counts disagree with the rows: %+v", report.Result)
		}
		rows := make([]struct {
			OrderID   string
			LineCount string
			Total     string
		}, 0, len(report.Result.Rows))
		for _, row := range report.Result.Rows {
			rows = append(rows, struct {
				OrderID   string
				LineCount string
				Total     string
			}{
				OrderID:   catalogText(t, row.Fields["shop.order.order_id"].Value),
				LineCount: catalogText(t, row.Fields["shop.order.line_count"].Value),
				Total:     catalogText(t, row.Fields["shop.order.order_total"].Value),
			})
		}
		return rows
	}

	t.Run("no since lists every order, newest first", func(t *testing.T) {
		rows := read(t, "")
		want := []struct{ OrderID, LineCount, Total string }{
			{"503", "0", "0"},
			{"502", "1", "2400"},
			{"501", "2", "2550"},
		}
		if len(rows) != len(want) {
			t.Fatalf("the history lists %d orders, the Seed has %d", len(rows), len(want))
		}
		for index, wantRow := range want {
			if rows[index] != wantRow {
				t.Fatalf("row %d is %+v, expected independently %+v (newest first)",
					index, rows[index], wantRow)
			}
		}
	})

	t.Run("since narrows to orders from that moment", func(t *testing.T) {
		rows := read(t, "2026-12-01T10:00:00Z")
		want := []struct{ OrderID, LineCount, Total string }{
			{"503", "0", "0"},
			{"502", "1", "2400"},
		}
		if len(rows) != len(want) {
			t.Fatalf("the history lists %d orders, want %d (501 is before 10:00)", len(rows), len(want))
		}
		for index, wantRow := range want {
			if rows[index] != wantRow {
				t.Fatalf("row %d is %+v, expected independently %+v", index, rows[index], wantRow)
			}
		}
	})

	// The page carries the totals, in a form a customer can read.
	t.Run("the page shows the history", func(t *testing.T) {
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.order_history",
			"-environment", "development",
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		for _, want := range []string{
			"shop.order.order_total",
			"2550",
			"2400",
		} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
	})
}
