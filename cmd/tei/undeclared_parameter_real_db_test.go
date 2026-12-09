package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `parameter %s is not an input of %s`:
// the SQL compares a column with a parameter the realization does not declare as
// its input. The synthetic test decides it by calling the qualifier directly.
//
// **Forecast, then measured.** Running the CLI by hand on this Workspace made every
// read fail at execution (the hand-run environment lacks the resources a read
// needs), which would have been recorded as "unreachable". The previous rounds
// showed that mistake: going through noOverlapFixture reaches the qualifier where
// a hand run does not. This test therefore measures through the fixture, and the
// measurement is that the reason **is not reached** either: validation accepts the
// undeclared parameter (`ok`), but the read fails at execution before the coverage
// is qualified, because the Query cannot be run with a parameter nobody bound.
//
// The expectation is written from that shape: the read stops at execution, and no
// coverage is reported.
//
// The Relationship Storage component count is why the *other* count-mismatch route
// (adding a second WHERE condition) could not be used here: a component may only
// name a relation-source attribute, and the reference mapping stores only one, so
// adding a second would duplicate a column the mapping already maps (measured:
// INVALID_PERSISTENCE_RELATION_STORAGE).

// noOverlapUndeclaredParameterWorkspace renames the Query's parameter, so it matches
// no `input` line of the realization.
func noOverlapUndeclaredParameterWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const declared = "WHERE order_id = :order_id\n"
	if strings.Count(string(sqlText), declared) != 1 {
		t.Fatalf("unexpected Query shape: %s", sqlText)
	}
	undeclared := strings.Replace(string(sqlText), declared, "WHERE order_id = :order_no\n", 1)
	if err := os.WriteFile(sqlPath, []byte(undeclared), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAUndeclaredParameterStopsTheReadAtExecution fixes where the undeclared-parameter
// case is stopped.
func TestAUndeclaredParameterStopsTheReadAtExecution(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapUndeclaredParameterWorkspace(t)
	// Validation accepts the renamed parameter: it is a read-time problem, not
	// an acceptance one.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace with an undeclared parameter did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code == 0 {
		t.Fatalf("the read answered although the Query names a parameter nobody binds: %+v", report.Result)
	}
	// The read stops at execution, before the coverage is qualified.
	if !strings.Contains(got.stdout, "VIEW_EXECUTION_FAILED") {
		t.Fatalf("the read was refused by another stage, not execution:\n%s", got.stdout)
	}
	if strings.Contains(got.stdout, "\"partial\"") {
		t.Fatalf("the read was reported partial, so the coverage qualifier was reached:\n%s", got.stdout)
	}
}
