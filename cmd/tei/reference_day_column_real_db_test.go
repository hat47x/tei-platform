package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5 names the next product change: read the reference
// Workspace's calendar-day column from real PostgreSQL rows, so a `date`
// operator is decided from the product's own reference data.
//
// The reference Workspace already declares `sales.order_line.shippedOn` of type
// `std.date`, so this test declares no attribute. It states how the column is
// stored (`installOrderLinePersistenceColumns`, because the reference
// persistence does not map `shipped_on` and the read is refused with
// CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED otherwise), writes the
// operator, the rule over that declared attribute, and the implementation
// selection (`installDayRule`), and then reads order 1001 from a table this
// test creates itself.
//
// The table is created by hand rather than by `tei desired-schema`, because the
// generated DDL types `shipped_on` as `varchar`; a day is only read as a day
// from a `date` column.
//
// What this test fixes, on rows whose day comes from a real `date` column:
//
//   - the calendar day the reference Workspace declares is read as a day, so
//     `tei.day.not-before` answers from the dates PostgreSQL returned;
//   - a row dated before the bound is not-satisfied, a row on the bound is
//     satisfied, and a row dated after the bound is satisfied as well: the
//     column itself decides all three.
//
// The expectation is stated from the seed, not from what the run returns.
func TestAReferenceCalendarDayColumnDecidesRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read of the reference calendar-day column not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	// `shipped_on` is `date`, not `timestamp`: a moment in time is not a day
	// until the reader is told which zone to read it in, so a timestamp column
	// would be refused rather than read as a day.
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
	// Three rows of one order: one day before the bound, one on it, one after
	// it. The third row is what this test adds over a two-row seed: a day later
	// than the bound is also not before it, and that answer is the column's.
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0, '2026-05-01')
	`); err != nil {
		t.Fatalf("cannot seed the day column: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	var shipped []string
	rows, err := db.Query("select to_char(shipped_on, 'YYYY-MM-DD') from public.order_lines where order_id = 1001 order by order_line_id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			t.Fatal(err)
		}
		shipped = append(shipped, day)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	_ = rows.Close()
	if len(shipped) != 3 || shipped[0] != "2026-03-31" || shipped[1] != "2026-04-01" || shipped[2] != "2026-05-01" {
		t.Fatalf("the seeded column reads %v, not the three days this test expects", shipped)
	}

	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The reference persistence does not store `shipped_on`, so the column the
	// Query returns would be refused as not persisted.
	installOrderLinePersistenceColumns(t, root,
		[2]string{"shipped_on", "sales.order_line.shipped_on"},
	)
	// The operator, the rule over the declared attribute, and the shipped
	// `tei.day.not-before` implementation.
	installDayRule(t, root)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the reference Workspace carrying the day rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order_line.shipped_not_before_april"
	read, err := readDayRows(t, binary, root, "1001")
	if err != nil {
		t.Fatalf("the day read failed: %v", err)
	}
	if read.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete", read.Coverage)
	}
	// 2026-03-31 is before 2026-04-01, so the rule is not-satisfied there;
	// 2026-04-01 is not before itself, so it is satisfied; 2026-05-01 is after
	// the bound, so it is satisfied too. The bound is a constant, so the column
	// is the only thing that differs between the rows.
	for index, want := range []string{"not-satisfied", "satisfied", "satisfied"} {
		row := strconv.Itoa(index + 1)
		answer, present := read.PerRow[row][ruleID]
		if !present {
			t.Fatalf("row %s carries no answer for %s: %+v", row, ruleID, read.PerRow)
		}
		if answer != want {
			t.Fatalf("%s on row %s=%q, want %q: the column holds %s",
				ruleID, row, answer, want, shipped[index])
		}
	}
}
