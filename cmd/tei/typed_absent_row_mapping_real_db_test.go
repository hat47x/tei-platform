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

// `plan/NOW.md` road item 5's next product change: a rule whose row-scoped typed
// input states an `absent as <name>` mapping has to be decided on rows that
// actually came from PostgreSQL. #6243 showed the one-record form against a
// database; the row-scoped form was only covered by synthetic tests, so the
// claim "a NULL column in a relation's rows is read under the mapping" was not
// measured.
//
// The operator and the rule are written in one document, and the shipped
// implementation of the operator is the one the design names for that type.
//
// The expectations are written from the seed below, not read back from the run:
//
//	order 1001: promised 2026-04-01 (deadline 2026-04-01)     -> holds
//	            promised 2026-04-02 (deadline 2026-04-01)     -> holds
//	            promised 2026-03-01 (deadline 2026-04-01)     -> refuted
//	            one row is before its own deadline, so the relation is
//	            not-satisfied
//	order 1002: promised 2026-04-10 (deadline NULL)          -> open, holds
//	            promised 2026-04-11 (deadline NULL)          -> open, holds
//	            every row's absent deadline is read as `open`, so the relation
//	            is satisfied only because the mapping was read; without it both
//	            rows would be undecided and the answer would be `undecided`
const rowAbsentDatabase = "tei_destination_order_e2e"

const rowAbsentDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_line_not_before:\n" +
	"  takes value: date of each row\n" +
	"  takes deadline: date of each row absent as open\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.promised_not_before_deadline:\n" +
	"  sales.order_line.promised_on is sales.every_line_not_before deadline: sales.order_line.deadline_on or open per sales.order.lines\n" +
	"```\n"

