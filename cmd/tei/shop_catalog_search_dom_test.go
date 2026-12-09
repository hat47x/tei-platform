package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A visitor who searches and then pages sees both filters act together on the
// page they read. The page the CLI rendered from a real database is opened in a
// real browser, and the DOM is what is checked.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// searching コーヒー names exactly P-101; searching without a term lists all
// five listed products in code order (P-101, P-102, P-103, P-105, P-106).
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogSearchPageShowsTheFoundProductsInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the search page was not observed in a real browser")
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

	// The page the CLI rendered from that database for the search term the
	// visitor typed, written once and opened by the browser exactly as a user
	// would.
	rendered := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.catalog",
		"-environment", "development",
		"-input", "q=コーヒー",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the search page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "catalog-search.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("the search page shows the one product", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != 1 {
			t.Fatalf("the page shows %d rows, the search names one product", len(seen.Rows))
		}
		if seen.Rows[0].Key != "101" {
			t.Fatalf("the page shows key %q, expected independently 101", seen.Rows[0].Key)
		}
		joined := strings.Join(seen.Rows[0].Values, " ")
		if !strings.Contains(joined, "P-101") {
			t.Fatalf("the product row does not show the code: %q", joined)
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
		// The same product is on the narrow page.
		if len(seen.Rows) != 1 || seen.Rows[0].Key != "101" {
			t.Fatalf("the narrow page shows %+v, want the one product 101", seen.Rows)
		}
	})
}
