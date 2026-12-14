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

// A visitor who knows part of a product's name searches with it. The catalog
// narrows to the products whose name holds the term, in code order, and every
// other filter keeps its meaning.
//
// The expectations are hand-written from the Seed in testdata/shop-catalog/:
// the listed products' names are 缶コーヒー (P-101), ノート (P-102), 一番搾り
// 生ビール (P-103), 負の価格の不正な商品 (P-105), ファイル (P-106). The term
// コーヒー names exactly P-101; the term 一番 names exactly P-103; a term no
// product's name holds names nothing.
//
// A missing DSN skips the test; a skip is not a pass.
func TestShopCatalogSearchesByNameThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_shop_catalog_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the catalog search real PostgreSQL read was not run")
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

	read := func(t *testing.T, inputs ...string) []string {
		t.Helper()
		args := []string{
			"-workspace", workspace,
			"-application", "shop_catalog",
			"-pattern", "shop_catalog.catalog",
			"-environment", "development",
		}
		for _, input := range inputs {
			args = append(args, "-input", input)
		}
		args = append(args, "-format", "json")
		got := runCLIProcessWithStreams(t, binary, append([]string{"view"}, args...)...)
		if got.code != 0 {
			t.Fatalf("catalog read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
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
				RowsRead    int `json:"rowsRead"`
				RowsPrinted int `json:"rowsPrinted"`
				RowsOmitted int `json:"rowsOmitted"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		if !report.OK {
			t.Fatalf("the catalog read did not succeed: %s", got.stdout)
		}
		codes := make([]string, 0, len(report.Result.Rows))
		for _, row := range report.Result.Rows {
			codes = append(codes, catalogText(t, row.Fields["shop.product.code"].Value))
		}
		return codes
	}

	t.Run("a term inside one name names that product", func(t *testing.T) {
		codes := read(t, "q=コーヒー")
		// The Seed fixes P-101 as 缶コーヒー; no other listed name holds the
		// term.
		if len(codes) != 1 || codes[0] != "P-101" {
			t.Fatalf("searching コーヒー gives %v, expected independently [P-101]", codes)
		}
	})

	t.Run("a term inside another name names that product", func(t *testing.T) {
		codes := read(t, "q=ファイル")
		if len(codes) != 1 || codes[0] != "P-106" {
			t.Fatalf("searching ファイル gives %v, expected independently [P-106]", codes)
		}
	})

	t.Run("a term no name holds names nothing", func(t *testing.T) {
		codes := read(t, "q=存在しない商品名")
		if len(codes) != 0 {
			t.Fatalf("searching a term no name holds gives %v, want nothing", codes)
		}
	})

	t.Run("the search narrows on top of the category", func(t *testing.T) {
		codes := read(t, "category=DRINK", "q=一批")
		// The Seed fixes P-103 (一批的应变) in DRINK; the term 一批 holds in
		// no other listed name, in DRINK or anywhere.
		if len(codes) != 1 || codes[0] != "P-103" {
			t.Fatalf("searching DRINK with 一批 gives %v, expected independently [P-103]", codes)
		}
	})

	t.Run("an empty term reads as no filter", func(t *testing.T) {
		codes := read(t, "q=")
		if len(codes) != 5 {
			t.Fatalf("an empty term lists %d products, the Seed has 5 listed", len(codes))
		}
	})

	t.Run("a percent in the term acts as the pattern it writes", func(t *testing.T) {
		codes := read(t, "q=%")
		// The percent is PostgreSQL's own LIKE wildcard, and the Query's SQL
		// does not reinterpret it: the caller writes the pattern the SQL
		// matches. A lone percent matches every row.
		if len(codes) != 5 {
			t.Fatalf("searching %% gives %v, want all five (the percent is the SQL's own wildcard)", codes)
		}
	})
}
