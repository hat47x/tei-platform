package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A chain five deep, decided from its far end: apex is applied after top, top
// after upper, upper after mid, mid after rate, and rate reads quantity alone.
// The closure is recursive, so depth is unbounded in principle; this test makes
// the recursion's depth visible on real rows, one step past the four-deep chain
// (§95.3).
//
// The same rows also carry the two undecided shapes the earlier chains
// measured: line 3 has quantity 5, which rate's rows do not cover (no-match),
// and line 3's quantity is then set to null (missing). On both, every fed input
// below stays unread and the whole chain above stays undecided.
//
// A missing DSN skips the test. A skip is not a pass.
func TestOrderedChainFiveDeepFeedsThroughOnRealRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the five-deep chain real PostgreSQL read was not run")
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

	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeFiveChainDecisionSources(t, workspaceRoot)

	binary := buildCLIForLifecycle(t)
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspaceRoot,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the five-deep chain did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// All five decisions of the chain are applied.
	for _, operator := range []string{"sales.rate", "sales.mid", "sales.upper", "sales.top", "sales.apex"} {
		var applied bool
		for _, table := range report.Result.DecisionTables {
			if table.Operator == operator {
				applied = true
			}
		}
		if !applied {
			t.Fatalf("%s was not applied: tables=%+v notApplied=%+v", operator,
				report.Result.DecisionTables, report.Result.DecisionNotApplied)
		}
	}
	// Lines 1 and 2 feed through all five links.
	for _, key := range []string{"1", "2"} {
		want := map[string]string{
			"sales.rate":  "1",
			"sales.mid":   "10",
			"sales.upper": "100",
			"sales.top":   "1000",
			"sales.apex":  "10000",
		}
		for operator, answer := range want {
			got := report.Result.DecisionPerRow[key][operator]
			if got.Outcome != "matched" || got.Answer != answer {
				t.Fatalf("line %s %s: outcome=%q answer=%q, want matched %q", key, operator, got.Outcome, got.Answer, answer)
			}
		}
	}
	// Line 3 has quantity 5, which rate does not answer: rate is no-match, and
	// the whole chain above stays undecided naming band as unread.
	line3 := report.Result.DecisionPerRow["3"]
	if line3["sales.rate"].Outcome != "no-match" {
		t.Fatalf("line 3 rate: outcome = %q, want no-match", line3["sales.rate"].Outcome)
	}
	for _, operator := range []string{"sales.mid", "sales.upper", "sales.top", "sales.apex"} {
		answer := line3[operator]
		if answer.Outcome != "undecided" {
			t.Fatalf("line 3 %s: outcome = %q, want undecided", operator, answer.Outcome)
		}
	}
	// Line 3's quantity is then set to null: rate says the value is missing, and
	// the whole chain above stays undecided again (§92, §98 on the four-deep).
	if _, err := db.Exec("alter table public.order_lines alter column quantity drop not null"); err != nil {
		t.Fatalf("cannot allow a null quantity in the disposable database: %v", err)
	}
	if _, err := db.Exec("update public.order_lines set quantity = null where order_line_id = 3"); err != nil {
		t.Fatalf("cannot set quantity to null on line 3: %v", err)
	}
	nullReport := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	nullRate := nullReport.Result.DecisionPerRow["3"]["sales.rate"]
	if nullRate.Outcome != "undecided" {
		t.Fatalf("line 3 rate on null: outcome = %q, want undecided", nullRate.Outcome)
	}
	var namesQuantity bool
	for _, missing := range nullRate.Missing {
		if missing == "quantity" {
			namesQuantity = true
		}
	}
	if !namesQuantity {
		t.Fatalf("line 3 rate on null: missing = %v, want it to name quantity", nullRate.Missing)
	}
	for _, operator := range []string{"sales.mid", "sales.upper", "sales.top", "sales.apex"} {
		answer := nullReport.Result.DecisionPerRow["3"][operator]
		if answer.Outcome != "undecided" {
			t.Fatalf("line 3 %s on null: outcome = %q, want undecided", operator, answer.Outcome)
		}
	}
	// None of the chain's decisions is reported as not applied.
	for _, notApplied := range nullReport.Result.DecisionNotApplied {
		if notApplied.Operator == "sales.rate" || notApplied.Operator == "sales.mid" || notApplied.Operator == "sales.upper" || notApplied.Operator == "sales.top" || notApplied.Operator == "sales.apex" {
			t.Fatalf("the chained decision %s was reported as not applied: %s", notApplied.Operator, notApplied.Reason)
		}
	}
}

// writeFiveChainDecisionSources adds the five decisions: rate answers band from
// the quantity, and each later decision turns the previous answer into the next
// input through its own order.
func writeFiveChainDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# a chain five deep, decided from its far end\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator rate:\n" +
		"  takes quantity: number\n\n" +
		"operator mid:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator upper:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator top:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator apex:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n" +
		"```\n\n" +
		"<!-- tei: decision of sales.rate unique -->\n" +
		"| quantity | answer |\n" +
		"| --- | --- |\n" +
		"| 0 ..< 4 | 1 |\n\n" +
		"<!-- tei: decision of sales.mid unique after sales.rate takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 10 |\n" +
		"| 0 .. | 2 .. | 20 |\n\n" +
		"<!-- tei: decision of sales.upper unique after sales.mid takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 15 | 100 |\n" +
		"| 0 .. | 15 .. | 200 |\n\n" +
		"<!-- tei: decision of sales.top unique after sales.upper takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 500 | 1000 |\n" +
		"| 0 .. | 500 .. | 2000 |\n\n" +
		"<!-- tei: decision of sales.apex unique after sales.top takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 5000 | 10000 |\n" +
		"| 0 .. | 5000 .. | 20000 |\n"
	path := filepath.Join(root, "semantic", "sales", "five-chain-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}
