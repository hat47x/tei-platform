package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A chain four deep, decided from its far end: top is applied after upper, upper
// after mid, mid after rate, and rate reads quantity alone. This is one step
// deeper than §94's three-deep chain, and it tests two things at once:
//
// The closure collects predecessors at any depth, so deciding top decides the
// whole chain through nested calls, each by its own statement (§93.2, §94.2).
//
// A row whose quantity is SQL NULL keeps the whole chain undecided: rate reads
// the value and says it has none, and every fed input below stays unread --
// none of the later decisions answers from the placeholder the view passes for
// a fed input (§88, §92, §93.1).
//
//	order 1001 lines: quantity 2 (line 1), 0 (line 2), null (line 3)
//
// rate answers band 1 for a quantity below 4, so lines 1 and 2 feed through:
// rate 1 -> mid 10 -> upper 100 -> top 1000. If the placeholder leaked at any
// level, mid would answer 20 and upper 200 -- different answers, from values no
// table says come from the row.
//
// A missing DSN skips the test. A skip is not a pass.
func TestOrderedChainFourDeepFeedsThroughAndStaysUndecidedForANullRow(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the four-deep chain real PostgreSQL read was not run")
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
	writeFourChainDecisionSources(t, workspaceRoot)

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
	// The generated DDL declares quantity not null, because the Workspace
	// declares it required. A value can still be absent in a table the Workspace
	// did not generate, and that is the case the chain must answer from. The
	// disposable database is where that case is made (§92.2).
	if _, err := db.Exec("alter table public.order_lines alter column quantity drop not null"); err != nil {
		t.Fatalf("cannot allow a null quantity in the disposable database: %v", err)
	}
	if _, err := db.Exec("update public.order_lines set quantity = null where order_line_id = 3"); err != nil {
		t.Fatalf("cannot set quantity to null on line 3: %v", err)
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the four-deep chain did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// All four decisions of the chain are applied.
	for _, operator := range []string{"sales.rate", "sales.mid", "sales.upper", "sales.top"} {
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
	// Lines 1 and 2 feed through all four links. A leaked placeholder would make
	// mid answer 20 and upper 200.
	for _, key := range []string{"1", "2"} {
		want := map[string]string{
			"sales.rate":  "1",
			"sales.mid":   "10",
			"sales.upper": "100",
			"sales.top":   "1000",
		}
		for operator, answer := range want {
			got := report.Result.DecisionPerRow[key][operator]
			if got.Outcome != "matched" || got.Answer != answer {
				t.Fatalf("line %s %s: outcome=%q answer=%q, want matched %q; 20 or 200 would mean the caller's placeholder leaked", key, operator, got.Outcome, got.Answer, answer)
			}
		}
	}
	// Line 3 has no quantity: rate says the value is missing, and every fed
	// input below stays unread, so the whole chain stays undecided.
	line3 := report.Result.DecisionPerRow["3"]
	rate := line3["sales.rate"]
	if rate.Outcome != "undecided" {
		t.Fatalf("line 3 rate: outcome = %q, want undecided (a null quantity answers no row)", rate.Outcome)
	}
	var namesQuantity bool
	for _, missing := range rate.Missing {
		if missing == "quantity" {
			namesQuantity = true
		}
	}
	if !namesQuantity {
		t.Fatalf("line 3 rate: missing = %v, want it to name quantity", rate.Missing)
	}
	for _, operator := range []string{"sales.mid", "sales.upper", "sales.top"} {
		answer := line3[operator]
		if answer.Outcome != "undecided" {
			t.Fatalf("line 3 %s: outcome = %q, want undecided (rate did not answer, so band was never fed)", operator, answer.Outcome)
		}
		var namesBand bool
		for _, unread := range answer.Unread {
			if unread == "band" {
				namesBand = true
			}
		}
		if !namesBand {
			t.Fatalf("line 3 %s: unread = %v, want it to name band", operator, answer.Unread)
		}
	}
	// None of the chain's decisions is reported as not applied.
	for _, notApplied := range report.Result.DecisionNotApplied {
		if notApplied.Operator == "sales.rate" || notApplied.Operator == "sales.mid" || notApplied.Operator == "sales.upper" || notApplied.Operator == "sales.top" {
			t.Fatalf("the chained decision %s was reported as not applied: %s", notApplied.Operator, notApplied.Reason)
		}
	}
}

// writeFourChainDecisionSources adds the four decisions: rate answers band from
// the quantity, and each later decision turns the previous answer into the next
// input through its own order.
func writeFourChainDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# a chain four deep, decided from its far end\n\n" +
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
		"| 0 .. | 500 .. | 2000 |\n"
	path := filepath.Join(root, "semantic", "sales", "four-chain-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}
