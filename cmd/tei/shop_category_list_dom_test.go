package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A visitor who reads the category list on a telephone sees the choices in the
// same order the desktop shows. The page the CLI rendered from a real database
// is opened in a real browser at both widths, and the DOM is what is checked.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// the listed categories are DRINK and STATIONERY, in name order.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCategoryListPageShowsTheChoicesInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the category list page was not observed in a real browser")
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

	// The page the CLI rendered from that database, written once and opened
	// by the browser exactly as a user would.
	rendered := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "shop_catalog",
		"-pattern", "shop_catalog.categories",
		"-environment", "development",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the category page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "categories.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("desktop", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != 2 {
			t.Fatalf("the page shows %d rows, the Seed lists two categories", len(seen.Rows))
		}
		// Name order: DRINK first, STATIONERY second. The rows' keys are the
		// product id the Query carried for each category.
		keys := []string{seen.Rows[0].Key, seen.Rows[1].Key}
		if keys[0] != "101" || keys[1] != "102" {
			t.Fatalf("the page shows keys %v, expected independently [101 102] (min product id per category)", keys)
		}
		joined := strings.Join(seen.Rows[0].Values, " ")
		if !strings.Contains(joined, "DRINK") {
			t.Fatalf("the first row does not show DRINK: %q", joined)
		}
		if second := strings.Join(seen.Rows[1].Values, " "); !strings.Contains(second, "STATIONERY") {
			t.Fatalf("the second row does not show STATIONERY: %q", second)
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
		// The same choices are on the narrow page, in the same order.
		if len(seen.Rows) != 2 {
			t.Fatalf("the narrow page shows %d rows, the Seed lists two categories", len(seen.Rows))
		}
		if seen.Rows[0].Key != "101" || seen.Rows[1].Key != "102" {
			t.Fatalf("the narrow page shows keys %+v, expected independently [101 102]", []string{seen.Rows[0].Key, seen.Rows[1].Key})
		}
	})
}
