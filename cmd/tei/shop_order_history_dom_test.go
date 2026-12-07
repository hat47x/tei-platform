package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A customer reads their order history on a telephone as often as on a desktop.
// The history page is opened in a real browser at both widths, and the DOM is
// what is checked: the totals a receipt shows, the newest-first order, and the
// document fitting the device.
//
// The expected rows are hand-written from the Seed in testdata/shop-catalog/:
// three orders on 2026-12-01 (501 at 09:30, 502 at 10:15, 503 at 11:00) with
// totals 2550, 2400 and 0, newest first.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopOrderHistoryPageShowsTheReceiptInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order history page was not observed in a real browser")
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

	// The page the CLI rendered from that database, written once and opened by
	// the browser exactly as a user would.
	rendered := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.order_history",
		"-environment", "development",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the history page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "order-history.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	// The totals the Seed fixes, newest first: 503 (0), 502 (2400), 501 (2550).
	t.Run("desktop", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != 3 {
			t.Fatalf("the page shows %d rows, the Seed has 3 orders", len(seen.Rows))
		}
		wantOrder := []string{"503", "502", "501"}
		for index, want := range wantOrder {
			if seen.Rows[index].Key != want {
				t.Fatalf("row %d shows key %q, expected independently %q (newest first)",
					index, seen.Rows[index].Key, want)
			}
		}
		joined := strings.Join(strings.Fields(strings.Join(seen.Rows[0].Values, " ")), " ")
		if !strings.Contains(joined, "0") {
			t.Fatalf("the newest order 503 shows no total 0: %q", joined)
		}
		if !strings.Contains(strings.Join(strings.Fields(strings.Join(seen.Rows[1].Values, " ")), " "), "2400") {
			t.Fatalf("order 502 does not show the total 2400")
		}
		if !strings.Contains(strings.Join(strings.Fields(strings.Join(seen.Rows[2].Values, " ")), " "), "2550") {
			t.Fatalf("order 501 does not show the total 2550")
		}
	})

	t.Run("telephone width", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 375, 812)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if seen.InnerWidth != 375 {
			t.Fatalf("the browser viewport is %dpx, expected 375px", seen.InnerWidth)
		}
		// The page must not grow wider than the device.
		if seen.ScrollWidth > seen.InnerWidth {
			t.Fatalf("the document is %dpx wide in a %dpx viewport", seen.ScrollWidth, seen.InnerWidth)
		}
		if !seen.NarrowRuleApplied {
			t.Fatal("the narrow-width layout rule did not apply at 375px")
		}
		if seen.MetaViewport == "" || !strings.Contains(seen.MetaViewport, "width=device-width") {
			t.Fatalf("the page does not declare a device-width viewport: %q", seen.MetaViewport)
		}
		// The same orders the desktop view showed are on the narrow page.
		if len(seen.Rows) != 3 {
			t.Fatalf("the narrow page shows %d rows, the Seed has 3 orders", len(seen.Rows))
		}
		wantOrder := []string{"503", "502", "501"}
		for index, want := range wantOrder {
			if seen.Rows[index].Key != want {
				t.Fatalf("narrow page row %d shows key %q, expected independently %q",
					index, seen.Rows[index].Key, want)
			}
		}
	})
}