// rowAbsentFixture seeds the two day columns of the order lines. The days are
// written here, by hand, so the expected answers below are not read back from
// the database; the checks after the seed confirm each row came back as written.
func rowAbsentFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row-scoped absence mapping not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != rowAbsentDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", rowAbsentDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != rowAbsentDatabase {
		t.Fatalf("expected %q, got %q: %v", rowAbsentDatabase, actual, err)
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
		shipped_on varchar,
		promised_on varchar(10),
		deadline_on varchar(10)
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
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, promised_on, deadline_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-04-01', '2026-04-01'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-02', '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0,   '2026-03-01', '2026-04-01'),
			(4, 1002, 1, 'A-100', 1, 100, '2026-04-10', null),
			(5, 1002, 2, 'B-200', 3, 250, '2026-04-11', null)
	`); err != nil {
		t.Fatalf("cannot seed the row days: %v", err)
	}
	// The seeded days are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	want := []struct {
		orderLine int
		promised  string
		deadline  *string
	}{
		{1, "2026-04-01", strPtr("2026-04-01")},
		{2, "2026-04-02", strPtr("2026-04-01")},
		{3, "2026-03-01", strPtr("2026-04-01")},
		{4, "2026-04-10", nil},
		{5, "2026-04-11", nil},
	}
	for _, w := range want {
		var promised string
		var deadline sql.NullString
		if err := db.QueryRow(`select promised_on, deadline_on from public.order_lines
			where order_line_id = $1`, w.orderLine).Scan(&promised, &deadline); err != nil {
			t.Fatal(err)
		}
		if promised != w.promised {
			t.Fatalf("row %d promised_on=%q, want %q", w.orderLine, promised, w.promised)
		}
		switch {
		case w.deadline == nil && deadline.Valid:
			t.Fatalf("row %d holds a deadline (%q); this test needs a line with no deadline", w.orderLine, deadline.String)
		case w.deadline != nil && (!deadline.Valid || deadline.String != *w.deadline):
			t.Fatalf("row %d deadline_on=%v, want %q", w.orderLine, deadline, *w.deadline)
		}
	}
	return buildCLIForLifecycle(t), dsn
}

// rowAbsentWorkspace copies the reference Workspace, declares the two day
// attributes, the operator and the rule, and selects the shipped implementation.
func rowAbsentWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "languages:") {
		t.Fatal("the reference Workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n  - operator: sales.every_line_not_before\n    use: tei.day.every-not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-row-absent.tei.md"),
		[]byte(rowAbsentDocument), 0o644); err != nil {
		t.Fatal(err)
	}

	orderLine := filepath.Join(root, "semantic", "sales", "order.tei")
	content, err = os.ReadFile(orderLine)
	if err != nil {
		t.Fatal(err)
	}
	const orderAnchor = "    attribute unitPrice type std.money\n"
	if strings.Count(string(content), orderAnchor) != 1 {
		t.Fatalf("order.tei does not hold %q exactly once", orderAnchor)
	}
	edited := strings.Replace(string(content), orderAnchor,
		orderAnchor+"    attribute promisedOn type std.date\n    attribute deadlineOn type std.date\n", 1)
	if err := os.WriteFile(orderLine, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	persistence := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	content, err = os.ReadFile(persistence)
	if err != nil {
		t.Fatal(err)
	}
	const columnAnchor = "    column sales.order_line.unit_price -> unit_price storage decimal required\n"
	if strings.Count(string(content), columnAnchor) != 1 {
		t.Fatalf("the persistence mapping does not hold %q exactly once", columnAnchor)
	}
	edited = strings.Replace(string(content), columnAnchor,
		columnAnchor+"    column sales.order_line.promised_on -> promised_on storage varchar optional\n"+
			"    column sales.order_line.deadline_on -> deadline_on storage varchar optional\n", 1)
	if err := os.WriteFile(persistence, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlFile := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	content, err = os.ReadFile(sqlFile)
	if err != nil {
		t.Fatal(err)
	}
	const selectAnchor = "    unit_price,\n    shipped_on\n"
	if strings.Count(string(content), selectAnchor) != 1 {
		t.Fatalf("the query does not select %q exactly once", selectAnchor)
	}
	editedSQL := strings.Replace(string(content), selectAnchor,
		"    unit_price,\n    promised_on,\n    deadline_on,\n    shipped_on\n", 1)
	if err := os.WriteFile(sqlFile, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}

	realization := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	content, err = os.ReadFile(realization)
	if err != nil {
		t.Fatal(err)
	}
	const resultAnchor = "        column unit_price -> sales.order_line.unit_price\n"
	if strings.Count(string(content), resultAnchor) != 1 {
		t.Fatalf("the query realization does not name %q exactly once", resultAnchor)
	}
	editedRealization := strings.Replace(string(content), resultAnchor,
		resultAnchor+
			"        column promised_on -> sales.order_line.promised_on\n"+
			"        column deadline_on -> sales.order_line.deadline_on\n", 1)
	if err := os.WriteFile(realization, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err = os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const appAnchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(content), appAnchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", appAnchor)
	}
	edited = strings.Replace(string(content), appAnchor,
		appAnchor+"    uses validation sales.order.lines.promised_not_before_deadline\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A row-scoped typed input whose deadline column is NULL in the database is
// decided from the mapped day, not left undecided: order 1002's relation is
// satisfied only because every row's absent deadline was read as `open`.
func TestARowScopedTypedAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	binary, dsn := rowAbsentFixture(t)
	root := rowAbsentWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the row-scoped typed absence mapping: %s%s",
			validated.stdout, validated.stderr)
	}

	for _, tc := range []struct {
		order string
		want  string
		why   string
	}{
		{
			order: "1001",
			want:  "not-satisfied",
			why:   "line 3 was promised on 2026-03-01, before its own 2026-04-01 deadline",
		},
		{
			order: "1002",
			want:  "satisfied",
			why:   "both lines hold no deadline, so each absence is read as `open` and no row is before it",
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
			answer, present := read.PerRelation["sales.order.lines.promised_not_before_deadline"]
			if !present {
				t.Fatalf("the rule is absent from perRelation: %+v", read.PerRelation)
			}
			if answer != tc.want {
				t.Fatalf("order=%s perRelation=%q (undecided=%v), independently expected %q (%s)",
					tc.order, answer, read.PerRelationUndecided, tc.want, tc.why)
			}
			if len(read.PerRelationUndecided) != 0 {
				t.Fatalf("undecided relation answers where the mapping reads every absence: %v",
					read.PerRelationUndecided)
			}
		})
	}
}
