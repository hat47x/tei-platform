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

// `plan/NOW.md` road item 5's next product change is to read the carried
// assignment through `validationeval.Decide` and answer it for rows PostgreSQL
// returned. The carried assignment is shown by
// TestACrossSourceAssignmentIsReadByTheEvaluator for numeric inputs.
//
// This test asks the same question for the other two kinds a typed
// implementation decides:
//
//   - a `text` input whose rule compares the row's own column with a constant;
//   - a `date` input that reads a column the Query returns.
//
// The operator is declared in one document and the rules in another, so the only
// way an answer can be produced is the assignment that crossed the source
// boundary.
//
// The expectations are written from the seed and the contract, not read back
// from the run:
//
//	order 1001: item_code A-100, B-200, C-300
//	            shipped_on 2026-03-31, 2026-04-01, 2026-03-01
//
// The text rule compares each row's item_code with "A-100", so only the first
// row is satisfied. The date rule asks whether shipped_on is not before
// 2026-04-01, so the first and third rows are before it and are not satisfied
// while the second is on it and is satisfied.
const crossSourceTypedDatabase = "tei_destination_order_e2e"

const crossSourceTypedOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.code_equals:\n" +
	"  takes value: text\n" +
	"  takes other: text\n" +
	"\n" +
	"operator sales.not_before_april:\n" +
	"  takes value: date\n" +
	"  takes deadline: date\n" +
	"```\n"

const crossSourceTypedRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.code_is_a100:\n" +
	"  sales.order_line.item_code is sales.code_equals other: \"A-100\"\n" +
	"\n" +
	"rule sales.order_line.shipped_not_before_april:\n" +
	"  sales.order_line.shipped_on is sales.not_before_april deadline: 2026-04-01\n" +
	"```\n"

// crossSourceTypedWorkspace copies the reference Workspace, adds the `date`
// columns the seeded table has, and writes the operator declaration and the
// rules into two different documents.
func crossSourceTypedWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The two days the seed holds, declared as calendar days.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute shippedOn type std.date\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The Query has to return both columns: without them the reader would report
	// the attributes as not read, which is a different state from "no value".
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    shipped_on\n")
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}
	// The mapping, so the columns reach the attributes.
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const mapping = "        column unit_price -> sales.order_line.unit_price\n"
	editedRealization := replaceOnce(t, string(realization), mapping,
		mapping+"        column shipped_on -> sales.order_line.shipped_on\n")
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLinePersistenceColumns(t, root,
		[2]string{"shipped_on", "sales.order_line.shipped_on"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(content, "languages:") {
		t.Fatal("the reference Workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n" +
		"  - operator: sales.code_equals\n    use: tei.text.same-as\n" +
		"  - operator: sales.not_before_april\n    use: tei.day.not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-typed-operator.tei.md"),
		[]byte(crossSourceTypedOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-typed-rules.tei.md"),
		[]byte(crossSourceTypedRuleDocument), 0o644); err != nil {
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
			"    uses validation sales.order_line.code_is_a100\n"+
			"    uses validation sales.order_line.shipped_not_before_april\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A text input and a date input, both assigned from the row's own columns and
// both declared in another document than the rules, are read by the evaluator
// and answered per row for rows PostgreSQL returned.
func TestATypedCrossSourceAssignmentIsReadByTheEvaluator(t *testing.T) {
	const databaseName = crossSourceTypedDatabase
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
		shipped_on date not null
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0,   '2026-03-01')
	`); err != nil {
		t.Fatalf("cannot seed the typed columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	codes := []string{"A-100", "B-200", "C-300"}
	for i, want := range codes {
		var code, shippedOn string
		if err := db.QueryRow(`select item_code, to_char(shipped_on, 'YYYY-MM-DD')
			from public.order_lines where order_line_id = $1`, i+1).Scan(&code, &shippedOn); err != nil {
			t.Fatal(err)
		}
		if code != want {
			t.Fatalf("row %d item_code=%q, want %q", i+1, code, want)
		}
		wantDay := []string{"2026-03-31", "2026-04-01", "2026-03-01"}[i]
		if shippedOn != wantDay {
			t.Fatalf("row %d shipped_on=%q, want %q", i+1, shippedOn, wantDay)
		}
	}

	root := crossSourceTypedWorkspace(t)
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

	// The text rule compares each row's item_code with the constant "A-100";
	// the date rule asks whether shipped_on is not before 2026-04-01, so rows
	// dated 2026-03-31 and 2026-03-01 are before it and are not satisfied.
	for key, want := range map[string]map[string]string{
		"1": {"sales.order_line.code_is_a100": "satisfied", "sales.order_line.shipped_not_before_april": "not-satisfied"},
		"2": {"sales.order_line.code_is_a100": "not-satisfied", "sales.order_line.shipped_not_before_april": "satisfied"},
		"3": {"sales.order_line.code_is_a100": "not-satisfied", "sales.order_line.shipped_not_before_april": "not-satisfied"},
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
