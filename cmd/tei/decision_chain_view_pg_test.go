package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A chain three deep, decided from its far end: final is applied after mid and
// reads band from it, mid is applied after rate and reads band from it, rate
// reads quantity alone (§93.2).
//
// Deciding final decides mid NESTED -- mid carries its own order, so its fed
// input is reset by its own statement before rate is consulted, and rate's
// answer feeds mid's input, whose answer feeds final's input. On real rows this
// is what the §93.2 fix made true; before it, a nested predecessor read the
// caller's record as written, and the placeholder the view passes for a fed
// input answered in the chain's middle (§93.1).
//
//	order 1001 lines: quantity 2 (line 1), 0 (line 2), 5 (line 3)
//
// rate answers band 1 for a quantity below 4, so lines 1 and 2 get band 1, mid
// turns band 1 into 10, and final turns band 10 into 100. Line 3 has quantity
// 5, which rate does not answer: its outcome is no-match, and the fed inputs
// of mid and final stay unread, so both answer undecided naming band. If the
// placeholder leaked, mid would answer 20 and final 200 on lines 1 and 2 --
// a different answer from a value no table says comes from the row.
//
// A missing DSN skips the test. A skip is not a pass.
func TestOrderedChainFeedsThroughItsOwnOrderOnRealRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the chain real PostgreSQL read was not run")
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
	writeChainDecisionSources(t, workspaceRoot)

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
		t.Fatalf("the Workspace with the chained decisions did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// All three decisions of the chain are applied.
	for _, operator := range []string{"sales.rate", "sales.mid", "sales.final"} {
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
	// Lines 1 and 2 feed through: rate 1 -> mid 10 -> final 100. A leaked
	// placeholder would make mid answer 20 and final 200.
	for _, key := range []string{"1", "2"} {
		rate := report.Result.DecisionPerRow[key]["sales.rate"]
		if rate.Outcome != "matched" || rate.Answer != "1" {
			t.Fatalf("line %s rate: outcome=%q answer=%q, want matched \"1\"", key, rate.Outcome, rate.Answer)
		}
		mid := report.Result.DecisionPerRow[key]["sales.mid"]
		if mid.Outcome != "matched" || mid.Answer != "10" {
			t.Fatalf("line %s mid: outcome=%q answer=%q, want matched \"10\" (rate 1 through mid's own order); \"20\" would mean the caller's placeholder leaked", key, mid.Outcome, mid.Answer)
		}
		final := report.Result.DecisionPerRow[key]["sales.final"]
		if final.Outcome != "matched" || final.Answer != "100" {
			t.Fatalf("line %s final: outcome=%q answer=%q, want matched \"100\" (mid 10 through final's own order); \"200\" would mean the leak reached the end", key, final.Outcome, final.Answer)
		}
	}
	// Line 3 has quantity 5, which rate does not answer: rate's outcome is
	// no-match (the value was read; no row applies), and the fed inputs of mid
	// and final stay unread, so both answer undecided naming band.
	line3 := report.Result.DecisionPerRow["3"]
	if line3["sales.rate"].Outcome != "no-match" {
		t.Fatalf("line 3 rate: outcome = %q, want no-match (quantity 5 is read but covered by no row)", line3["sales.rate"].Outcome)
	}
	for _, operator := range []string{"sales.mid", "sales.final"} {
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
		if notApplied.Operator == "sales.rate" || notApplied.Operator == "sales.mid" || notApplied.Operator == "sales.final" {
			t.Fatalf("the chained decision %s was reported as not applied: %s", notApplied.Operator, notApplied.Reason)
		}
	}
}

// writeChainDecisionSources adds the three decisions: rate answers band from
// the quantity, mid turns band into a rate through its own order, and final
// turns mid's answer into the final rate through its own order.
func writeChainDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# a chain three deep, decided from its far end\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator rate:\n" +
		"  takes quantity: number\n\n" +
		"operator mid:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator final:\n" +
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
		"<!-- tei: decision of sales.final unique after sales.mid takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 15 | 100 |\n" +
		"| 0 .. | 15 .. | 200 |\n"
	path := filepath.Join(root, "semantic", "sales", "chain-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}
