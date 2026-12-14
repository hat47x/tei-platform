package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The number existential duals decided on partly read relations
// (cmd/tei/number_duals_partial_real_db_test.go) cover `some-zero`,
// `some-below`, `some-above` and `some-outside`. `some-negative` was shipped in
// the same round and has a complete-coverage test
// (cmd/tei/every_non_negative_real_db_test.go), but no partial one, so its
// partial path is the remaining unverified case of that type.
//
// This test reuses the every-non-negative Workspace and the same rows, and
// makes the read partial by removing the `covers sales.order.lines`
// declaration: the same Query returns the same rows, but nothing states that
// they are every line of the order.
//
// The rule is the duality's witness side: a row that was read and holds a
// value below zero settles "some row is negative" whatever else is unknown. A
// read that saw no such row cannot settle it, because an unread row may hold
// one. Zero is not a witness — the rule asks for "negative", not "not
// positive".
//
// The expectations are written from the seed's amounts and the operator's
// meaning, not read back from the run:
//
//	 order 1050: amounts 10, 0, 2.5 -> none is below zero
//	   some-negative: no negative was read, and a partly read relation cannot
//	                  say none is                          -> undecided
//	 order 1051: amounts 10, -0.01  -> one row is below zero
//	   some-negative: -0.01 was read, which is a witness   -> satisfied
//
// The two orders separate the two behaviours: one has a witness, the other
// has none while a zero is present (so a mistaken "not positive" reading
// would show up as a wrong answer rather than as an equal one).

func TestNumberSomeNegativeDecidesPartialReadsFromPostgres(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL some-negative partial read not run")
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
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 1050, 1, 'A-100', 2, 10),
		(2, 1050, 2, 'B-200', 0, 0),
		(3, 1050, 3, 'C-300', 1, 2.5),
		(4, 1051, 1, 'A-100', 2, 10),
		(5, 1051, 2, 'B-200', 1, -0.01)`); err != nil {
		t.Fatalf("cannot insert the amount rows: %v", err)
	}
	// The seed is the source of the expectations; a change to it shows up as a
	// wrong expectation rather than as a silently different read.
	var order1050Negative, order1051Negative int
	if err := db.QueryRow(`select
			count(*) filter (where order_id = 1050 and unit_price < 0),
			count(*) filter (where order_id = 1051 and unit_price < 0)
		from public.order_lines`).Scan(&order1050Negative, &order1051Negative); err != nil {
		t.Fatal(err)
	}
	if order1050Negative != 0 || order1051Negative != 1 {
		t.Fatalf("the seeded rows state order 1050 negative=%d, order 1051 negative=%d, not 0/1",
			order1050Negative, order1051Negative)
	}

	binary := buildCLIForLifecycle(t)
	root := nonNegativeWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the some-negative rule: %s%s",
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
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace without the covers declaration did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const someRule = "sales.order.lines.some_amount_negative"
	for _, tc := range []struct {
		name     string
		order    string
		wantRows int
		answer   string
		why      string
	}{
		{
			name: "order 1050", order: "1050", wantRows: 3,
			answer: "undecided",
			why:    "10, 0 and 2.5 were read and none is below zero, so no read row is a witness; a partly read relation cannot say none is",
		},
		{
			name: "order 1051", order: "1051", wantRows: 2,
			answer: "satisfied",
			why:    "-0.01 was read, which is a witness; the unread part cannot remove it",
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
			if len(read.Rows) != tc.wantRows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.wantRows)
			}
			answer, present := read.PerRelation[someRule]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", someRule, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", someRule, answer, tc.answer, tc.why)
			}
			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[someRule]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s undecided=%v, want reason relation-partially-read",
						someRule, read.PerRelationUndecided)
				}
			} else if reason, held := read.PerRelationUndecided[someRule]; held {
				t.Fatalf("%s is also reported undecided (%q): %+v", someRule, reason, read.PerRelationUndecided)
			}
		})
	}
}
