package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test reads a public shop's catalog from a real, disposable PostgreSQL
// database through the product CLI.
//
// It is the third business application in the examples (after the order entry
// workspace and the stock ledger), and it is the first one a visitor sees:
// a public list of products, filtered by category, with a price rule and a
// stock rule answered for every row.
//
// The expected rows, prices, stocks and rule answers are hand-written from the
// Seed in testdata/shop-catalog/ and from the Query's own SQL (listed rows
// only, filtered by category, ordered by code). They are not copied from the
// CLI output.
//
// A missing DSN skips the test; a skip is not a pass. The disposable-database
// name is confirmed before any DDL runs.
func TestShopCatalogReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the shop catalog real PostgreSQL read was not run")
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

	// The table comes from the same declarations the read uses, so the read
	// cannot pass against a shape the test invented.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "shop_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	if !strings.Contains(ddl.stdout, `"products"`) {
		t.Fatalf("the generated DDL does not create products: %s", ddl.stdout)
	}
	if _, err := db.Exec("drop table if exists public.products cascade"); err != nil {
		t.Fatalf("cannot reset public.products: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.products cascade"); err != nil {
			t.Errorf("cannot clean up public.products: %v", err)
		}
	})
	for _, statement := range splitSQLStatements(t, ddl.stdout) {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("a printed statement did not apply: %v\nstatement:\n%s", err, statement)
		}
	}
	seed, err := os.ReadFile(filepath.Join(fixtures, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed the catalog: %v", err)
	}

	// The Workspace must validate at the same revision the database read uses.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the catalog Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	rawExpected, err := os.ReadFile(filepath.Join(fixtures, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		AllCategories struct {
			Codes            []string          `json:"codes"`
			Prices           map[string]string `json:"prices"`
			Stock            map[string]string `json:"stock"`
			PriceNonNegative map[string]string `json:"priceNonNegative"`
			StockNonNegative map[string]string `json:"stockNonNegative"`
		} `json:"allCategories"`
		DrinkCategory struct {
			Codes []string `json:"codes"`
		} `json:"drinkCategory"`
		StationeryCategory struct {
			Codes []string `json:"codes"`
		} `json:"stationeryCategory"`
	}
	if err := json.Unmarshal(rawExpected, &expected); err != nil {
		t.Fatalf("cannot read the independent expectation: %v", err)
	}

	// read reads the catalog for one category and returns the codes it listed
	// with the value and the rule answer of every row.
	read := func(t *testing.T, category string) (codes []string, prices map[string]string, stock map[string]string,
		priceAnswers map[string]string, stockAnswers map[string]string) {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.catalog",
			"-environment", "development",
			"-input", "category="+category,
			"-format", "json")
		if got.code != 0 {
			t.Fatalf("catalog read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		if strings.Contains(got.stdout, dsn) {
			t.Fatal("the database connection string appeared in the JSON output")
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Application string                       `json:"application"`
				Pattern     string                       `json:"pattern"`
				Query       string                       `json:"query"`
				Data        string                       `json:"data"`
				Rows        []json.RawMessage            `json:"rows"`
				PerRow      map[string]map[string]string `json:"perRow"`
				RowsRead    int                          `json:"rowsRead"`
				RowsPrinted int                          `json:"rowsPrinted"`
				RowLimit    int                          `json:"rowLimit"`
				RowsOmitted int                          `json:"rowsOmitted"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		if !report.OK {
			t.Fatalf("the catalog read did not succeed: %s", got.stdout)
		}
		if report.Result.Application != "shop_catalog" || report.Result.Pattern != "shop_catalog.catalog" ||
			report.Result.Query != "shop_catalog.catalog" || report.Result.Data != "shop.product" {
			t.Fatalf("the read identity is wrong: %+v", report.Result)
		}
		if report.Result.RowsRead != len(report.Result.Rows) ||
			report.Result.RowsPrinted != len(report.Result.Rows) || report.Result.RowsOmitted != 0 {
			t.Fatalf("the row counts disagree with the rows: %+v", report.Result)
		}
		codes = make([]string, 0, len(report.Result.Rows))
		prices = map[string]string{}
		stock = map[string]string{}
		priceAnswers = map[string]string{}
		stockAnswers = map[string]string{}
		for _, raw := range report.Result.Rows {
			var row struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				t.Fatalf("row: %v", err)
			}
			codes = append(codes, row.Fields["shop.product.code"].Value.(string))
			prices[row.Fields["shop.product.code"].Value.(string)] = catalogText(t, row.Fields["shop.product.price"].Value)
			stock[row.Fields["shop.product.code"].Value.(string)] = catalogText(t, row.Fields["shop.product.stock"].Value)
			priceAnswers[row.Fields["shop.product.code"].Value.(string)] =
				report.Result.PerRow[row.Key]["shop.product.price_non_negative"]
			stockAnswers[row.Fields["shop.product.code"].Value.(string)] =
				report.Result.PerRow[row.Key]["shop.product.stock_non_negative"]
		}
		return codes, prices, stock, priceAnswers, stockAnswers
	}

	t.Run("the public catalog lists the listed products", func(t *testing.T) {
		codes, prices, stock, priceAnswers, stockAnswers := read(t, "ALL")
		if !reflect.DeepEqual(codes, expected.AllCategories.Codes) {
			t.Fatalf("the catalog lists %v, expected independently %v (listed rows, ordered by code)",
				codes, expected.AllCategories.Codes)
		}
		for code, want := range expected.AllCategories.Prices {
			if prices[code] != want {
				t.Fatalf("product %s price=%q, expected independently %q", code, prices[code], want)
			}
		}
		for code, want := range expected.AllCategories.Stock {
			if stock[code] != want {
				t.Fatalf("product %s stock=%q, expected independently %q", code, stock[code], want)
			}
		}
		// The rules are answered for every listed row, including the one whose
		// price breaks the rule: the catalog shows it and says it is wrong.
		for code, want := range expected.AllCategories.PriceNonNegative {
			if priceAnswers[code] != want {
				t.Fatalf("product %s price_non_negative=%q, expected independently %q",
					code, priceAnswers[code], want)
			}
		}
		for code, want := range expected.AllCategories.StockNonNegative {
			if stockAnswers[code] != want {
				t.Fatalf("product %s stock_non_negative=%q, expected independently %q",
					code, stockAnswers[code], want)
			}
		}
	})

	t.Run("the category input narrows the catalog", func(t *testing.T) {
		drinks, _, _, _, _ := read(t, "DRINK")
		if !reflect.DeepEqual(drinks, expected.DrinkCategory.Codes) {
			t.Fatalf("the DRINK catalog lists %v, expected independently %v", drinks, expected.DrinkCategory.Codes)
		}
		stationery, _, _, _, _ := read(t, "STATIONERY")
		if !reflect.DeepEqual(stationery, expected.StationeryCategory.Codes) {
			t.Fatalf("the STATIONERY catalog lists %v, expected independently %v",
				stationery, expected.StationeryCategory.Codes)
		}
	})

	// The same catalog, as a page a visitor opens. The page carries the rows
	// and the rule answers, and the coverage statement says why the list is
	// partial.
	t.Run("the page shows the same rows", func(t *testing.T) {
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.catalog",
			"-environment", "development",
			"-input", "category=ALL",
			"-format", "html")
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		// The page shows the columns the Query selected, not only the keys and
		// the answers: a visitor came for the code, the name and the price.
		for _, want := range []string{
			"shop_catalog.catalog",
			"coverage: partial",
			"shop.product.code",
			"shop.product.name",
			"shop.product.price",
			"P-101",
			"缶コーヒー",
			"1200",
			"P-105",
			"not-satisfied",
		} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
		// A product that is not listed must not appear on the public page.
		if strings.Contains(page.stdout, "P-104") {
			t.Fatal("the page shows a product that is not listed")
		}
	})
}

// catalogText renders one value the read carried as the text a reader sees. A
// decimal column comes back as text and an integer column as a number; both
// are compared as the text of the value.
func catalogText(t *testing.T, value any) string {
	t.Helper()
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		t.Fatalf("the catalog value has an unexpected type: %#v", value)
		return ""
	}
}
