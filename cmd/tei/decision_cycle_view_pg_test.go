package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Two ordered decisions that read each other's answers form a cycle: a is
// applied after b and reads its answer, while b is applied after a and reads
// its answer (§6, §91.2). No decision in a cycle can be decided from the tables
// alone, and validate says so with a DECISION_CYCLE warning.
//
// This test makes sure the real-database read keeps that agreement: both
// decisions are applied (the read found the rows and the tables), and both
// answer undecided for every row, naming the fed input as unread -- never an
// answer made up from the row's other values (§88, §92).
//
// A missing DSN skips the test. A skip is not a pass.
func TestOrderedDecisionInACycleIsUndecidedOnRealRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the cycle real PostgreSQL read was not run")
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
	writeCycleDecisionSources(t, workspaceRoot)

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
	// The cycle is a warning, not a failure: the Workspace validates, and the
	// read goes on (§91.2 measured the same agreement on a synthetic workspace).
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the cyclic decisions did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// Both cyclic decisions are applied -- the read found their tables and the
	// rows. What the cycle costs them is the answer, not the application.
	for _, operator := range []string{"sales.a", "sales.b"} {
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
	// Every line answers undecided for both, naming the fed input as unread.
	// The rows carry no band item at all here, so the read passes no placeholder:
	// the fed input is unread whichever way the cycle is cut.
	for _, key := range []string{"1", "2", "3"} {
		for _, operator := range []string{"sales.a", "sales.b"} {
			answer, held := report.Result.DecisionPerRow[key][operator]
			if !held {
				t.Fatalf("line %s has no answer from %s; decisions=%+v", key, operator, report.Result.DecisionPerRow)
				continue
			}
			if answer.Outcome != "undecided" {
				t.Fatalf("line %s, %s: outcome = %q, want undecided (a cycle cannot be decided)", key, operator, answer.Outcome)
			}
			var namesBand bool
			for _, unread := range answer.Unread {
				if unread == "band" {
					namesBand = true
				}
			}
			if !namesBand {
				t.Fatalf("line %s, %s: unread = %v, want it to name band", key, operator, answer.Unread)
			}
		}
	}
	// Neither cyclic decision is reported as not applied: the read applied them
	// and the cycle cost them the answer.
	for _, notApplied := range report.Result.DecisionNotApplied {
		if notApplied.Operator == "sales.a" || notApplied.Operator == "sales.b" {
			t.Fatalf("the cyclic decision %s was reported as not applied: %s", notApplied.Operator, notApplied.Reason)
		}
	}
}

// writeCycleDecisionSources adds two decisions that read each other's answers.
// The operators both take the fed input, as the tables must state what kind of
// value the fed input is.
func writeCycleDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# a and b read each other: a cycle\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator a:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator b:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n" +
		"```\n\n" +
		"<!-- tei: decision of sales.a unique after sales.b takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 10 |\n" +
		"| 0 .. | 2 .. | 20 |\n\n" +
		"<!-- tei: decision of sales.b unique after sales.a takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 100 |\n" +
		"| 0 .. | 2 .. | 200 |\n"
	path := filepath.Join(root, "semantic", "sales", "cycle-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}
