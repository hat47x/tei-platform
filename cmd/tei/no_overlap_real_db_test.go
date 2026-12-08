package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `no-overlap` is the one shipped validation kind with no real-database test:
// counting the `cmd/tei` files whose names end in `_pg_test.go` or
// `_real_db_test.go` and that name `not overlapping per` gives zero. Its
// decision exists (internal/semantic/validationeval/no_overlap.go) and the
// product reaches it (validationread.Detail.Decide passes the Detail itself as
// the stateful period source), but every test of it so far builds the rows in
// Go or through a rule-example document.
//
// This test reads the periods out of PostgreSQL. It covers the two halves the
// decision names:
//
//   - an overlap that was read refutes the rule whatever else is unknown, so a
//     partly read relation still answers not-satisfied;
//   - a partly read relation that saw no overlap cannot say none exists, so it
//     answers undecided, while a complete read that saw none answers satisfied.
//
// The expectations are written from the seeded periods and the rule's meaning
// (a period is its first day through its last day, both included; two periods
// overlap when they share a day), not read back from the run.

const noOverlapDatabase = "tei_destination_order_e2e"

// noOverlapRuleID is the rule these rows answer. Its meaning: within one
// department, no two memberships of the same person cover a shared day.
const noOverlapRuleID = "sales.order.lines.periods_apart"

// noOverlapWorkspace copies the reference Workspace and declares a
// `no-overlap` rule over the order's lines, grouped by the line's item code so
// the rows compared are the ones that share a code. The period is
// `shipped_on` .. `shipped_on` when no end attribute is declared: the rule
// reads the start attribute and the compared attribute as the two ends, so this
// test declares both.
func noOverlapWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// Two period ends as persistence columns. The reference persistence has
	// `shipped_on` as a date already; the second end is added here.
	installOrderLinePeriodColumns(t, root,
		[2]string{"period_start", "sales.order_line.period_start"},
		[2]string{"period_end", "sales.order_line.period_end"},
	)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute shippedOn type std.date\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+
			"    attribute periodStart type std.date\n"+
			"    attribute periodEnd type std.date\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	installOrderLineResultColumns(t, root,
		[2]string{"period_start", "sales.order_line.period_start"},
		[2]string{"period_end", "sales.order_line.period_end"},
	)

	document := "# 期間\n\n" +
		"同じ品目の明細では、期間が重ならない。期間は開始日から終了日までで、両端を含む。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"rule sales.order.lines.periods_apart:\n" +
		"  sales.order_line.period_start until sales.order_line.period_end\n" +
		"    is not overlapping per sales.order.lines\n" +
		"    for each sales.order_line.item_code\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-period-overlap.tei.md"),
		[]byte(document), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order.lines.periods_apart\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// installOrderLinePeriodColumns adds two date columns to the persistence
// mapping of `sales.order_line`. The shared helper writes `varchar`, and a
// period needs `date`.
func installOrderLinePeriodColumns(t *testing.T, root string, columns ...[2]string) {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const anchor = "    primary-key sales.order_line.order_line_id\n"
	if strings.Count(text, anchor) != 1 {
		t.Fatalf("persistence of sales.order_line does not hold %q exactly once", anchor)
	}
	var added strings.Builder
	added.WriteString(anchor)
	for _, column := range columns {
		added.WriteString("    column " + column[1] + " -> " + column[0] + " storage date optional\n")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, anchor, added.String(), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestANoOverlapRuleIsDecidedFromRealPostgresRows fixes the complete coverage
// half: a relation read in full decides both ways.
func TestANoOverlapRuleIsDecidedFromRealPostgresRows(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the no-overlap rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "the two periods share a day", order: "1200",
			answer: "not-satisfied",
			why:    "04-01..04-30 and 04-15..05-31 share April's middle, which is an overlap the rule forbids",
		},
		{
			name: "the second period starts the day after the first ends", order: "1201",
			answer: "not-satisfied",
			why:    "04-01..04-30 and 04-30..05-31 share 04-30: a period includes its last day",
		},
		{
			name: "the second period starts after the first ends", order: "1202",
			answer: "satisfied",
			why:    "04-01..04-30 and 05-01..05-31 share no day, so the periods are apart",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read.Coverage != "complete" {
				t.Fatalf("coverage=%q, want complete", read.Coverage)
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if reason, held := read.PerRelationUndecided[noOverlapRuleID]; held {
				t.Fatalf("%s is also reported undecided (%q) on a complete read", noOverlapRuleID, reason)
			}
		})
	}
}

