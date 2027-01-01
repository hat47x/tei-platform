package main

import (
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// relationUniqueRuleID is the reference Workspace's relation-wide uniqueness
// rule: no two order lines share a line number.
const relationUniqueRuleID = "sales.order.lines.line_number_unique"

// TestTheGeneratedApplicationAgreesWithTheViewOnRelationUnique reads the same
// rows through the view and the generated application. Order 1210 holds two
// lines with line number 1 (a counterexample); 1211 holds 1 and 2.
func TestTheGeneratedApplicationAgreesWithTheViewOnRelationUnique(t *testing.T) {
	cliBinary, dsn := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the relation rules did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the disposable database: %v", err)
	}
	defer db.Close()
	for _, row := range []struct {
		id, order, line int
	}{
		{100, 1210, 1},
		{101, 1210, 1},
		{102, 1211, 1},
		{103, 1211, 2},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'M-100', 1, 10)`, row.id, row.order, row.line); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	for _, tc := range []struct {
		order, state string
	}{
		{"1210", "not-satisfied"},
		{"1211", "satisfied"},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		if answer := read.PerRelation[relationUniqueRuleID]; answer != tc.state {
			t.Fatalf("order %s view %s=%q, independently expected %q",
				tc.order, relationUniqueRuleID, answer, tc.state)
		}
		if reason, held := read.PerRelationUndecided[relationUniqueRuleID]; held {
			t.Fatalf("order %s decided answer is also undecided (%q)", tc.order, reason)
		}
	}

	application := buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		relationUniqueRuleID)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	for _, tc := range []struct {
		order, state string
	}{
		{"1210", "not-satisfied"},
		{"1211", "satisfied"},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		if body.Answers[relationUniqueRuleID] != tc.state {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, relationUniqueRuleID, body.Answers[relationUniqueRuleID], tc.state, body.Answers, body.Reasons)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answer carries reasons: %v", tc.order, body.Reasons)
		}
	}
}

var rsRelationRules = []string{relationUniqueRuleID}
