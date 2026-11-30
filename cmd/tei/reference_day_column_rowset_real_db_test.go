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

// `plan/NOW.md` road item 5's next named change is to decide the reference
// Workspace's calendar-day column in the ROW-SET form (`tei.day.every-not-before`)
// on real PostgreSQL rows. The one-record form is pinned by
// TestAReferenceCalendarDayColumnDecidesRealPostgresRows (#6314) over three rows;
// the row-set form was pinned only over a table that declared its own day column
// (rowset_date_absent_mapping_real_db_test.go), so the reference Workspace's own
// attribute had never been read by `every-not-before` from database rows.
//
// The reference Workspace already declares `sales.order_line.shippedOn`
// (`std.date`), so this test declares no attribute and maps no column: it writes
// only the operator over that declared attribute, the rule that reads the
// relation's every row, and the implementation selection.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run:
//
//	order 1001: shipped_on '2026-03-31', '2026-04-02'   -> one day is before the deadline
//	order 1002: shipped_on NULL,       NULL             -> no row holds a day at all
//	order 1003: shipped_on '2026-04-05', '2026-04-10'   -> every day is on or after it
//
// The rule is "every order line was shipped on or after 2026-04-01". Order 1001
// is refuted by its first row; order 1002 holds rows but no days, so "every" is
// asked of no day and the answer is not a counterexample; order 1003 satisfies it.
const referenceDayRowSetDatabase = "tei_destination_order_e2e"

const referenceDayRowSetDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_not_before_april:\n" +
	"  takes value: date of each row\n" +
	"  takes deadline: date\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.every_not_before_april_open:\n" +
	"  takes value: date of each row absent as open\n" +
	"  takes deadline: date\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_shipped_not_before_april:\n" +
	"  sales.order_line.shipped_on is sales.every_not_before_april deadline: 2026-04-01 per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.every_shipped_not_before_april_open:\n" +
	"  sales.order_line.shipped_on is sales.every_not_before_april_open deadline: 2026-04-01 per sales.order.lines\n" +
	"```\n"

