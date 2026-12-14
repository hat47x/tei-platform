package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A product's page tells the visitor not only what the product is but what the
// shop's own rules say about it: the price is not negative, the stock is not
// negative. The page the CLI rendered from a real database is opened in a real
// browser, and the DOM is what is checked.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// P-101 (price 1200, stock 3) satisfies both rules; P-105 (price -1, stock 2)
// breaks the price rule and satisfies the stock rule.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopProductPageCarriesTheRuleAnswersInARealBrowser(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the product rule answers were not observed in a real browser")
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

	render := func(t *testing.T, code string) string {
		t.Helper()
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.product_detail",
			"-environment", "development",
			"-input", "code="+code,
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("the page for %s did not render: code=%d stderr=%s", code, page.code, page.stderr)
		}
		return page.stdout
	}

	// The page for the good product carries two satisfied answers, beside the
	// values the visitor came for.
	t.Run("the good product shows two satisfied answers", func(t *testing.T) {
		pagePath := filepath.Join(t.TempDir(), "p101.html")
		if err := os.WriteFile(pagePath, []byte(render(t, "P-101")), 0o600); err != nil {
			t.Fatal(err)
		}
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if len(seen.Rows) != 1 {
			t.Fatalf("the page shows %d rows, one product was asked for", len(seen.Rows))
		}
		answers := strings.Join(seen.Rows[0].Answers, "\n")
		if strings.Count(answers, "satisfied") != 2 {
			t.Fatalf("the page answers %q, want two satisfied rules", answers)
		}
		// The rule names the answers belong to are the page's headers.
		headers := strings.Join(seen.Headers, " ")
		if !strings.Contains(headers, "shop.product.price_non_negative") ||
			!strings.Contains(headers, "shop.product.stock_non_negative") {
			t.Fatalf("the page headers do not name both rules: %q", headers)
		}
	})

	// The page for the rule-breaking product names the rule the row breaks.
	t.Run("the rule-breaking product names the broken rule", func(t *testing.T) {
		pagePath := filepath.Join(t.TempDir(), "p105.html")
		if err := os.WriteFile(pagePath, []byte(render(t, "P-105")), 0o600); err != nil {
			t.Fatal(err)
		}
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		answers := seen.Rows[0].Answers
		// The price rule's answer reads not-satisfied; the stock rule stays
		// satisfied. The answers themselves carry the verdicts, one per rule,
		// so the exact words are compared per row.
		if len(answers) != 2 {
			t.Fatalf("the page answers %d rules, want the two product rules", len(answers))
		}
		if answers[0] != "not-satisfied" || answers[1] != "satisfied" {
			t.Fatalf("the page answers %v, expected independently [not-satisfied satisfied] (price, stock)", answers)
		}
		headers := strings.Join(seen.Headers, " ")
		if !strings.Contains(headers, "shop.product.price_non_negative") {
			t.Fatalf("the page headers do not name the price rule: %q", headers)
		}
	})
}
