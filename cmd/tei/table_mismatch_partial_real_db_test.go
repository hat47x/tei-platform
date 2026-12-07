package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// QualifyHeaderDetailCoverage has a reason `the SQL reads %s, but %s is stored in
// %s`: the realization exists, the SQL shape is a plain read, but the table it
// reads is not the table the persistence mapping stores the Data in.
//
// The previous round recorded this one as the case most likely to be **reachable**,
// because unlike a missing or duplicate realization the Query can still run:
// nothing prevents executing a SELECT against another table when that table
// exists. This test measures whether that is so.
//
// To make execution succeed the other table has to exist in the database, so the
// fixture creates `public.order_lines_archive` with the same columns. Without it
// the read fails at execution and the coverage qualifier is never reached — the
// same stop the missing-realization case has, for an unrelated reason.
//
// The expectation is written from that shape: the read is partial for the
// table-mismatch reason, and the rule answers as the partial rule says.
//   - an overlap was read  -> not-satisfied (a seen counterexample settles it)
//   - no overlap was read  -> undecided (a partial read cannot claim satisfied)

const tableMismatchArchive = "public.order_lines_archive"

// noOverlapTableMismatchWorkspace points the detail Query at another table while
// the persistence mapping still stores the Data in public.order_lines.
func noOverlapTableMismatchWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const stored = "FROM public.order_lines"
	if strings.Count(string(sqlText), stored) != 1 {
		t.Fatalf("unexpected Query: %s", sqlText)
	}
	moved := replaceOnce(t, string(sqlText), stored, "FROM "+tableMismatchArchive)
	if err := os.WriteFile(sqlPath, []byte(moved), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// createArchiveTable makes the other table exist, so the read can execute and the
// coverage qualifier can be reached. The columns mirror order_lines.
func createArchiveTable(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec("drop table if exists " + tableMismatchArchive); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table ` + tableMismatchArchive + ` (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3),
		unit_price numeric(12,2),
		shipped_on date,
		period_start date,
		period_end date
	)`); err != nil {
		t.Fatalf("cannot create %s: %v", tableMismatchArchive, err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists " + tableMismatchArchive) })
}

// TestAQueryReadingAnotherTableIsAPartialRead fixes the table-mismatch reason on
// real rows: the read executes but covers a table the mapping does not store the
// Data in, so it is partial.
func TestAQueryReadingAnotherTableIsAPartialRead(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	createArchiveTable(t, db)
	// The other table's rows are the source of the expectations. Order 1400 holds
	// two rows whose periods share a day; every other order holds none, so the
	// read finds no counterexample there.
	if _, err := db.Exec(`insert into ` + tableMismatchArchive + `
			(order_line_id, order_id, line_number, item_code, quantity, unit_price,
			 shipped_on, period_start, period_end)
		values
			(1, 1400, 1, 'M-100', 1, 10, null, '2026-04-01', '2026-04-30'),
			(2, 1400, 2, 'M-100', 1, 20, null, '2026-04-15', '2026-05-31')
	`); err != nil {
		t.Fatalf("cannot seed %s: %v", tableMismatchArchive, err)
	}
	var archiveRows, archiveOverlapping int
	if err := db.QueryRow(`select
			(select count(*) from `+tableMismatchArchive+` where order_id = 1400),
			(select count(*) from `+tableMismatchArchive+` where order_id = 1300)
		from `+tableMismatchArchive+` limit 1`).Scan(&archiveRows, &archiveOverlapping); err != nil {
		t.Fatal(err)
	}
	if archiveRows != 2 || archiveOverlapping != 0 {
		t.Fatalf("the seeded rows state 1400=%d 1300=%d, not 2/0", archiveRows, archiveOverlapping)
	}
	root := noOverlapTableMismatchWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace reading another table did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "no rows are read", order: "1300",
			answer: "undecided",
			why:    "the other table holds no row for this order, so no counterexample was read and a partial read cannot claim satisfied",
		},
		{
			name: "an overlap is read", order: "1400",
			answer: "not-satisfied",
			why:    "the other table holds two rows of this order whose periods share a day, and a counterexample that was read settles the rule whatever else is unknown",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			// The read executed against a different table than the mapping names.
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial: the SQL reads %s", read.Coverage, tableMismatchArchive)
			}
			// The coverage reason is a field of the full report, not of the
			// row-scoped view. Checking it keeps the test tied to the
			// table-mismatch reason and not only to the word "partial".
			if !strings.Contains(got.stdout, "is stored in") {
				t.Fatalf("the reason does not name the table mismatch:\n%s", got.stdout)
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
			}
		})
	}
}