// referenceDayRowSetFixture creates the table the read needs, seeds the three
// orders' rows, and checks that PostgreSQL holds the days this test expects.
func referenceDayRowSetFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read of the reference day column in row-set form not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != referenceDayRowSetDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", referenceDayRowSetDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != referenceDayRowSetDatabase {
		t.Fatalf("expected %q, got %q: %v", referenceDayRowSetDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	// `shipped_on` is `date`, not `timestamp`: a moment in time is not a day
	// until the reader is told which zone to read it in (decision section 7), so
	// a timestamp column would be refused rather than read as a day. The column
	// is nullable because the reference persistence maps it as optional.
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		shipped_on date
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up the disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-02'),
			(3, 1002, 1, 'C-300', 5, 0,   NULL),
			(4, 1002, 2, 'D-400', 1, 10,  NULL),
			(5, 1003, 1, 'E-500', 3, 20,  '2026-04-05'),
			(6, 1003, 2, 'F-600', 4, 30,  '2026-04-10')
	`); err != nil {
		t.Fatalf("cannot seed the nullable day column: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	for _, want := range []struct {
		orderLine int
		day       sql.NullString
	}{
		{1, sql.NullString{String: "2026-03-31", Valid: true}},
		{2, sql.NullString{String: "2026-04-02", Valid: true}},
		{3, sql.NullString{}},
		{4, sql.NullString{}},
		{5, sql.NullString{String: "2026-04-05", Valid: true}},
		{6, sql.NullString{String: "2026-04-10", Valid: true}},
	} {
		var day sql.NullString
		if err := db.QueryRow(`select to_char(shipped_on, 'YYYY-MM-DD') from public.order_lines
			where order_line_id = $1`, want.orderLine).Scan(&day); err != nil {
			t.Fatal(err)
		}
		if day != want.day {
			t.Fatalf("row %d reads %v, want %v", want.orderLine, day, want.day)
		}
	}
	return buildCLIForLifecycle(t), dsn
}

// referenceDayRowSetWorkspace copies the reference Workspace, makes its detail
// Query return the day column the Workspace itself declares, and writes the
// row-set operator and rule over that attribute.
func referenceDayRowSetWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The attribute and its persistence column are already declared by the
	// reference Workspace: `sales.order_line.shippedOn` of type std.date is
	// stored as `shipped_on` (varchar, optional). Nothing is added here for
	// either, so this test reads the reference data, not a copy that re-declares
	// the same column.

	// The Query has to return the column; without it the reader would report the
	// attribute as not read, which is a different state from "no value".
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
	// The mapping, so the column reaches the attribute the reference Workspace
	// declares.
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
		"  - operator: sales.every_not_before_april\n    use: tei.day.every-not-before\n" +
		"  - operator: sales.every_not_before_april_open\n    use: tei.day.every-not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-reference-day-rowset.tei.md"),
		[]byte(referenceDayRowSetDocument), 0o644); err != nil {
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
			"    uses validation sales.order.lines.every_shipped_not_before_april\n"+
			"    uses validation sales.order.lines.every_shipped_not_before_april_open\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A rule that asks `tei.day.every-not-before` of the reference Workspace's own
// calendar-day attribute is decided on rows PostgreSQL returned, and the same
// attribute read through `absent as open` is decided on a row that holds no day.
func TestTheReferenceCalendarDayColumnIsDecidedInRowSetForm(t *testing.T) {
	binary, dsn := referenceDayRowSetFixture(t)
	root := referenceDayRowSetWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the row-set day rules did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	// Two rules read the same reference attribute. The first states no mapping,
	// so a row whose day is absent leaves the relation undecided with the
	// reader's own reason. The second states `absent as open` on the input, so
	// the shipped implementation reads that absence as the earliest day, which
	// is before every deadline. The pair is what shows the mapping was read:
	// the same rows answer differently only because of the declaration.
	const (
		plain  = "sales.order.lines.every_shipped_not_before_april"
		mapped = "sales.order.lines.every_shipped_not_before_april_open"
	)
	for _, tc := range []struct {
		order string
		rule  string
		want  string
		why   string
	}{
		{
			order: "1001", rule: plain, want: "not-satisfied",
			why: "one line shipped on 2026-03-31, which is before the 2026-04-01 deadline and refutes it",
		},
		{
			order: "1002", rule: plain, want: "undecided",
			why: "both of its lines hold no day, and the rule states no mapping, so the relation holds no value to decide",
		},
		{
			order: "1003", rule: plain, want: "satisfied",
			why: "every line shipped on or after the 2026-04-01 deadline",
		},
		{
			order: "1001", rule: mapped, want: "not-satisfied",
			why: "the same refuting line; the mapping changes nothing where a day is present",
		},
		{
			order: "1002", rule: mapped, want: "not-satisfied",
			why: "both absent days are read as `open`, the earliest day, which is before the 2026-04-01 deadline",
		},
		{
			order: "1003", rule: mapped, want: "satisfied",
			why: "every line holds a day on or after the deadline, so the mapping is never asked",
		},
	} {
		t.Run("order "+tc.order+" "+tc.rule, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json",
			)
			var report typedRowReport
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
			}
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if containsBytes([]byte(got.stdout), dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil || read.Coverage != "complete" {
				t.Fatalf("the read did not cover the relation: %+v", read)
			}
			if tc.want == "undecided" {
				reason, undecided := read.PerRelationUndecided[tc.rule]
				if !undecided {
					t.Fatalf("order=%s %s answered %q; independently expected undecided (%s)",
						tc.order, tc.rule, read.PerRelation[tc.rule], tc.why)
				}
				if reason != "value-null (attribute sales.order_line.shipped_on)" {
					t.Fatalf("order=%s %s stayed undecided for %q, want the reader's value-null reason",
						tc.order, tc.rule, reason)
				}
				// The report also names the rule under perRelation with the
				// answer "undecided"; that word is not a decision, and the
				// reason above is what this case is about.
				if answer := read.PerRelation[tc.rule]; answer != "undecided" {
					t.Fatalf("order=%s %s answered %q alongside its undecided reason; the only word allowed there is undecided", tc.order, tc.rule, answer)
				}
				return
			}
			answer, present := read.PerRelation[tc.rule]
			if !present {
				t.Fatalf("rule %s is absent from perRelation: %+v", tc.rule, read.PerRelation)
			}
			if answer != tc.want {
				t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
					tc.order, tc.rule, answer, read.PerRelationUndecided, tc.want, tc.why)
			}
			if reason, undecided := read.PerRelationUndecided[tc.rule]; undecided {
				t.Fatalf("order=%s %s answered %q and was also undecided (%q)",
					tc.order, tc.rule, answer, reason)
			}
		})
	}
}
