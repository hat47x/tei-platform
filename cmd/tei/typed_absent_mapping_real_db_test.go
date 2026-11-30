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

// `plan/NOW.md` road item 5's next product change is to decide a rule whose
// typed input states an `absent as <name>` mapping on real PostgreSQL rows.
// #6230 gave the evaluator the typed absence reader (one record) and #6236 gave
// it the row-scoped form; the shipped `tei.day.not-before` reads `open`. The
// remaining check is that a row whose column is NULL is answered from the mapped
// day on rows PostgreSQL returned, not left undecided.
//
// The operator is declared in one document and the rule in another, so the only
// way an answer can be produced is the assignment that crossed the source
// boundary.
//
// The expectations are written from the seed and the contract, not read back
// from the run:
//
//	order 1001: shipped_on 2026-03-31, 2026-04-01, NULL
//
// The rule is "shipped_on is not before its deadline_on or, when the deadline
// holds no day, `open` (no deadline at all)". Row 1 shipped before its deadline
// and is not satisfied; row 2 shipped on its deadline and is satisfied; row 3
// holds no deadline, so it is satisfied rather than undecided.
const typedAbsentDatabase = "tei_destination_order_e2e"

const typedAbsentOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.not_before_april:\n" +
	"  takes value: date\n" +
	"  takes deadline: date absent as open\n" +
	"```\n"

const typedAbsentRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.shipped_not_before_april:\n" +
	"  sales.order_line.shipped_on is sales.not_before_april deadline: sales.order_line.deadline_on or open\n" +
	"```\n"

// typedAbsentWorkspace copies the reference Workspace, adds the `date` column the
// seeded table has, and writes the operator declaration and the rule into two
// different documents.
func typedAbsentWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The deadline is this test's own attribute: the reference Workspace
	// declares a calendar day but not a second one for the deadline.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute deadlineOn type std.date\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// this rule reads (`sales.order_line.shippedOn`), so this copy needs none.
	// The Query and the persistence mapping below are this test's own: the
	// reference Query does not return it and the mapping does not store it.
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    shipped_on,\n    deadline_on\n")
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
		mapping+
			"        column shipped_on -> sales.order_line.shipped_on\n"+
			"        column deadline_on -> sales.order_line.deadline_on\n")
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLinePersistenceColumns(t, root,
		[2]string{"shipped_on", "sales.order_line.shipped_on"},
		[2]string{"deadline_on", "sales.order_line.deadline_on"},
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
		"  - operator: sales.not_before_april\n    use: tei.day.not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-typed-absent-operator.tei.md"),
		[]byte(typedAbsentOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-typed-absent-rule.tei.md"),
		[]byte(typedAbsentRuleDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order_line.shipped_not_before_april\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A rule that reads a nullable `date` column and states `absent as open` decides
// the row that holds no day from the mapped day on rows PostgreSQL returned.
func TestATypedAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	const databaseName = typedAbsentDatabase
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
		shipped_on date not null,
		deadline_on date
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on, deadline_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31', '2026-04-01'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01', '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0,   '2026-03-01', NULL)
	`); err != nil {
		t.Fatalf("cannot seed the nullable day column: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	wantDays := []struct {
		orderLine int
		day       *string
	}{
		{1, strPtr("2026-04-01")},
		{2, strPtr("2026-04-01")},
		{3, nil},
	}
	for _, want := range wantDays {
		var day sql.NullString
		if err := db.QueryRow(`select to_char(deadline_on, 'YYYY-MM-DD') from public.order_lines
			where order_line_id = $1`, want.orderLine).Scan(&day); err != nil {
			t.Fatal(err)
		}
		if want.day == nil {
			if day.Valid {
				t.Fatalf("row %d holds the deadline %q; this test needs a row with no deadline", want.orderLine, day.String)
			}
			continue
		}
		if !day.Valid || day.String != *want.day {
			t.Fatalf("row %d deadline_on=%v, want %q", want.orderLine, day, *want.day)
		}
	}

	root := typedAbsentWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose rule states a typed absence mapping did not validate: %s%s",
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
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string                       `json:"coverage"`
			PerRow   map[string]map[string]string `json:"perRow"`
			// PerRowUndecided names the rows the rule could not decide; a row
			// read under the mapping must not appear here.
			PerRowUndecided map[string]map[string]string `json:"perRowUndecided"`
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

	// Row 1 shipped on 2026-03-31, before its 2026-04-01 deadline, so it is not
	// satisfied. Row 2 shipped on the deadline itself, so it is satisfied. Row 3
	// holds no deadline, which the rule reads as `open`: no deadline to miss, so
	// it is satisfied rather than undecided.
	for key, want := range map[string]string{
		"1": "not-satisfied",
		"2": "satisfied",
		"3": "satisfied",
	} {
		answer, present := report.Result.PerRow[key]["sales.order_line.shipped_not_before_april"]
		if !present {
			t.Fatalf("row %s carries no answer for the rule: %+v", key, report.Result.PerRow)
		}
		if answer != want {
			t.Fatalf("row %s: shipped_not_before_april=%q, independently expected %q", key, answer, want)
		}
		if undecided, present := report.Result.PerRowUndecided[key]; present {
			t.Fatalf("row %s was left undecided (%v); the absence was read under `open`", key, undecided)
		}
	}
}

func strPtr(s string) *string { return &s }
