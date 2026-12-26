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

// A customer who picked one product from the catalog reads its page: the code
// they searched for, the name, the price they would pay, how many are on hand.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// P-101 is a listed canned coffee at 1200 with 3 on hand in DRINK; P-104 is not
// listed, so a direct look at its code shows nothing, exactly as the catalog
// list does not show it.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopProductDetailReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the product detail real PostgreSQL read was not run")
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

	read := func(t *testing.T, code string) []map[string]string {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.product_detail",
			"-environment", "development",
			"-input", "code="+code,
			"-format", "json")
		if got.code != 0 {
			t.Fatalf("product detail read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
			t.Fatalf("the product detail did not succeed: %s", got.stdout)
		}
		if report.Result.RowsRead != len(report.Result.Rows) || report.Result.RowsOmitted != 0 {
			t.Fatalf("the row counts disagree with the rows: %+v", report.Result)
		}
		rows := make([]map[string]string, 0, len(report.Result.Rows))
		for _, row := range report.Result.Rows {
			fields := map[string]string{}
			for name, field := range row.Fields {
				// A field the Query did not fetch (state not-fetched) holds no
				// value; only the fetched fields are compared.
				if field.State == "not-fetched" {
					continue
				}
				fields[name] = productDetailText(t, field.Value)
			}
			rows = append(rows, fields)
		}
		return rows
	}

	t.Run("a listed product shows its page", func(t *testing.T) {
		rows := read(t, "P-101")
		if len(rows) != 1 {
			t.Fatalf("the code names one product, got %d rows", len(rows))
		}
		want := map[string]string{
			"shop.product.product_id": "101",
			"shop.product.code":       "P-101",
			"shop.product.name":       "缶コーヒー",
			"shop.product.price":      "1200",
			"shop.product.stock":      "3",
			"shop.product.category":   "DRINK",
		}
		for name, value := range want {
			if rows[0][name] != value {
				t.Fatalf("%s=%q, expected independently %q", name, rows[0][name], value)
			}
		}
	})

	t.Run("an unlisted product shows nothing on a direct look", func(t *testing.T) {
		rows := read(t, "P-104")
		if len(rows) != 0 {
			t.Fatalf("P-104 is not listed; a direct look returned %d rows", len(rows))
		}
	})

	t.Run("an unknown code shows nothing", func(t *testing.T) {
		rows := read(t, "P-999")
		if len(rows) != 0 {
			t.Fatalf("P-999 is not in the Seed; the look returned %d rows", len(rows))
		}
	})

	t.Run("digit-only codes preserve their spelling", func(t *testing.T) {
		if _, err := db.Exec("INSERT INTO public.products (product_id, code, name, price, stock, category, listed) VALUES (107, '0012345', 'A', 10, 1, 'DRINK', true), (108, '12345', 'B', 10, 1, 'DRINK', true)"); err != nil {
			t.Fatal(err)
		}
		for _, pair := range []struct{ code, id string }{{"0012345", "107"}, {"12345", "108"}} {
			rows := read(t, pair.code)
			if len(rows) != 1 || rows[0]["shop.product.product_id"] != pair.id || rows[0]["shop.product.code"] != pair.code {
				t.Fatalf("code %q returned %v, want the original code on product %s", pair.code, rows, pair.id)
			}
		}
	})

	// The page carries the product a customer would read.
	t.Run("the page shows the product", func(t *testing.T) {
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.product_detail",
			"-environment", "development",
			"-input", "code=P-101",
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		for _, want := range []string{
			"P-101",
			"1200",
			"shop.product.price",
		} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
	})
}

// productDetailText renders one value the read carried. The product page now
// answers whether the product can be ordered (a boolean), beside the numeric
// and text columns; every fetched value is compared as the text of the value.
func productDetailText(t *testing.T, value any) string {
	t.Helper()
	switch typed := value.(type) {
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return catalogText(t, value)
	}
}
