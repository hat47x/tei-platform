package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test reads the detail rows of a real, disposable PostgreSQL database
// through the product CLI and applies a decision that states an order: an
// earlier decision supplies one of its inputs (ﾂｧ78, ﾂｧ85).
//
// The expected answers are hand-written from the Seed and from the two tables,
// not copied from the CLI output.
//
//	order 1001 lines: quantity 2 (line 1), 0 (line 2), 5 (line 3)
//
// The earlier decision answers band 1 only for a quantity below 4, so lines 1
// and 2 (quantities 2 and 0) get band 1 and the later decision answers 10 for
// them. Line 3 has quantity 5, which the earlier decision does not answer: the
// fed input stays unread and the later decision is undecided rather than being
// answered from anything.
//
// A missing DSN skips the test. A skip is not a pass, and the workflow that
// registers this test rejects a skip that names the DSN.
func TestOrderedDecisionIsAppliedToSerializedRows(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the ordered decision real PostgreSQL read was not run")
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

	// The Workspace is the reference one, copied so the ordered decisions can be
	// added beside its declarations without changing the shipped Workspace.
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
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the ordered decisions did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	// The later decision is applied with its predecessor, so it is listed as
	// applied rather than as not applied.
	var ordered bool
	for _, table := range report.Result.DecisionTables {
		if table.Operator == "sales.final_rate" {
			ordered = true
		}
	}
	if !ordered {
		t.Fatalf("the ordered decision was not applied: tables=%+v notApplied=%+v",
			report.Result.DecisionTables, report.Result.DecisionNotApplied)
	}
	// Lines 1 and 2 answer 10: the earlier decision answers band 1 for a
	// quantity below 4, and band 1 answers 10.
	for _, key := range []string{"1", "2"} {
		answer, held := report.Result.DecisionPerRow[key]["sales.final_rate"]
		if !held {
			t.Fatalf("line %s has no answer from the ordered decision; decisions=%+v", key, report.Result.DecisionPerRow)
			continue
		}
		if answer.Outcome != "matched" {
			t.Fatalf("line %s: outcome = %q, want matched", key, answer.Outcome)
		}
		if answer.Answer != "10" {
			t.Fatalf("line %s: answer = %q, want \"10\"", key, answer.Answer)
		}
	}
	// Line 3 has quantity 5, which the earlier decision does not answer. The fed
	// input stays unread, so the later decision is undecided and says which
	// input it lacked (§89.5).
	answer, held := report.Result.DecisionPerRow["3"]["sales.final_rate"]
	if !held {
		t.Fatalf("line 3 has no answer from the ordered decision; decisions=%+v", report.Result.DecisionPerRow)
	}
	if answer.Outcome != "undecided" {
		t.Fatalf("line 3: outcome = %q, want undecided (the earlier decision does not answer quantity 5)", answer.Outcome)
	}
	var namesBand bool
	for _, unread := range answer.Unread {
		if unread == "band" {
			namesBand = true
		}
	}
	if !namesBand {
		t.Fatalf("line 3: unread = %v, want it to name band", answer.Unread)
	}
	// The ordered table states an input fed by the earlier decision, so it must
	// not appear as a table the read could not apply.
	for _, notApplied := range report.Result.DecisionNotApplied {
		if notApplied.Operator == "sales.final_rate" {
			t.Fatalf("the ordered decision was reported as not applied: %s", notApplied.Reason)
		}
	}

	// has_quantity is no column of the rows: the tables derive it from the rule
	// "quantity is above zero" (#8141). Quantity 2 and 5 derive true, 0 derives
	// false. Line 3 has no band, so only the second table stays undecided there.
	for _, want := range []struct{ line, operator, outcome, answer, derived string }{
		{"1", "sales.line_charge", "matched", `"charge"`, "true"},
		{"2", "sales.line_charge", "matched", `"free"`, "false"},
		{"3", "sales.line_charge", "matched", `"charge"`, "true"},
		{"1", "sales.band_charge", "matched", `"band-charge"`, "true"},
		{"2", "sales.band_charge", "matched", `"band-free"`, "false"},
		{"3", "sales.band_charge", "undecided", "", "true"},
	} {
		got := report.Result.DecisionPerRow[want.line][want.operator]
		if got.Outcome != want.outcome || got.Answer != want.answer {
			t.Errorf("line %s %s = %s %s, want %s %s", want.line, want.operator, got.Outcome, got.Answer, want.outcome, want.answer)
		}
		if len(got.Derived) != 1 || got.Derived[0].Input != "has_quantity" || got.Derived[0].Value != want.derived {
			t.Errorf("line %s %s: derived = %+v, want has_quantity %s", want.line, want.operator, got.Derived, want.derived)
		}
	}
	// The rows carry quantity. An earlier decision supplies band, so no item does.
	stated := map[string]int{}
	for _, table := range report.Result.DecisionTables {
		for _, input := range table.Inputs {
			stated[fmt.Sprintf("%s %s=%s", table.Operator, input.Name, input.Item)]++
		}
	}
	for _, want := range []string{
		"sales.quantity_band quantity=sales.order_line.quantity",
		"sales.final_rate quantity=sales.order_line.quantity",
		"sales.final_rate band=",
		"sales.band_charge band=",
	} {
		if stated[want] != 1 {
			t.Errorf("the read states %q %d times, want once: %v", want, stated[want], stated)
		}
	}
	for _, table := range report.Result.DecisionTables {
		if table.Operator != "sales.line_charge" {
			continue
		}
		if len(table.Inputs) != 1 || table.Inputs[0].Item != "" || len(table.Inputs[0].DerivedFrom) != 1 ||
			table.Inputs[0].DerivedFrom[0] != "sales.order_line.quantity_positive" {
			t.Errorf("sales.line_charge does not state the rule its input came from: %+v", table.Inputs)
		}
	}

	// A SQL NULL quantity is a different reason from an uncovered one, and both
	// decisions state their own: the earlier decision reads the value and says it
	// has none, while the later decision says the fed input was not read (§90.4).
	// The two are told apart by the words, not by the reader guessing.
	//
	// The generated DDL declares quantity not null, because the Workspace
	// declares it required. The value can still be absent in a table the
	// Workspace did not generate: the nullable case is what the decisions must
	// answer from. The disposable database is where that case is made.
	if _, err := db.Exec("alter table public.order_lines alter column quantity drop not null"); err != nil {
		t.Fatalf("cannot allow a null quantity in the disposable database: %v", err)
	}
	if _, err := db.Exec("update public.order_lines set quantity = null where order_line_id = 3"); err != nil {
		t.Fatalf("cannot set quantity to null on line 3: %v", err)
	}
	nullReport := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	earlier := nullReport.Result.DecisionPerRow["3"]["sales.quantity_band"]
	if earlier.Outcome != "undecided" {
		t.Fatalf("line 3 earlier decision: outcome = %q, want undecided for a null quantity", earlier.Outcome)
	}
	var namesQuantity bool
	for _, missing := range earlier.Missing {
		if missing == "quantity" {
			namesQuantity = true
		}
	}
	if !namesQuantity {
		t.Fatalf("line 3 earlier decision: missing = %v, want it to name quantity", earlier.Missing)
	}
	nullLater := nullReport.Result.DecisionPerRow["3"]["sales.final_rate"]
	if nullLater.Outcome != "undecided" {
		t.Fatalf("line 3 later decision: outcome = %q, want undecided", nullLater.Outcome)
	}
	var namesBandWhenNull bool
	for _, unread := range nullLater.Unread {
		if unread == "band" {
			namesBandWhenNull = true
		}
	}
	if !namesBandWhenNull {
		t.Fatalf("line 3 later decision: unread = %v, want it to name band", nullLater.Unread)
	}
	// No quantity is neither above zero nor not: the derived input stays open and
	// names the rule, instead of answering "free".
	nullCharge := nullReport.Result.DecisionPerRow["3"]["sales.line_charge"]
	if nullCharge.Outcome != "undecided" || len(nullCharge.Derived) != 1 ||
		!strings.Contains(nullCharge.Derived[0].Undecided, "sales.order_line.quantity_positive") {
		t.Fatalf("line 3 derived decision = %+v, want undecided by sales.order_line.quantity_positive", nullCharge)
	}
}

