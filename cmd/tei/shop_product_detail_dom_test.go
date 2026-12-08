package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A customer reads one product's page on a telephone as often as on a desktop.
// The page the CLI rendered from a real database is opened in a real browser at
// both widths, and the DOM is what is checked: the product the customer picked,
// its price, and the document fitting the device.
//
// The expected values are hand-written from the Seed in testdata/shop-catalog/:
// P-101 is a listed canned coffee at 1200 with 3 on hand.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopProductDetailPageShowsTheProductInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the product detail page was not observed in a real browser")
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

	// The page the CLI rendered from that database for the product the
	// customer picked, written once and opened by the browser exactly as a
	// user would.
	rendered := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.product_detail",
		"-environment", "development",
		"-input", "code=P-101",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the product page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "product-detail.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	// The product the customer picked, at both widths.
	t.Run("desktop", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != 1 {
			t.Fatalf("the page shows %d rows, one product was asked for", len(seen.Rows))
		}
		if seen.Rows[0].Key != "101" {
			t.Fatalf("the page shows key %q, expected independently 101", seen.Rows[0].Key)
		}
		joined := strings.Join(seen.Rows[0].Values, " ")
		for _, want := range []string{"P-101", "1200", "3"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("the product row does not show %q: %q", want, joined)
			}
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
		// The same product is on the narrow page.
		if len(seen.Rows) != 1 || seen.Rows[0].Key != "101" {
			t.Fatalf("the narrow page shows %+v, want the one product 101", seen.Rows)
		}
		joined := strings.Join(seen.Rows[0].Values, " ")
		if !strings.Contains(joined, "P-101") {
			t.Fatalf("the narrow page does not show the product code: %q", joined)
		}
	})
}
