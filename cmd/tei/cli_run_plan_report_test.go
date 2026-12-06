package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/execution"
	"tei/internal/semantic"
)

// The report body is derived from the same results as the JSON counts, never
// from a second read: two reads could disagree, one read rendered two ways
// cannot. These tests fix both halves: absent without a database, present and
// consistent with the counts when one is given.
func TestRunPlanOutputReportIsAbsentWithoutADSN(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	result := envelope["result"].(map[string]any)
	if _, present := result["outputReport"]; present {
		t.Fatal("outputReport appeared without -output-dsn; the preflight rendered business data it did not declare")
	}
}

// TestRunPlanOutputReportAndRowsTravelTogether pins the invariant the field
// comments promise: one is present exactly when the other is. A report without
// counts, or counts without a report, would mean the two were produced at
// different times.
//
// The success half of the invariant needs a database that answers the count, so
// it is fixed in the real-PostgreSQL test below
// (TestRunPlanOutputReportCarriesTheCountTheDatabaseHas). This test fixes the
// failure half, which needs no database: an unreadable database must not leave
// one field without the other.
func TestRunPlanOutputReportAndRowsTravelTogether(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	// An unreachable DSN fails before either field is set, which is the
	// failure half of "together": neither appears on a failed count.
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		OutputDSN:    "postgres://[EMAIL_2]:5432/none?sslmode=disable&connect_timeout=1",
	})
	if code == 0 {
		t.Fatalf("an unreachable -output-dsn was accepted: %v", envelope)
	}
	// The failure is an envelope error, so there is no result to carry either
	// field: the invariant holds by construction.
	if _, hasResult := envelope["result"]; hasResult {
		t.Fatal("a failed -output-dsn still produced a result")
	}
}

// TestRunPlanOutputReportFieldIsAnnouncedInTheContract keeps the field visible
// to a caller that reads the CLI JSON contract rather than the code.
func TestRunPlanOutputReportFieldIsAnnouncedInTheContract(t *testing.T) {
	rows := contractDocTableRows(t)
	row, ok := rows["run-plan"]
	if !ok {
		t.Fatal("run-plan has no row in the CLI JSON contract table")
	}
	if row != "tei.cli.run-plan/v0" {
		t.Fatalf("run-plan schema=%q", row)
	}
	// The contract table is prose, so read the document text and require both
	// field names: a caller planning from the document must learn they exist.
	body, err := os.ReadFile(filepath.Join("..", "..", "plan", "design", "CLI_JSON_OUTPUT_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"outputRows", "outputReport"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the CLI JSON contract does not mention %q", want)
		}
	}
}

// TestRunPlanOutputReportIsRenderedFromTheResults fixes the claim the field
// comment makes: the report body is the results rendered, not a constant and
// not a second read.
//
// The rendering is a pure function of the results, so it is fixed here without
// a database: the counts that reach it are the ones the JSON carries, and the
// rows it prints are those counts.
func TestRunPlanOutputReportIsRenderedFromTheResults(t *testing.T) {
	plan := semantic.RunPlan{ID: "monthly_close"}
	results := []execution.OutputResult{
		{Data: "sales.order_lines", Rows: 3},
		{Data: "sales.order_summary", Rows: 0},
		{Data: "sales.broken_output", Err: "read failed"},
	}
	report := execution.RenderOutputs(plan, results)

	// The plan is named, so a reader knows which declaration this body is.
	if !strings.Contains(report, "monthly_close") {
		t.Errorf("the report does not name the plan: %q", report)
	}
	// Every result is present, with the count it carries.
	for _, want := range []string{"sales.order_lines", "3", "sales.order_summary", "0", "sales.broken_output", "read failed"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report does not carry %q: %q", want, report)
		}
	}
	// A count that is not in the results must not appear: the report is not a
	// separate account of the outputs.
	if strings.Contains(report, "42") {
		t.Errorf("the report carries a count that is not in the results: %q", report)
	}
}

