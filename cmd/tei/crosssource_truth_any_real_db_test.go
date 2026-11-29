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

// `plan/NOW.md` road item 5's next product change is to carry the cross-source
// assignment to the types other than number. TestACrossSourceAssignmentIsReadByTheEvaluator
// shows it for a number, and TestATypedCrossSourceAssignmentIsReadByTheEvaluator
// shows it for `text` and `date`.
//
// This test asks the same question for the two kinds those tests do not cover:
//
//   - a `truth` input whose rule asks whether a boolean column holds true;
//   - an `any` input whose rule compares the row's own text column with a
//     constant, so the value arrives as a text and not as a number.
//
// The operator declarations sit in one document and the rules that name them in
// another, which is the shape that makes the assignment cross a source.
const crossSourceTruthAnyDatabase = "tei_destination_order_e2e"

const crossSourceTruthAnyOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.flag_holds:\n" +
	"  takes value: truth\n" +
	"\n" +
	"operator sales.code_equals_any:\n" +
	"  takes value: any\n" +
	"  takes other: any\n" +
	"```\n"

const crossSourceTruthAnyRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.flag_is_set:\n" +
	"  sales.order_line.flag_note is sales.flag_holds\n" +
	"\n" +
	"rule sales.order_line.code_is_a100_as_any:\n" +
	"  sales.order_line.item_code is sales.code_equals_any other: \"A-100\"\n" +
	"```\n"

// crossSourceTruthAnyWorkspace copies the reference Workspace, adds the boolean
// column the seeded table has, and writes the operator declaration and the
// rules into two different documents.
func crossSourceTruthAnyWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The attribute. `std.boolean` is the type the standard names for a truth.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute flagNote type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The Query has to return the column: without it the reader reports the
	// attribute as not read, which is a different state from a false truth.
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    flag_note\n")
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const mapping = "        column unit_price -> sales.order_line.unit_price\n"
	editedRealization := replaceOnce(t, string(realization), mapping,
		mapping+"        column flag_note -> sales.order_line.flag_note\n")
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(content, "languages:") {
		t.Fatal("the reference workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n" +
		"  - operator: sales.flag_holds\n    use: tei.truth.is-true\n" +
		"  - operator: sales.code_equals_any\n    use: tei.any.same-as\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-truth-any-operator.tei.md"),
		[]byte(crossSourceTruthAnyOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-truth-any-rules.tei.md"),
		[]byte(crossSourceTruthAnyRuleDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+
			"    uses validation sales.order_line.flag_is_set\n"+
			"    uses validation sales.order_line.code_is_a100_as_any\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A truth input and an `any` input, both assigned from the row's own columns and
// both declared in another document than the rules, are read by the evaluator
// and answered per row for rows PostgreSQL returned.
func TestATruthAndAnyCrossSourceAssignmentIsReadByTheEvaluator(t *testing.T) {
	const databaseName = crossSourceTruthAnyDatabase
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read not run")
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
		flag_note boolean not null
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, flag_note)
		values
			(1, 1001, 1, 'A-100', 2, 100, true),
			(2, 1001, 2, 'B-200', 0, 250, false),
			(3, 1001, 3, 'C-300', 5, 0,   true)
	`); err != nil {
		t.Fatalf("cannot seed the truth and text columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	for i, want := range []struct {
		code string
		flag bool
	}{
		{"A-100", true}, {"B-200", false}, {"C-300", true},
	} {
		var code string
		var flag bool
		if err := db.QueryRow(`select item_code, flag_note
			from public.order_lines where order_line_id = $1`, i+1).Scan(&code, &flag); err != nil {
			t.Fatal(err)
		}
		if code != want.code || flag != want.flag {
			t.Fatalf("row %d reads %q/%v, want %q/%v", i+1, code, flag, want.code, want.flag)
		}
	}

	root := crossSourceTruthAnyWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose rules name operators from another source did not validate: %s%s",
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
	if containsBytes([]byte(got.stdout), dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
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

	// The truth rule asks whether flag_note holds true, so the second row is the
	// counterexample. The `any` rule compares item_code with the text "A-100", so
	// only the first row holds the same text.
	for key, want := range map[string]map[string]string{
		"1": {"sales.order_line.flag_is_set": "satisfied", "sales.order_line.code_is_a100_as_any": "satisfied"},
		"2": {"sales.order_line.flag_is_set": "not-satisfied", "sales.order_line.code_is_a100_as_any": "not-satisfied"},
		"3": {"sales.order_line.flag_is_set": "satisfied", "sales.order_line.code_is_a100_as_any": "not-satisfied"},
	} {
		answers, present := report.Result.PerRow[key]
		if !present {
			t.Fatalf("row %s has no answers: %+v", key, report.Result.PerRow)
		}
		for ruleID, expected := range want {
			if answers[ruleID] != expected {
				t.Fatalf("row %s %s=%q, independently expected %q", key, ruleID, answers[ruleID], expected)
			}
		}
	}
}
