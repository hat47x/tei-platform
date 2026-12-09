package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A chain whose middle is a ring: top is applied after mid, mid after ring_a,
// and ring_a and ring_b are applied after each other (§95.3). Deciding top has
// to collect the whole closure -- mid and both members of the ring, once each --
// and then decide down into the ring, where every decision waits on one that is
// already being decided, so the ring answers nothing and the chain above it
// stays undecided too.
//
// This is the first real-database shape that exercises the closure collector
// and the cycle detector together: the collector must stop the ring from
// re-entering itself, and the evaluator must keep every member of the ring from
// answering from the placeholder the view passes for a fed input.
//
// The independent decision rate reads quantity alone, so it still answers: the
// ring costs only the decisions inside and above it, not the whole read.
//
// A missing DSN skips the test. A skip is not a pass.
func TestOrderedRingInsideAChainIsUndecidedOnRealRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the ring-in-chain real PostgreSQL read was not run")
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
	writeRingChainDecisionSources(t, workspaceRoot)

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
	// The ring is a warning, not a failure: the Workspace validates, and the
	// read goes on (§91.2, §93.5).
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the ring in the chain did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// Every decision of the shape is applied: the ring, the chain above it, and
	// the independent one.
	for _, operator := range []string{"sales.rate", "sales.ring_a", "sales.ring_b", "sales.mid", "sales.top"} {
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
	// The independent decision still answers for the lines its rows cover: rate
	// answers band 1 for a quantity below 4, so lines 1 and 2 (quantities 2 and
	// 0) are matched. Line 3 has quantity 5, which rate's rows do not cover, so
	// rate's outcome there is no-match -- the value was read and no row applies
	// (§90). The ring costs only the decisions inside and above it; it does not
	// change what the independent decision says about a row.
	for _, key := range []string{"1", "2"} {
		rate := report.Result.DecisionPerRow[key]["sales.rate"]
		if rate.Outcome != "matched" || rate.Answer != "1" {
			t.Fatalf("line %s rate: outcome=%q answer=%q, want matched \"1\"", key, rate.Outcome, rate.Answer)
		}
	}
	line3Rate := report.Result.DecisionPerRow["3"]["sales.rate"]
	if line3Rate.Outcome != "no-match" {
		t.Fatalf("line 3 rate: outcome = %q, want no-match (quantity 5 is read but covered by no row)", line3Rate.Outcome)
	}
	// Every member of the ring and every decision above it stays undecided,
	// naming the fed input as unread. The caller's placeholder must not answer
	// at any level of the ring or the chain (§93.1). This holds on every line:
	// the ring never answers, so no row ever receives a fed band.
	for _, key := range []string{"1", "2", "3"} {
		for _, operator := range []string{"sales.ring_a", "sales.ring_b", "sales.mid", "sales.top"} {
			answer := report.Result.DecisionPerRow[key][operator]
			if answer.Outcome != "undecided" {
				t.Fatalf("line %s %s: outcome = %q, want undecided (a ring cannot be decided, and nothing above it can be decided from it)", key, operator, answer.Outcome)
			}
			var namesBand bool
			for _, unread := range answer.Unread {
				if unread == "band" {
					namesBand = true
				}
			}
			if !namesBand {
				t.Fatalf("line %s %s: unread = %v, want it to name band", key, operator, answer.Unread)
			}
		}
	}
	// None of the shape's decisions is reported as not applied.
	for _, notApplied := range report.Result.DecisionNotApplied {
		if notApplied.Operator == "sales.rate" || notApplied.Operator == "sales.ring_a" || notApplied.Operator == "sales.ring_b" || notApplied.Operator == "sales.mid" || notApplied.Operator == "sales.top" {
			t.Fatalf("the decision %s was reported as not applied: %s", notApplied.Operator, notApplied.Reason)
		}
	}
}

// writeRingChainDecisionSources adds the shape: an independent decision, a ring
// of two that read each other's answers, and a chain of two above the ring.
func writeRingChainDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# a chain whose middle is a ring\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator rate:\n" +
		"  takes quantity: number\n\n" +
		"operator ring_a:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator ring_b:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator mid:\n" +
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
		"<!-- tei: decision of sales.ring_a unique after sales.ring_b takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 10 |\n" +
		"| 0 .. | 2 .. | 20 |\n\n" +
		"<!-- tei: decision of sales.ring_b unique after sales.ring_a takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 100 |\n" +
		"| 0 .. | 2 .. | 200 |\n\n" +
		"<!-- tei: decision of sales.mid unique after sales.ring_a takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 15 | 30 |\n" +
		"| 0 .. | 15 .. | 40 |\n\n" +
		"<!-- tei: decision of sales.top unique after sales.mid takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 500 | 50 |\n" +
		"| 0 .. | 500 .. | 60 |\n"
	path := filepath.Join(root, "semantic", "sales", "ring-chain-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}
