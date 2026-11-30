//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next product change is to decide a rule whose
// operator is declared in a different source than the rule. #6171 carried the
// assignment into `semantic.Validation.Inputs`, #6182 and #6184 check the
// assignment against the declaration in the World, but no product path had
// shown the carried inputs being read and decided against real rows.
//
// This test puts the operator in one `*.tei.md` and the rule in another, and
// asks the shipped CLI for the rule's answer on rows that came from PostgreSQL.
//
// The expectations are written from the seed and the contract (low <= value <=
// high, the subject supplies value, low and high are assigned by name), not
// read back from the run:
//
//	order 1001: quantity 2, 0, 5; unit_price 100, 250, 0
//
// With `low: 0 high: unit_price`, only the third line (quantity 5, unit_price 0)
// is above its upper bound, so it is the only not-satisfied answer.
func TestAnOperatorDeclaredInAnotherSourceDecidesRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		shipped_on varchar
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed the detail rows: %v", err)
	}
	// The seeded quantities and prices are the source of the expectations, so a
	// change to the seed shows up here as a wrong expectation rather than as a
	// silently different read.
	var quantities, prices []string
	rows, err := db.Query("select quantity, unit_price from public.order_lines where order_id = 1001 order by line_number, order_line_id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var quantity, price string
		if err := rows.Scan(&quantity, &price); err != nil {
			t.Fatal(err)
		}
		quantities = append(quantities, quantity)
		prices = append(prices, price)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	_ = rows.Close()
	if len(quantities) != 3 || quantities[0] != "2.000" || quantities[1] != "0.000" || quantities[2] != "5.000" {
		t.Fatalf("the seeded quantities read %v, not the three this test expects", quantities)
	}
	if prices[2] != "0.00" {
		t.Fatalf("the third line's unit_price is %q, not 0.00", prices[2])
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(content, "languages:") {
		t.Fatal("the reference workspace already selects a language; this test would not describe the change it makes")
	}
	content = append(content, []byte(
		"languages:\n  - tei.authoring/v1\n"+
			"implementations:\n  - operator: sales.within\n    use: tei.number.within\n")...)
	if err := os.WriteFile(manifest, content, 0o644); err != nil {
		t.Fatal(err)
	}
	// The operator is declared in one document...
	const operatorDocument = "```tei\n" +
		"namespace sales\n\n" +
		"operator sales.within:\n" +
		"  takes value: number\n  takes low: number\n  takes high: number\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "aa-within-operator.tei.md"), []byte(operatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	// ...and the rule that uses it in another.
	const ruleDocument = "```tei\n" +
		"namespace sales\n\n" +
		"rule sales.order_line.quantity_within_price:\n" +
		"  sales.order_line.quantity is sales.within low: 0 high: sales.order_line.unit_price\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-within-rule.tei.md"), []byte(ruleDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order_line.quantity_within_price\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose rule names an operator from another source did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1001", "-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("the read failed: %s%s", got.stdout, got.stderr)
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string                       `json:"coverage"`
			PerRow   map[string]map[string]string `json:"perRow"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the read did not succeed: %s", got.stdout)
	}
	if report.Result.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete", report.Result.Coverage)
	}
	for key, want := range map[string]string{
		"1": "satisfied",
		"2": "satisfied",
		"3": "not-satisfied",
	} {
		answer, present := report.Result.PerRow[key]["sales.order_line.quantity_within_price"]
		if !present {
			t.Fatalf("row %s carries no answer for the rule: %+v", key, report.Result.PerRow)
		}
		if answer != want {
			t.Fatalf("row %s: quantity_within_price=%q, independently expected %q (line 3 holds quantity 5 above its unit_price 0)",
				key, answer, want)
		}
	}
}
