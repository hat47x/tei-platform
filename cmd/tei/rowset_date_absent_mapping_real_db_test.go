//go:build !tei_order_only && !tei_repair_only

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

// `plan/NOW.md` road item 5's next product change: the `date` absence name
// `open` has to be decided on real PostgreSQL rows in the row-scoped form too.
// The one-record form is pinned by TestATypedAbsentMappingDecidesRealPostgresRows
// and the row-scoped `text`/`truth` names by
// TestATextAndTruthRowScopedAbsentMappingDecidesRealPostgresRows; the row form
// of `date` (`tei.day.every-not-before`) states `open` and was only covered by
// synthetic tests.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run. `open` means "no deadline was set", so a row that
// holds no day is read as the earliest day and is before any deadline the rule
// names:
//
//	order 1001: shipped_on 2026-03-31, 2026-04-02
//	            one day is before the 2026-04-01 deadline, so the relation is
//	            refuted: not-satisfied
//	order 1002: shipped_on NULL, NULL
//	            both rows hold no day and are read as `open`, which is before
//	            the deadline: not-satisfied -- decided only because the mapping
//	            was read; unread, both rows stay undecided
//	order 1003: shipped_on 2026-04-05, 2026-04-10
//	            every day is on or after the deadline: satisfied
const rowSetDateAbsentDatabase = "tei_destination_order_e2e"

const rowSetDateAbsentDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_not_before:\n" +
	"  takes value: date of each row absent as open\n" +
	"  takes deadline: date\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_shipped_not_before_april:\n" +
	"  sales.order_line.shipped_on is sales.every_not_before deadline: 2026-04-01 per sales.order.lines\n" +
	"```\n"

// rowSetDateAbsentFixture seeds a nullable day column. The values are written
// here, by hand, so the expected answers below are not read back from the
// database.
func rowSetDateAbsentFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row-scoped date absence mapping not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != rowSetDateAbsentDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", rowSetDateAbsentDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != rowSetDateAbsentDatabase {
		t.Fatalf("expected %q, got %q: %v", rowSetDateAbsentDatabase, actual, err)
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
		shipped_on date
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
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
	want := []struct {
		orderLine int
		day       sql.NullString
	}{
		{1, sql.NullString{String: "2026-03-31", Valid: true}},
		{2, sql.NullString{String: "2026-04-02", Valid: true}},
		{3, sql.NullString{}},
		{4, sql.NullString{}},
		{5, sql.NullString{String: "2026-04-05", Valid: true}},
		{6, sql.NullString{String: "2026-04-10", Valid: true}},
	}
	for _, w := range want {
		var day sql.NullString
		if err := db.QueryRow(`select to_char(shipped_on, 'YYYY-MM-DD') from public.order_lines
			where order_line_id = $1`, w.orderLine).Scan(&day); err != nil {
			t.Fatal(err)
		}
		if day != w.day {
			t.Fatalf("row %d reads %v, want %v", w.orderLine, day, w.day)
		}
	}
	return buildCLIForLifecycle(t), dsn
}

// rowSetDateAbsentWorkspace copies the reference Workspace, declares the nullable
// attribute the rule reads, and writes the operator and the rule.
func rowSetDateAbsentWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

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
		"  - operator: sales.every_not_before\n    use: tei.day.every-not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-row-set-date-absent.tei.md"),
		[]byte(rowSetDateAbsentDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order.lines.every_shipped_not_before_april\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A row-scoped `date` input whose column holds no value is decided from the
// name the shipped implementation states (`open`) on rows PostgreSQL returned.
func TestARowScopedDateAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	binary, dsn := rowSetDateAbsentFixture(t)
	root := rowSetDateAbsentWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the row-scoped date mapping: %s%s",
			validated.stdout, validated.stderr)
	}

	const rule = "sales.order.lines.every_shipped_not_before_april"
	for _, tc := range []struct {
		order string
		want  string
		why   string
	}{
		{
			order: "1001", want: "not-satisfied",
			why: "one row shipped before the 2026-04-01 deadline, which refutes it",
		},
		{
			// Both days are NULL, so both rows are read as `open` (the
			// earliest day) and are before the deadline. This answer is
			// reachable only because the mapping was read: unread, the rows
			// hold no value and the relation stays undecided.
			order: "1002", want: "not-satisfied",
			why: "every absent day reads as `open`, which is before the deadline",
		},
		{
			order: "1003", want: "satisfied",
			why: "every day is on or after the 2026-04-01 deadline",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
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
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil || read.Coverage != "complete" {
				t.Fatalf("the read did not cover the relation: %+v", read)
			}
			answer, present := read.PerRelation[rule]
			if !present {
				t.Fatalf("rule %s is absent from perRelation: %+v", rule, read.PerRelation)
			}
			if answer != tc.want {
				t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
					tc.order, rule, answer, read.PerRelationUndecided, tc.want, tc.why)
			}
			if len(read.PerRelationUndecided) != 0 {
				t.Fatalf("undecided relation answers where the mapping reads every absence: %v",
					read.PerRelationUndecided)
			}
		})
	}
}
