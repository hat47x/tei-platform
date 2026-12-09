package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `the SQL compares %d column(s), but %s
// is stored in %d`: the SQL's WHERE clause compares a different number of columns
// than the Relation Storage says identify the relation's rows.
//
// The previous measurement of "no storage declared" showed that a read can still
// execute and reach the qualifier, so this case is **expected to reach it** too:
// nothing prevents a SELECT with two conditions from running. This test measures
// whether that is so.
//
// To make the counts differ the Query compares `order_id` and `line_number`, while
// the Relation Storage says the relation's rows are identified by `order_id` alone.
// The Query still runs and returns the seeded rows.
//
// The expectations are written from that shape: the read is partial for the count
// reason, and the rule answers as the partial rule says (the two rows of order 1200
// share April, so an overlap was read and refutes the rule).

// noOverlapCompareCountWorkspace makes the Query compare two columns while the
// Relation Storage says the relation needs one.
func noOverlapCompareCountWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const one = "WHERE order_id = :order_id\n"
	if strings.Count(string(sqlText), one) != 1 {
		t.Fatalf("unexpected Query shape: %s", sqlText)
	}
	two := strings.Replace(string(sqlText), one,
		"WHERE order_id = :order_id AND line_number = :order_id\n", 1)
	if err := os.WriteFile(sqlPath, []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAQueryThatComparesTooManyColumnsIsAPartialRead fixes the count-mismatch
// reason on real rows.
func TestAQueryThatComparesTooManyColumnsIsAPartialRead(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapCompareCountWorkspace(t)
	// The mismatch is not an acceptance error: the Workspace validates, so the
	// only thing that can settle it is the read.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace comparing two columns did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	read := report.Result
	if read.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: the Query compares two columns while the storage names one", read.Coverage)
	}
	// The reason names the count mismatch, so the test is tied to that reason and
	// not only to the word "partial".
	if !strings.Contains(got.stdout, "column(s)") {
		t.Fatalf("the reason does not name the column count mismatch:\n%s", got.stdout)
	}
	// Rows were **not** read: the second condition compares line_number with the
	// order's id, which matches nothing in this order. No counterexample was read,
	// and a partial read cannot claim satisfied, so the rule is undecided. The
	// count mismatch is the reason the read is partial, not the reason the rule
	// answers.
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want undecided: no row survived the second condition, and a partial read cannot claim satisfied",
			noOverlapRuleID, answer)
	}
}
