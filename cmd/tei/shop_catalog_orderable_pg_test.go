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

// A visitor must be told whether they can order what they are looking at. The
// catalog list and the product page both answer it: the product's own stock, as
// the SQL decides it (stock > 0), read in the one statement the Query declares.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// P-102 (a notebook, price 300) holds 0 on hand, so it is shown but is not
// orderable; P-101 holds 3, so it is orderable. A product the shop stopped
// listing (P-104) is not shown at all, and so answers nothing.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogTellsTheVisitorWhatCanBeOrdered(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the orderable notice was not read from real PostgreSQL")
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

	// orderableOf reads the notice from the pattern the caller names, for the
	// product code it asks about.
	orderableOf := func(t *testing.T, pattern string, inputs ...string) (string, bool) {
		t.Helper()
		args := []string{
			"-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", pattern,
			"-environment", "development",
		}
		for _, input := range inputs {
			args = append(args, "-input", input)
		}
		args = append(args, "-format", "json")
		got := runCLIProcessWithStreams(t, binary, append([]string{"view"}, args...)...)
		if got.code != 0 {
			t.Fatalf("read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
			t.Fatalf("the read did not succeed: %s", got.stdout)
		}
		if len(report.Result.Rows) != 1 {
			t.Fatalf("the read returned %d rows, want the one product", len(report.Result.Rows))
		}
		fields := report.Result.Rows[0].Fields
		field, held := fields["shop.product.orderable"]
		if !held || field.State == "not-fetched" {
			t.Fatalf("the read does not carry the orderable notice: %v", fields)
		}
		orderable, isBool := field.Value.(bool)
		if !isBool {
			t.Fatalf("the orderable notice is %T, want a boolean", field.Value)
		}
		return catalogText(t, fields["shop.product.code"].Value), orderable
	}

	t.Run("a product in stock is orderable", func(t *testing.T) {
		code, orderable := orderableOf(t, "shop_catalog.product_detail", "code=P-101")
		if code != "P-101" || !orderable {
			t.Fatalf("product %s orderable=%v, the Seed gives P-101 three on hand", code, orderable)
		}
	})

	t.Run("a product out of stock is shown but not orderable", func(t *testing.T) {
		code, orderable := orderableOf(t, "shop_catalog.product_detail", "code=P-102")
		if code != "P-102" || orderable {
			t.Fatalf("product %s orderable=%v, the Seed gives P-102 zero on hand", code, orderable)
		}
	})

	t.Run("the list carries the notice for every row", func(t *testing.T) {
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.catalog",
			"-environment", "development",
			"-format", "json")
		if got.code != 0 {
			t.Fatalf("catalog read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
		if !report.OK || len(report.Result.Rows) != 5 {
			t.Fatalf("the catalog lists %d rows, the Seed has 5 listed", len(report.Result.Rows))
		}
		// The Seed fixes P-102 with zero stock; every other listed product
		// holds some.
		for _, row := range report.Result.Rows {
			code := productDetailText(t, row.Fields["shop.product.code"].Value)
			orderable, isBool := row.Fields["shop.product.orderable"].Value.(bool)
			if !isBool {
				t.Fatalf("product %s carries no orderable notice", code)
			}
			want := code != "P-102"
			if orderable != want {
				t.Fatalf("product %s orderable=%v, expected independently %v", code, orderable, want)
			}
		}
	})
}
