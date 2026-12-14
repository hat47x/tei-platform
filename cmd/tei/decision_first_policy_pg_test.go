package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Two claims the design record still carries about real PostgreSQL rows, both
// in this test's lane (decision tables authored in the TEI DSL):
//
//   - §77.4: the real-PostgreSQL decision tests so far ran `unique` tables
//     only. A `first` table must answer its earliest matching row on real rows
//     and report every matching row in `rows`.
//   - §84.5: the `decisionNotApplied[]` column has not been seen on rows read
//     from a real database. A table whose input the rows do not carry must be
//     reported as not applied with the reason that names the input, while the
//     other decisions still apply.
//
// The expected values are written here from the tables and the seed, not read
// back from the CLI output.
//
// The seed's order 1001 carries three lines: quantity 2, 0 and 5. The first
// table below has overlapping rows on purpose: `0 ..` and `0 ..< 5` both match
// a quantity below 5.

func writeFirstPolicyAndNotAppliedSources(t *testing.T, root string) {
	t.Helper()
	document := "# size class by first, and a discount class the rows cannot answer\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.size_class:\n" +
		"  takes quantity: number\n\n" +
		"operator sales.discount_class:\n" +
		"  takes region: text\n" +
		"```\n\n" +
		"<!-- tei: decision of sales.size_class first -->\n" +
		"| quantity | answer |\n" +
		"| --- | --- |\n" +
		"| 0 .. | big |\n" +
		"| 0 ..< 5 | small |\n\n" +
		"<!-- tei: decision of sales.discount_class unique -->\n" +
		"| region | answer |\n" +
		"| --- | --- |\n" +
		"| \"north\" | 5 |\n" +
		"| \"south\" | 10 |\n"
	path := filepath.Join(root, "semantic", "sales", "first-policy.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFirstPolicyAnswersItsEarliestRowOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the first-policy real PostgreSQL read was not run")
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
	writeFirstPolicyAndNotAppliedSources(t, workspaceRoot)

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
		t.Fatalf("the Workspace with the first table did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// The table is applied, with its policy carried through to the report.
	var sawFirst bool
	for _, table := range report.Result.DecisionTables {
		if table.Operator == "sales.size_class" {
			if table.HitPolicy != "first" {
				t.Fatalf("size_class hitPolicy = %q, want first", table.HitPolicy)
			}
			sawFirst = true
		}
	}
	if !sawFirst {
		t.Fatalf("the first table was not applied: tables=%+v notApplied=%+v",
			report.Result.DecisionTables, report.Result.DecisionNotApplied)
	}
	// quantity 2 and 0 are matched by both rows (`0 ..` and `0 ..< 5`), so the
	// earliest row (1) answers and both rows are reported. quantity 5 is
	// matched by row 1 only.
	for _, key := range []string{"1", "2"} {
		answer, held := report.Result.DecisionPerRow[key]["sales.size_class"]
		if !held {
			t.Fatalf("line %s has no answer from the first table; decisions=%+v", key, report.Result.DecisionPerRow)
		}
		if answer.Outcome != "matched" {
			t.Fatalf("line %s: outcome = %q, want matched", key, answer.Outcome)
		}
		if answer.Answer != "big" {
			t.Fatalf("line %s: answer = %q, want \"big\" (row 1 answers first)", key, answer.Answer)
		}
		if answer.Row != 1 {
			t.Fatalf("line %s: row = %d, want 1 (the earliest matching row)", key, answer.Row)
		}
		if len(answer.Rows) != 2 {
			t.Fatalf("line %s: rows = %v, want both matching rows [1 2] reported", key, answer.Rows)
		}
	}
	answer, held := report.Result.DecisionPerRow["3"]["sales.size_class"]
	if !held {
		t.Fatalf("line 3 has no answer from the first table; decisions=%+v", report.Result.DecisionPerRow)
	}
	if answer.Outcome != "matched" || answer.Answer != "big" || answer.Row != 1 {
		t.Fatalf("line 3: outcome=%q answer=%q row=%d, want matched big 1", answer.Outcome, answer.Answer, answer.Row)
	}
	if len(answer.Rows) != 1 {
		t.Fatalf("line 3: rows = %v, want only the one matching row [1]", answer.Rows)
	}
}

func TestNotAppliedDecisionIsReportedOnRealPostgresRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the not-applied real PostgreSQL read was not run")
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
	writeFirstPolicyAndNotAppliedSources(t, workspaceRoot)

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

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// The rows of order_line do not carry the input region, so the discount
	// table is reported as not applied, naming the input and saying the rows do
	// not carry it (§84). The words are the §84 expected ones, hand-written
	// here.
	var notApplied *struct {
		Operator string `json:"operator"`
		File     string `json:"file"`
		Input    string `json:"input"`
		Reason   string `json:"reason"`
	}
	for i := range report.Result.DecisionNotApplied {
		if report.Result.DecisionNotApplied[i].Operator == "sales.discount_class" {
			notApplied = &report.Result.DecisionNotApplied[i]
		}
	}
	if notApplied == nil {
		t.Fatalf("the discount table was not reported as not applied: notApplied=%+v", report.Result.DecisionNotApplied)
	}
	if notApplied.Input != "region" {
		t.Fatalf("notApplied input = %q, want region", notApplied.Input)
	}
	for _, want := range []string{"region", "do not carry the input"} {
		if !strings.Contains(notApplied.Reason, want) {
			t.Fatalf("notApplied reason does not state %q: %s", want, notApplied.Reason)
		}
	}
	// The reason is the "rows do not carry" one, not the "fed by an earlier
	// decision" one (§84: the two reasons must not be confused).
	if strings.Contains(notApplied.Reason, "fed by the earlier decision") {
		t.Fatalf("notApplied reason names an earlier decision, want the rows-do-not-carry one: %s", notApplied.Reason)
	}
	// The read continues: the ordered and first tables are still applied to the
	// same rows.
	if _, held := report.Result.DecisionPerRow["1"]["sales.final_rate"]; !held {
		t.Fatalf("the ordered decision was not applied although the rows were read: decisions=%+v", report.Result.DecisionPerRow)
	}
	if _, held := report.Result.DecisionPerRow["1"]["sales.size_class"]; !held {
		t.Fatalf("the first decision was not applied although the rows were read: decisions=%+v", report.Result.DecisionPerRow)
	}
}

// The reason is read by its words, not their position, so the assertions above
// use strings.Contains directly.