// writeOrderedDecisionSources adds the two decisions to the copied Workspace:
// an earlier one that answers a band from the quantity, and a later one that is
// applied after it and reads its answer as the band input.
func writeOrderedDecisionSources(t *testing.T, root string) {
	t.Helper()
	document := "# quantity band, and the rate that reads it\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.quantity_band:\n" +
		"  takes quantity: number\n\n" +
		"operator sales.final_rate:\n" +
		"  takes quantity: number\n" +
		"  takes band: number\n\n" +
		"operator sales.line_charge:\n" +
		"  takes has_quantity: truth\n\n" +
		"operator sales.band_charge:\n" +
		"  takes band: number\n" +
		"  takes has_quantity: truth\n" +
		"```\n\n" +
		"<!-- tei: decision of sales.quantity_band unique -->\n" +
		"| quantity | answer |\n" +
		"| --- | --- |\n" +
		"| 0 ..< 4 | 1 |\n\n" +
		"<!-- tei: decision of sales.final_rate unique after sales.quantity_band takes band -->\n" +
		"| quantity | band | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 .. | 0 ..< 2 | 10 |\n" +
		"| 0 .. | 2 .. | 20 |\n\n" +
		"<!-- tei: decision of sales.line_charge unique derives has_quantity from sales.order_line.quantity_positive -->\n" +
		"| has_quantity | answer |\n" +
		"| --- | --- |\n" +
		"| true | \"charge\" |\n" +
		"| false | \"free\" |\n\n" +
		"<!-- tei: decision of sales.band_charge unique after sales.quantity_band takes band derives has_quantity from sales.order_line.quantity_positive -->\n" +
		"| band | has_quantity | answer |\n" +
		"| --- | --- | --- |\n" +
		"| 0 ..< 2 | true | \"band-charge\" |\n" +
		"| 0 ..< 2 | false | \"band-free\" |\n"
	path := filepath.Join(root, "semantic", "sales", "ordered-decisions.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), "tei.authoring/v1") {
		t.Fatalf("the copied Workspace does not select the authoring language that reads the tables")
	}
}
