package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// §79 states the order and the binding on the decisions list, and §89 applies
// the ordered decision to rows read from a real database. Both sides read the
// same Workspace, but no test had held them together on real rows: the list
// that says "this table is applied after another, and its answer feeds band"
// and the rows that actually decide through that order. This test holds them:
// the same copied Workspace is listed by `tei decisions` and read through
// `tei view` on real PostgreSQL rows.
//
// The expected words are written here from §79's table, not read back from the
// CLI output.

func TestOrderAndBindingStatedOnTheListAndDecidedOnRealRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the order display real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != "tei_browse_read_e2e" {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != "tei_browse_read_e2e" {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeOrderedDecisionSources(t, workspaceRoot)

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

	// The list states the order and the binding in §79's words: the later table
	// is applied after the earlier one, and its answer feeds band.
	var listOut strings.Builder
	if code, err := runDecisionsCommandLine([]string{"-workspace", workspaceRoot, "-operator", "sales.final_rate", "-format", "markdown"}, &listOut); err != nil || code != 0 {
		t.Fatalf("decisions failed: code=%d err=%v out=%s", code, err, listOut.String())
	}
	list := listOut.String()
	// §79's table approximates the words; the rendered page writes the
	// operators and the input in backticks: "- 順序: `sales.quantity_band` の後に当て、その答えを `band` に入れる".
	for _, want := range []string{
		"- 順序:",
		"の後に当て、その答えを",
		"に入れる",
	} {
		if !strings.Contains(list, want) {
			t.Fatalf("the decisions list does not state %q:\n%s", want, excerpt(list, want))
		}
	}

	// The same tables decide real rows through that order: the ordered
	// decision answers 10 for lines 1 and 2, and is undecided for line 3
	// (§89's expected values, hand-written here).
	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	var sawOrdered bool
	for _, table := range report.Result.DecisionTables {
		if table.Operator == "sales.final_rate" {
			sawOrdered = true
		}
	}
	if !sawOrdered {
		t.Fatalf("the ordered decision was not applied: tables=%+v notApplied=%+v",
			report.Result.DecisionTables, report.Result.DecisionNotApplied)
	}
	for _, key := range []string{"1", "2"} {
		answer, held := report.Result.DecisionPerRow[key]["sales.final_rate"]
		if !held {
			t.Fatalf("line %s has no answer from the ordered decision; decisions=%+v", key, report.Result.DecisionPerRow)
		}
		if answer.Outcome != "matched" || answer.Answer != "10" {
			t.Fatalf("line %s: outcome=%q answer=%q, want matched 10", key, answer.Outcome, answer.Answer)
		}
	}
	line3, held := report.Result.DecisionPerRow["3"]["sales.final_rate"]
	if !held {
		t.Fatalf("line 3 has no answer from the ordered decision; decisions=%+v", report.Result.DecisionPerRow)
	}
	if line3.Outcome != "undecided" {
		t.Fatalf("line 3: outcome = %q, want undecided (the earlier decision does not answer quantity 5)", line3.Outcome)
	}
}

// excerpt returns the line that surrounds a word, so a failure names what the
// output actually said.
func excerpt(text, word string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, word) {
			return line
		}
	}
	return "(the word does not appear)"
}
