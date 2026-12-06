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

// The existential presence rules were decided on real PostgreSQL rows with the
// read covering the whole relation (`coverage: complete`). The partial side — a
// read that may not have every row — was decided only in synthetic tests, so
// the claim that an existential answer behaves the same way on a partly read
// relation was never observed on rows a database returned for this type.
//
// This test reuses the presence existential rows and Workspace, and makes the
// read partial the one way the product offers: removing the
// `covers sales.order.lines` declaration from the binding. Without it the same
// Query reads the same rows, but nothing states that they are every line of the
// order, so the coverage stays partial.
//
// The expectations are written from the seed and the rules' meaning, not read
// back from the run:
//
//	order 1041: unit_price NULL, 0
//	  - some (confirms):  the priced line is a witness, and a witness that was
//	                      read settles the rule however much was read: satisfied
//	  - every (refutes):  the NULL line is a counterexample, so it settles the
//	                      rule too: not-satisfied
//	  - some-absent:      the NULL line is a witness: satisfied
//	  - every-absent:     the priced line is a counterexample: not-satisfied
//	order 1042: unit_price NULL, NULL
//	  - some (confirms):  no line holds a price, and a partial read cannot say
//	                      that no line anywhere holds one: undecided
//	  - every (refutes):  both lines hold none, so counterexamples were read:
//	                      not-satisfied
//	  - some-absent:      the NULL lines are witnesses: satisfied
//	  - every-absent:     no line holds a price and the read is partial, so
//	                      "every line holds none" cannot be claimed: undecided
//
// Order 1042 is the case that separates the two behaviours: the counterexample
// statement settles its rules, the witness statement cannot settle the mirror.
func TestExistentialPresenceRulesDecidePartialReadsFromPostgres(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL partial presence read not run")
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
	createOrderLinesTable(t, db, orderLinesTableSpec{UnitPriceNullable: true})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
		values
			(1, 1041, 1, 'A-100', 2, null),
			(2, 1041, 2, 'B-200', 3, 0),
			(3, 1042, 1, 'A-100', 1, null),
			(4, 1042, 2, 'B-200', 4, null)
		`); err != nil {
		t.Fatalf("cannot seed the detail rows: %v", err)
	}
	// The states the expectations are read from are counted in SQL first, so a
	// mistake in the seed fails here rather than as a wrong expectation.
	var order1041Rows, order1041Priced, order1042Rows, order1042Priced int
	if err := db.QueryRow(`select
			count(*) filter (where order_id = 1041),
			count(*) filter (where order_id = 1041 and unit_price is not null),
			count(*) filter (where order_id = 1042),
			count(*) filter (where order_id = 1042 and unit_price is not null)
		from public.order_lines`).Scan(&order1041Rows, &order1041Priced, &order1042Rows, &order1042Priced); err != nil {
		t.Fatal(err)
	}
	if order1041Rows != 2 || order1041Priced != 1 || order1042Rows != 2 || order1042Priced != 0 {
		t.Fatalf("the seeded rows state order 1041 rows=%d priced=%d, order 1042 rows=%d priced=%d, not 2/1/2/0",
			order1041Rows, order1041Priced, order1042Rows, order1042Priced)
	}

	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	installExistentialRowPresenceRule(t, root)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the existential row-presence rules did not validate: %s%s",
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
		some        = "sales.order.lines.some_price_stated"
		every       = "sales.order.lines.every_price_stated"
		someAbsent  = "sales.order.lines.some_price_missing"
		everyAbsent = "sales.order.lines.every_price_missing"
	)
	for _, tc := range []struct {
		order       string
		rows        int
		some        string
		every       string
		someAbsent  string
		everyAbsent string
		undecided   []string
		why         string
	}{
		{
			order: "1041", rows: 2,
			some: "satisfied", every: "not-satisfied",
			someAbsent: "satisfied", everyAbsent: "not-satisfied",
			why: "a witness and a counterexample were both read, so each of the four rules is settled however much was read",
		},
		{
			order: "1042", rows: 2,
			some: "undecided", every: "not-satisfied",
			someAbsent: "satisfied", everyAbsent: "undecided",
			undecided: []string{some, everyAbsent},
			why:       "the counterexamples settle the refuting rules, but the witness rules cannot claim what an unread row might hold",
		},
	} {
		t.Run("order_"+tc.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("order=%s: CLI failed: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil {
				t.Fatalf("order=%s: the report carried no result", tc.order)
			}
			// The read is partial because the covers declaration was removed.
			if read.Coverage != "partial" {
				t.Fatalf("order=%s: coverage=%q, want partial (the covers declaration was removed)", tc.order, read.Coverage)
			}
			for _, want := range []struct {
				rule, answer string
			}{
				{some, tc.some}, {every, tc.every},
				{someAbsent, tc.someAbsent}, {everyAbsent, tc.everyAbsent},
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
					t.Fatalf("order=%s: %s is absent from perRelation: %+v", tc.order, want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s: %s=%q, independently expected %q (%s)", tc.order, want.rule, answer, want.answer, tc.why)
				}
			}
		})
	}
}
