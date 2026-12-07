//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The existential operators were decided on real PostgreSQL rows with the read
// covering the whole relation (`coverage: complete`). The partial side — a read
// that may not have every row — was decided only in synthetic tests, so the
// claim that an existential answer behaves the same way on a partly read
// relation was never observed on rows a database returned.
//
// This test reuses the number existential duals' rows and Workspace, and makes
// the read partial the one way the product offers: removing the
// `covers sales.order.lines` declaration from the binding. Without it the same
// Query reads the same rows, but nothing states that they are every line of the
// order, so the coverage stays partial.
//
// The expectations are written from the seed and the operators' meaning, not
// read back from the run:
//
//	order 1090: amounts 10, 0, 20 (all read; the seed check below confirms it)
//	  - some-zero:      a zero was read, so the witness settles it: satisfied
//	  - some-below:     0 < 5 was read, so the witness settles it: satisfied
//	  - some-above:     20 > 15 was read, so the witness settles it: satisfied
//	  - some-outside:   0 < 5 was read, so the witness settles it: satisfied
//	order 1091: amounts 10, 20 (all read; partial coverage nonetheless)
//	  - some-zero:      no zero anywhere read; a partial read cannot say none
//	                    exists: undecided (relation-partially-read)
//	  - some-below:     nothing below 5 was read: undecided for the same reason
//	  - some-above:     20 > 15 was read, so the witness settles it: satisfied
//	  - some-outside:   20 > 15 was read, so the witness settles it: satisfied
//
// The two orders are the pair that separates the two behaviours: 1090 has a
// witness for all four operators, 1091 has witnesses for only two of them.
const partialExistentialDatabase = "tei_destination_order_e2e"

func TestNumberExistentialDualsDecidePartialReadsFromPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL partial existential read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != partialExistentialDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", partialExistentialDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != partialExistentialDatabase {
		t.Fatalf("expected %q, got %q: %v", partialExistentialDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
		values
			(1, 1090, 1, 'A-100', 1, 10),
			(2, 1090, 2, 'B-200', 1, 0),
			(3, 1090, 3, 'C-300', 1, 20),
			(4, 1091, 1, 'A-100', 1, 10),
			(5, 1091, 2, 'B-200', 1, 20)
	`); err != nil {
		t.Fatalf("cannot seed the amount rows: %v", err)
	}
	// The seeded values are the source of the expectations below. Reading them
	// back here keeps the expectations tied to the seed rather than to the run.
	var zeros, belowFive, aboveFifteen int
	if err := db.QueryRow(`select
			count(*) filter (where unit_price = 0),
			count(*) filter (where unit_price < 5),
			count(*) filter (where unit_price > 15)
		from public.order_lines`).Scan(&zeros, &belowFive, &aboveFifteen); err != nil {
		t.Fatal(err)
	}
	if zeros != 1 || belowFive != 1 || aboveFifteen != 2 {
		t.Fatalf("the seeded rows state zeros=%d below5=%d above15=%d, not 1/1/2",
			zeros, belowFive, aboveFifteen)
	}

	binary := buildCLIForLifecycle(t)
	root := numberDualWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the number dual rules: %s%s",
			validated.stdout, validated.stderr)
	}

	// Removing the `covers` declaration is the only change: the same Query
	// reads the same rows, but nothing states that they are every line.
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

	const (
		someZero    = "sales.order.lines.some_amount_zero"
		someBelow   = "sales.order.lines.some_amount_below_floor"
		someAbove   = "sales.order.lines.some_amount_above_limit"
		someOutside = "sales.order.lines.some_amount_outside_range"
	)
	for _, tc := range []struct {
		order          string
		rows           int
		zero, below    string
		above, outside string
		undecidedRules []string
		why            string
	}{
		{
			order: "1090", rows: 3,
			zero: "satisfied", below: "satisfied", above: "satisfied", outside: "satisfied",
			why: "a witness was read for each of the four questions, so the answer is decided however much was read",
		},
		{
			order: "1091", rows: 2,
			zero: "undecided", below: "undecided", above: "satisfied", outside: "satisfied",
			undecidedRules: []string{someZero, someBelow},
			why:            "no witness was read for zero and below, and a partial read cannot say none exists anywhere",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil {
				t.Fatalf("the report carries no result: %+v", report)
			}
			// The read is partial because the declaration was removed.
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial (the covers declaration was removed)", read.Coverage)
			}
			for _, want := range []struct {
				rule, answer string
			}{
				{someZero, tc.zero}, {someBelow, tc.below},
				{someAbove, tc.above}, {someOutside, tc.outside},
			} {
				if want.answer == "undecided" {
					reason, undecided := read.PerRelationUndecided[want.rule]
					if !undecided {
						t.Fatalf("order=%s %s answered %q, independently expected undecided (%s): perRelation=%v undecided=%v",
							tc.order, want.rule, read.PerRelation[want.rule], tc.why, read.PerRelation, read.PerRelationUndecided)
					}
					if !strings.Contains(reason, "relation-partially-read") {
						t.Fatalf("order=%s %s stayed undecided for %q, want the partial-read reason: %q",
							tc.order, want.rule, tc.why, reason)
					}
					continue
				}
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("%s is absent from perRelation: %+v", want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
						tc.order, want.rule, answer, read.PerRelationUndecided, want.answer, tc.why)
				}
			}
		})
	}
}
