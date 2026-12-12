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

// The shipped day comparison had only its lower end: `tei.day.not-before` and
// its row form decide "the day is on or after the deadline". A rule that states
// an UPPER bound — "the day is on or before the cut-off", which is what a
// delivery deadline, a settlement cut-off or a contract end date says — had no
// shipped implementation, so it had to be written as the lower end with the
// operands swapped and read as "the cut-off is not before the day". That names a
// different question about the same two days, and the declaration, the example
// table and the diagnostic all read the bound from the wrong side.
//
// This test decides `tei.day.not-after` (one record) and
// `tei.day.every-not-after` (every row of a relation) on rows real PostgreSQL
// returned. The expectations are written by hand from the seed and the
// operators' meaning, never read back from the run:
//
//	order 2001: shipped_on '2026-03-31', '2026-04-02', '2026-05-01'
//	order 2002: shipped_on '2026-04-01', '2026-03-15'
//
// The rule is "every line was shipped on or before 2026-04-01":
//
//	order 2001 -> 03-31 holds, 04-02 is one day past the cut-off, 05-01 is well
//	              past it, so the relation is refuted and the one-record rule
//	              answers not-satisfied for those two rows and satisfied for the
//	              first.
//	order 2002 -> both days are on or before the cut-off, so the relation holds
//	              and every row answers satisfied.
//
// The boundary is inclusive on both ends: a day equal to the cut-off is not
// after it, just as a day equal to the deadline is not before it.
const dayNotAfterDatabase = "tei_destination_order_e2e"

const dayNotAfterDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.shipped_not_after_april:\n" +
	"  takes value: date\n" +
	"  takes cutoff: date\n" +
	"\n" +
	"operator sales.shipped_before_april:\n" +
	"  takes value: date\n" +
	"  takes cutoff: date\n" +
	"\n" +
	"operator sales.every_shipped_not_after_april:\n" +
	"  takes value: date of each row\n" +
	"  takes cutoff: date\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.some_shipped_after_april:\n" +
	"  takes value: date of each row\n" +
	"  takes cutoff: date\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order_line.shipped_not_after_april:\n" +
	"  sales.order_line.shipped_on is sales.shipped_not_after_april cutoff: 2026-04-01\n" +
	"\n" +
	"rule sales.order_line.shipped_before_april:\n" +
	"  sales.order_line.shipped_on is sales.shipped_before_april cutoff: 2026-04-01\n" +
	"\n" +
	"rule sales.order.lines.every_shipped_not_after_april:\n" +
	"  sales.order_line.shipped_on is sales.every_shipped_not_after_april cutoff: 2026-04-01 per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_shipped_after_april:\n" +
	"  sales.order_line.shipped_on is sales.some_shipped_after_april cutoff: 2026-04-01 per sales.order.lines\n" +
	"```\n"

