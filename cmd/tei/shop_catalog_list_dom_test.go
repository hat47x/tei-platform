package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The catalog list is what a visitor sees first. The page the CLI rendered
// from a real database is opened in a real browser at both widths, and the DOM
// is what is checked: every listed product in code order, the orderable notice
// beside it, and the document fitting the device.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// the listed products in code order are P-101, P-102, P-103, P-105, P-106
// (P-104 is not listed); P-102 alone holds zero stock, so only its orderable
// notice reads false.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogListPageShowsEveryListedProductInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the catalog list page was not observed in a real browser")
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
		"-pattern", "shop_catalog.catalog",
		"-environment", "development",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the catalog page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "catalog-list.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	// Every listed product, in code order, with its values and rule answers.
	wantCodes := []string{"101", "102", "103", "105", "106"}
	wantFirstRow := []string{"P-101", "1200", "true"}

	t.Run("desktop", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != len(wantCodes) {
			t.Fatalf("the page shows %d rows, the Seed lists %d products", len(seen.Rows), len(wantCodes))
		}
		for index, want := range wantCodes {
			if seen.Rows[index].Key != want {
				t.Fatalf("row %d shows key %q, expected independently %q (code order)",
					index, seen.Rows[index].Key, want)
			}
		}
		// The first row carries the product the visitor reads and the
		// orderable notice the SQL decided.
		joined := strings.Join(seen.Rows[0].Values, " ")
		for _, want := range wantFirstRow {
			if !strings.Contains(joined, want) {
				t.Fatalf("the first row does not show %q: %q", want, joined)
			}
		}
		// The rule answers for the product's own rules are on the row.
		answers := strings.Join(seen.Rows[0].Answers, "\n")
		if !strings.Contains(answers, "satisfied") {
			t.Fatalf("the first row does not answer its rules: %q", answers)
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
		if seen.ScrollWidth > seen.InnerWidth {
			t.Fatalf("the document is %dpx wide in a %dpx viewport", seen.ScrollWidth, seen.InnerWidth)
		}
		if !seen.NarrowRuleApplied {
			t.Fatal("the narrow-width layout rule did not apply at 375px")
		}
		if seen.MetaViewport == "" || !strings.Contains(seen.MetaViewport, "width=device-width") {
			t.Fatalf("the page does not declare a device-width viewport: %q", seen.MetaViewport)
		}
		// The same products are on the narrow page, in the same order.
		if len(seen.Rows) != len(wantCodes) {
			t.Fatalf("the narrow page shows %d rows, the Seed lists %d products", len(seen.Rows), len(wantCodes))
		}
		for index, want := range wantCodes {
			if seen.Rows[index].Key != want {
				t.Fatalf("narrow page row %d shows key %q, expected independently %q",
					index, seen.Rows[index].Key, want)
			}
		}
	})
}
