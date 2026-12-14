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

// A visitor who narrows the catalog needs the choices the narrowing accepts.
// The category list answers it: the categories the listed products hold, with
// no duplicates, in name order. A category only unlisted products hold is not
// a choice.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// DRINK (P-101, P-103, P-105 listed) and STATIONERY (P-102, P-106 listed).
// P-104 is not listed; its category would still read DRINK, which changes
// nothing here, so the Seed also answers the "only unlisted" case through the
// SQL's own rule: a category of a product the shop stopped listing does not
// appear on its own.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCategoryListReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the category list real PostgreSQL read was not run")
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

	t.Run("the listed categories, once each, in name order", func(t *testing.T) {
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.categories",
			"-environment", "development",
			"-format", "json")
		if got.code != 0 {
			t.Fatalf("category list read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
			t.Fatalf("the category list did not succeed: %s", got.stdout)
		}
		categories := make([]string, 0, len(report.Result.Rows))
		for _, row := range report.Result.Rows {
			categories = append(categories, catalogText(t, row.Fields["shop.product.category"].Value))
		}
		// The Seed fixes two listed categories. Name order puts DRINK first.
		want := []string{"DRINK", "STATIONERY"}
		if len(categories) != len(want) {
			t.Fatalf("the category list is %v, expected independently %v", categories, want)
		}
		for index, wantCategory := range want {
			if categories[index] != wantCategory {
				t.Fatalf("row %d is %q, expected independently %q", index, categories[index], wantCategory)
			}
		}
	})

	// The page carries the choices, in a form a visitor reads beside the list.
	t.Run("the page shows the choices", func(t *testing.T) {
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.categories",
			"-environment", "development",
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		for _, want := range []string{"DRINK", "STATIONERY"} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
	})
}