// TestANoOverlapRuleOnAPartlyReadRelation fixes the partial half: an overlap
// that was seen refutes; a relation that saw none cannot say none exists.
func TestANoOverlapRuleOnAPartlyReadRelation(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the no-overlap rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const declaration = "    covers sales.order.lines\n"
	if strings.Count(string(binding), declaration) != 1 {
		t.Fatalf("unexpected reference binding: %s", binding)
	}
	undeclared := strings.Replace(string(binding), declaration, "", 1)
	if err := os.WriteFile(bindingPath, []byte(undeclared), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "an overlap was read", order: "1200",
			answer: "not-satisfied",
			why:    "a shared day was read; seeing it settles the rule even though the read is partial",
		},
		{
			name: "no overlap was read", order: "1202",
			answer: "undecided",
			why:    "the read rows are apart, but an unread row could overlap one of them, so a partial read cannot say satisfied",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial: the covers declaration was removed", read.Coverage)
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[noOverlapRuleID]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s undecided=%v, want reason relation-partially-read",
						noOverlapRuleID, read.PerRelationUndecided)
				}
			} else if reason, held := read.PerRelationUndecided[noOverlapRuleID]; held {
				t.Fatalf("%s is also reported undecided (%q): %+v", noOverlapRuleID, reason, read.PerRelationUndecided)
			}
		})
	}
}

// noOverlapFixture seeds the period rows for both tests and returns the CLI
// and the DSN it used. The seed is stated once so the two tests cannot drift.
func noOverlapFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL no-overlap read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != noOverlapDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", noOverlapDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != noOverlapDatabase {
		t.Fatalf("expected %q, got %q: %v", noOverlapDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{
		Extra: []string{"period_start date", "period_end date", "period_group varchar"},
	})
	// The seeded periods, written from the meaning of "overlap":
	//	1200: 04-01..04-30 and 04-15..05-31   -> share days      (overlap)
	///	1201: 04-01..04-30 and 04-30..05-31   -> share 04-30      (overlap)
	///	1202: 04-01..04-30 and 05-01..05-31   -> share no day     (apart)
	// Orders 1203..1205 exercise `or open`: a NULL last day is a period that
	// never ends. Orders 1206..1207 exercise `for each`: the same two kinds of
	// overlap, one across item codes and one within a code.
	//
	//	1203: 04-01..open and 05-01..05-31  -> the open period covers May
	//	1204: 04-01..open and 05-01..open    -> both never end
	//	1205: 04-01..04-30 and 05-01..open   -> the open one starts after the closed one
	//	1206: M-100 04-01..04-30, N-200 04-15..05-31 -> different codes, share days
	//	1207: M-100 04-01..04-30, M-100 04-15..05-31 -> same code, share days
	if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price,
			 shipped_on, period_start, period_end, period_group)
		values
			(1, 1200, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(2, 1200, 2, 'M-100', 1, 20, null, '2026-04-15', '2026-05-31', null),
			(3, 1201, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(4, 1201, 2, 'M-100', 1, 20, null, '2026-04-30', '2026-05-31', null),
			(5, 1202, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(6, 1202, 2, 'M-100', 1, 20, null, '2026-05-01', '2026-05-31', null),
			(7, 1203, 1, 'M-100', 1, 10, null, '2026-04-01', null, null),
			(8, 1203, 2, 'M-100', 1, 20, null, '2026-05-01', '2026-05-31', null),
			(9, 1204, 1, 'M-100', 1, 10, null, '2026-04-01', null, null),
			(10, 1204, 2, 'M-100', 1, 20, null, '2026-05-01', null, null),
			(11, 1205, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(12, 1205, 2, 'M-100', 1, 20, null, '2026-05-01', null, null),
			(13, 1206, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(14, 1206, 2, 'N-200', 1, 20, null, '2026-04-15', '2026-05-31', null),
			(15, 1207, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(16, 1207, 2, 'M-100', 1, 20, null, '2026-04-15', '2026-05-31', null),
			(17, 1208, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30', null),
			(18, 1208, 2, 'M-100', 1, 20, null, '2026-04-15', '2026-05-31', null),
			(19, 1209, 1, 'M-100', 1, 10, null, '2026-04-01', null, null),
			(20, 1209, 2, 'M-100', 1, 20, null, '2026-04-15', '2026-05-31', null)
	`); err != nil {
		t.Fatalf("cannot seed the period rows: %v", err)
	}
	// The seed is the source of the expectations; a change to it shows up as a
	// wrong expectation rather than as a silently different read.
	var overlapping, adjacent, apart int
	if err := db.QueryRow(`select
			(select count(*) from public.order_lines where order_id = 1200),
			(select count(*) from public.order_lines where order_id = 1201),
			(select count(*) from public.order_lines where order_id = 1202)
		from public.order_lines limit 1`).Scan(&overlapping, &adjacent, &apart); err != nil {
		t.Fatal(err)
	}
	if overlapping != 2 || adjacent != 2 || apart != 2 {
		t.Fatalf("the seeded rows state 1200=%d 1201=%d 1202=%d, not 2/2/2",
			overlapping, adjacent, apart)
	}
	return buildCLIForLifecycle(t), dsn
}

// TestNoOverlapRowCountIsReadBack keeps the fixture honest when the table
// carries the extra period columns: the JSON the CLI prints must still be readable
// and must name the same number of rows the table holds.
func TestNoOverlapRowCountIsReadBack(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &decoded); err != nil {
		t.Fatalf("cannot read the report: %v", err)
	}
	if report.Result == nil || len(report.Result.Rows) != 2 {
		t.Fatalf("rows=%v, want the two seeded rows of order 1200", report.Result)
	}
}