// TestRunPlanOutputReportOfNoDeclaredOutputs says what an empty result set
// means, so a reader does not read an empty table as "nothing was declared".
func TestRunPlanOutputReportOfNoDeclaredOutputs(t *testing.T) {
	report := execution.RenderOutputs(semantic.RunPlan{ID: "monthly_close"}, nil)
	if !strings.Contains(report, "monthly_close") {
		t.Errorf("the report does not name the plan: %q", report)
	}
	if !strings.Contains(report, "出力の宣言はありません") {
		t.Errorf("an empty result set does not say what it means: %q", report)
	}
}

// TestRunPlanOutputReportCountsTheTableTheWorkspaceMaps is the reader-level
// check of the same fact, without the command: the count comes from the table
// the Workspace's persistence mapping names, not from a table of the same name
// chosen elsewhere.
func TestRunPlanOutputReportCountsTheTableTheWorkspaceMaps(t *testing.T) {
	rows, err := execution.MappedRowReader{
		Mappings: []persistence.Mapping{{
			ID:           "sales_core.order",
			SemanticData: "sales.order",
			Table:        "public.run_plan_report_orders",
		}},
		Count: func(_ context.Context, table string) (int, error) {
			if table != "public.run_plan_report_orders" {
				t.Errorf("the counter was asked for %q, not the mapped table", table)
			}
			return 7, nil
		},
	}.ReadRows(context.Background(), "sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if rows != 7 {
		t.Fatalf("rows=%d, want 7", rows)
	}
}

// TestRunPlanOutputReportCarriesTheCountTheDatabaseHas runs the command against
// a real PostgreSQL and reads the report the response carries.
//
// The rendering test above fixes what the body says about a given set of
// results. This one fixes the other half: that the results the body is
// rendered from are the ones the database actually has. Without it, a report
// that was always empty, or a report of a different count, would pass.
//
// The table is named per test run, so two runs against the same database
// cannot delete each other's table, and the test never drops a table it did
// not create. The database is opt-in: TEI_RUN_PLAN_REPORT_PG_DSN names it, and
// TEI_RUN_PLAN_REPORT_PG_CONFIRM_ISOLATED must name the same database, so the
// count query cannot touch anything the caller did not offer.
func TestRunPlanOutputReportCarriesTheCountTheDatabaseHas(t *testing.T) {
	dsn := os.Getenv("TEI_RUN_PLAN_REPORT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_RUN_PLAN_REPORT_PG_DSN unset")
	}
	databaseName := os.Getenv("TEI_RUN_PLAN_REPORT_PG_CONFIRM_ISOLATED")
	if databaseName == "" {
		t.Fatal("refusing to count rows without the disposable-database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("the confirmation %q is not the database %q: %v", databaseName, actual, err)
	}

	// A table named for this run, so a parallel run cannot take it away and
	// nothing that existed before this test is touched.
	table := fmt.Sprintf("run_plan_report_orders_%d", os.Getpid())
	if _, err := db.Exec("create table public." + table + " (id bigint primary key)"); err != nil {
		t.Fatalf("cannot create the run's own table %s: %v", table, err)
	}
	// The cleanup is registered only after the table exists, so a failure
	// before this point cannot leave a table behind, and the table that is
	// dropped is the one this test created.
	t.Cleanup(func() {
		_, _ = db.Exec("drop table if exists public." + table)
	})
	if _, err := db.Exec("insert into public." + table + " (id) values (1), (2), (3)"); err != nil {
		t.Fatal(err)
	}

	// The plan declares one output, and the Workspace maps it to the table the
	// rows were put in, so the count the command reads is the count this test
	// made.
	root := runPlanReportWorkspace(t, table)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		OutputDSN:    dsn,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		t.Fatalf("the response carries no result: %v", envelope)
	}
	// The success half of "one is present exactly when the other is": a
	// successful count carries both fields. (The failure half is fixed in
	// TestRunPlanOutputReportAndRowsTravelTogether.)
	_, hasRows := result["outputRows"]
	report, hasReport := result["outputReport"].(string)
	if hasRows != hasReport {
		t.Fatalf("outputRows present=%v but outputReport present=%v; the two must travel together", hasRows, hasReport)
	}
	if !hasReport {
		t.Fatal("a successful count carries neither outputRows nor outputReport")
	} // The count the JSON carries is the count the database has, as a number.
	rows, ok := result["outputRows"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("outputRows=%v", result["outputRows"])
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("outputRows[0]=%v", rows[0])
	}
	if row["data"] != "sales.order" {
		t.Fatalf("outputRows[0].data=%v", row["data"])
	}
	// Decode the number rather than rounding it: 3.5 must not pass as 3.
	var count int
	if err := json.Unmarshal(mustMarshal(t, row["rows"]), &count); err != nil {
		t.Fatalf("outputRows[0].rows=%v is not a number: %v", row["rows"], err)
	}
	if count != 3 {
		t.Fatalf("outputRows[0].rows=%d, want 3 (the rows this test inserted)", count)
	}
	// The report the response carries is rendered from those same results, so
	// it names the output and the count the database has. The count is read
	// from the rendered row, not from a bare "3" anywhere in the text.
	if report == "" {
		t.Fatal("outputReport is absent although outputRows is present")
	}
	if !strings.Contains(report, "sales.order") {
		t.Errorf("the report does not name the output: %q", report)
	}
	if !reportHasCountFor(report, "sales.order", 3) {
		t.Errorf("the report does not carry the count %d for sales.order: %q", 3, report)
	}
}