// dayNotAfterFixture creates the table, seeds the two orders' days, and checks
// that PostgreSQL holds the days this test expects. The check is what keeps the
// expectations tied to the seed rather than to the run.
func dayNotAfterFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read for tei.day.not-after not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != dayNotAfterDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", dayNotAfterDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != dayNotAfterDatabase {
		t.Fatalf("expected %q, got %q: %v", dayNotAfterDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up the disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 2001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 2001, 2, 'B-200', 3, 250, '2026-04-02'),
			(3, 2001, 3, 'C-300', 4, 50,  '2026-05-01'),
			(4, 2002, 1, 'D-400', 5, 10,  '2026-04-01'),
			(5, 2002, 2, 'E-500', 6, 20,  '2026-03-15')
	`); err != nil {
		t.Fatalf("cannot seed the day column: %v", err)
	}
	for _, want := range []struct {
		orderLine int
		day       string
	}{
		{1, "2026-03-31"},
		{2, "2026-04-02"},
		{3, "2026-05-01"},
		{4, "2026-04-01"},
		{5, "2026-03-15"},
	} {
		day := readOrderLineShippedOn(t, db, int64(want.orderLine))
		requireOrderLineShippedOn(t, want.orderLine, day, want.day)
	}
	return buildCLIForLifecycle(t), dsn
}

// dayNotAfterWorkspace copies the reference Workspace, makes its detail Query
// return the day column the Workspace itself declares, and writes the two
// operators, the two rules and the selections over that attribute.
func dayNotAfterWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// `sales.order_line.shippedOn` and its `shipped_on` column are already
	// declared by the reference Workspace, so neither is added here. Only the
	// Query has to return the column: without it the reader reports the
	// attribute as not read, which is a different state from "no value".
	installOrderLineResultColumns(t, root,
		[2]string{"shipped_on", "sales.order_line.shipped_on"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.shipped_not_after_april\n    use: tei.day.not-after\n"+
		"  - operator: sales.shipped_before_april\n    use: tei.day.before\n"+
		"  - operator: sales.every_shipped_not_after_april\n    use: tei.day.every-not-after\n"+
		"  - operator: sales.some_shipped_after_april\n    use: tei.day.some-after\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-day-not-after.tei.md"),
		[]byte(dayNotAfterDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(appContent), anchor,
		anchor+
			"    uses validation sales.order_line.shipped_not_after_april\n"+
			"    uses validation sales.order_line.shipped_before_april\n"+
			"    uses validation sales.order.lines.every_shipped_not_after_april\n"+
			"    uses validation sales.order.lines.some_shipped_after_april\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheDayNotAfterImplementationsDecideRealPostgresRows decides inclusive
// and strict day comparisons on rows real PostgreSQL returned.
func TestTheDayNotAfterImplementationsDecideRealPostgresRows(t *testing.T) {
	binary, dsn := dayNotAfterFixture(t)
	root := dayNotAfterWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the not-after rules did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		oneRecord = "sales.order_line.shipped_not_after_april"
		strict    = "sales.order_line.shipped_before_april"
		rowRule   = "sales.order.lines.every_shipped_not_after_april"
		someRule  = "sales.order.lines.some_shipped_after_april"
	)
	for _, tc := range []struct {
		name      string
		order     string
		rows      int
		perRow    map[string]string
		before    map[string]string
		relation  string
		someAfter string
		why       string
	}{
		{
			name:  "order 2001",
			order: "2001",
			rows:  3,
			perRow: map[string]string{
				// 03-31 is before the cut-off, 04-02 and 05-01 are after it.
				"1": "satisfied",
				"2": "not-satisfied",
				"3": "not-satisfied",
			},
			before: map[string]string{"1": "satisfied", "2": "not-satisfied", "3": "not-satisfied"},
			// Two of the three rows are past their cut-off, so the relation
			// refutes the rule even though one row holds.
			relation:  "not-satisfied",
			someAfter: "satisfied",
			why:       "rows 2 and 3 were shipped after the 2026-04-01 cut-off, which is a witness for 'some row is after'",
		},
		{
			name:      "order 2002",
			order:     "2002",
			rows:      2,
			perRow:    map[string]string{"4": "satisfied", "5": "satisfied"},
			before:    map[string]string{"4": "not-satisfied", "5": "satisfied"},
			relation:  "satisfied",
			someAfter: "not-satisfied",
			why:       "2026-04-01 is on the cut-off (inclusive) and 2026-03-15 is before it, so no row is a witness",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json",
			)
			var report rowScopedProductReport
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
			if len(read.Rows) != tc.rows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.rows)
			}
			for key, want := range tc.perRow {
				rows, ok := read.PerRow[key]
				if !ok {
					t.Fatalf("order %s has no row %s: %+v", tc.order, key, read.PerRow)
				}
				if answer := rows[oneRecord]; answer != want {
					t.Fatalf("order %s row %s %s=%q, independently expected %q (%s)",
						tc.order, key, oneRecord, answer, want, tc.why)
				}
			}
			// The same actual dates distinguish the strict and inclusive rules:
			// row 4 is on the cutoff, so only the inclusive rule holds.
			for key, want := range tc.before {
				if answer := read.PerRow[key][strict]; answer != want {
					t.Fatalf("order %s row %s %s=%q, independently expected %q", tc.order, key, strict, answer, want)
				}
			}
			answer, present := read.PerRelation[rowRule]
			if !present {
				t.Fatalf("the every-not-after rule is absent from perRelation: %+v", read.PerRelation)
			}
			if answer != tc.relation {
				t.Fatalf("order %s perRelation[%s]=%q, independently expected %q (%s)",
					tc.order, rowRule, answer, tc.relation, tc.why)
			}
			// The existential dual, answered from the same rows in the same
			// read. Its expectation is the mirror of the universal rule's: a
			// relation with a late line witnesses "some row is after the
			// cut-off", and one with no late line refutes it.
			someAnswer, present := read.PerRelation[someRule]
			if !present {
				t.Fatalf("the some-after rule is absent from perRelation: %+v", read.PerRelation)
			}
			if someAnswer != tc.someAfter {
				t.Fatalf("order %s perRelation[%s]=%q, independently expected %q (%s)",
					tc.order, someRule, someAnswer, tc.someAfter, tc.why)
			}
			if len(read.PerRelationUndecided) != 0 {
				t.Fatalf("undecided answers where every row was read: %v", read.PerRelationUndecided)
			}
		})
	}
}
