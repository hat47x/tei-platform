package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/execution"
	"tei/internal/semantic"
)

// TestRunPlanOutputReportIsRenderedFromTheResults fixes the claim the field
// comment makes: the report body is the results rendered, not a constant and
// not a second read. A report that named nothing, or named a different count
// than the results carry, would be a report of something else.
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

// TestRunPlanOutputReportCarriesTheCountTheDatabaseHas runs the command against
// a real PostgreSQL and reads the report the response carries.
//
// The rendering test above fixes what the body says about a given set of
// results. This one fixes the other half: that the results the body is
// rendered from are the ones the database actually has. Without it, a report
// that was always empty, or a report of a different count, would pass.
//
// The database is disposable and opt-in: TEI_RUN_PLAN_REPORT_PG_DSN names it,
// and TEI_RUN_PLAN_REPORT_PG_CONFIRM_ISOLATED must name the same database, so
// the count query cannot touch anything the caller did not offer.
func TestRunPlanOutputReportCarriesTheCountTheDatabaseHas(t *testing.T) {
	const databaseName = "tei_run_plan_report_e2e"
	dsn := os.Getenv("TEI_RUN_PLAN_REPORT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_RUN_PLAN_REPORT_PG_DSN unset")
	}
	if os.Getenv("TEI_RUN_PLAN_REPORT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to count rows without the disposable-database confirmation %q", databaseName)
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
	if _, err := db.Exec(`drop table if exists public.run_plan_report_orders`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.run_plan_report_orders (id bigint primary key)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`insert into public.run_plan_report_orders (id) values (1), (2), (3)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.run_plan_report_orders`)
	})

	// The plan declares one output, and the Workspace maps it to the table the
	// rows were put in, so the count the command reads is the count this test
	// made.
	root := runPlanReportWorkspace(t)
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
	// The count the JSON carries is the count the database has.
	if count, _ := row["rows"].(float64); int(count) != 3 {
		t.Fatalf("outputRows[0].rows=%v, want 3 (the rows this test inserted)", row["rows"])
	}
	// The report the response carries is rendered from those same results, so
	// it names the output and the count the database has.
	report, _ := result["outputReport"].(string)
	if report == "" {
		t.Fatal("outputReport is absent although outputRows is present")
	}
	if !strings.Contains(report, "sales.order") {
		t.Errorf("the report does not name the output: %q", report)
	}
	if !strings.Contains(report, "3") {
		t.Errorf("the report does not carry the count the database has: %q", report)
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

// runPlanReportWorkspace writes the run-plan fixture with a persistence
// mapping, so the declared output names a table the command can count. The
// mapping lives under databases/<database>/persistence/, next to that
// database's declaration, which is where the loader reads `persist` blocks
// from.
func runPlanReportWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	databaseDir := filepath.Join(root, "databases", "sales_core")
	persistenceDir := filepath.Join(databaseDir, "persistence")
	for _, dir := range []string{filepath.Join(root, "semantic"), databaseDir, persistenceDir} {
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
		filepath.Join(databaseDir, "database.tei"): `namespace sales_core

database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`,
		filepath.Join(persistenceDir, "order.tei"): `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.run_plan_report_orders
    column sales.order.order_id -> id storage int64 required
}
`,
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The report body is derived from the same results as the JSON counts, never
// from a second read: two reads could disagree, one read rendered two ways
// cannot. These tests fix both halves: absent without a database, present and