// reportHasCountFor says whether the rendered table carries the given count
// for the given output. It reads the row, so a count that appears elsewhere in
// the text cannot stand in for this output's count.
func reportHasCountFor(report, output string, count int) bool {
	for _, line := range strings.Split(report, "\n") {
		cells := strings.Split(strings.Trim(line, "| "), "|")
		if len(cells) < 2 {
			continue
		}
		if strings.TrimSpace(cells[0]) != output {
			continue
		}
		return strings.TrimSpace(cells[1]) == fmt.Sprintf("%d", count)
	}
	return false
}

// mustMarshal encodes a value the way the CLI response was encoded, so a test
// reads the number the caller received rather than a re-typed literal.
func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("cannot encode %v: %v", value, err)
	}
	return encoded
}

// runPlanReportWorkspace writes the run-plan fixture with a persistence
// mapping, so the declared output names a table the command can count. The
// mapping lives under databases/<database>/persistence/, next to that
// database's declaration, which is where the loader reads `persist` blocks
// from.
func runPlanReportWorkspace(t *testing.T, table string) string {
	t.Helper()
	root := t.TempDir()
	databaseDir := filepath.Join(root, "databases", "sales_core")
	persistenceDir := filepath.Join(databaseDir, "persistence")
	for _, dir := range []string{
		filepath.Join(root, "semantic", "sales"),
		databaseDir,
		persistenceDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "tei.workspace.yaml"): "workspace: run_plan_report\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n",
		filepath.Join(root, "semantic", "sales", "close.tei"): `namespace sales

data Order {
    attribute orderedon type std.date
}

capability sales.close {
    input order sales.order
    outcome closed sales.order
    effect update sales.order
}

calendar sales.fiscal {
    fiscal-year starts month 4
    week starts monday
}

period sales.month {
    data sales.order
    business-date sales.order.orderedon
    calendar sales.fiscal
    states open closing closed
    closed-rejects update
}

run-plan monthly_close {
    operation sales.close
    key sales.order.orderedon
    resume checkpoint
    output sales.order
    autonomy attended
}
`,
		filepath.Join(databaseDir, "database.tei"): `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`,
		filepath.Join(persistenceDir, "order.tei"): fmt.Sprintf(`persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.%s
    column sales.order.order_id -> id storage int64 required
}
`, table),
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
