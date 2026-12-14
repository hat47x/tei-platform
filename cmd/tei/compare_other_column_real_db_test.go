package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `the SQL does not compare column %s,
// which stores %s of %s`: the count of compared columns equals the count of stored
// components (so the count check passes), but the SQL compares a different column
// than the storage names. The two checks are different questions — "how many" and
// "which ones" — and this test reaches the second by keeping the first satisfied.
//
// The Query's WHERE is moved from `order_id` to `line_number`, so one column is
// compared and one component is stored, but they are not the same column.
//
// The read still executes: the Query takes the parameter the binding supplies, and
// the mismatch is between the SQL's condition and the storage declaration.
//
// The expectation is written from that shape: the read is partial for the
// does-not-compare reason. Its rule answer depends on what came back, and
// `line_number = <order id>` matches no row of order 1200, so no counterexample
// was read and a partial read cannot claim satisfied.

// noOverlapCompareOtherColumnWorkspace moves the Query's WHERE to another column,
// keeping the number of conditions equal to the number of stored components.
func noOverlapCompareOtherColumnWorkspace(t *testing.T) string {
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
	other := strings.Replace(string(sqlText), one, "WHERE line_number = :order_id\n", 1)
	if err := os.WriteFile(sqlPath, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAQueryThatComparesAnotherColumnIsAPartialRead fixes the does-not-compare
// reason on real rows. This is the last of the qualifier's reasons to be classified.
func TestAQueryThatComparesAnotherColumnIsAPartialRead(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapCompareOtherColumnWorkspace(t)
	// The counts agree, so the count check passes; only the read can report that
	// the columns differ.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace comparing another column did not validate: %s%s",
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
		t.Fatalf("coverage=%q, want partial: the Query compares a column the storage does not name", read.Coverage)
	}
	// The reason names the column the storage declares, so the test is tied to
	// that reason and not only to the word "partial".
	if !strings.Contains(got.stdout, "does not compare column") {
		t.Fatalf("the reason does not name the column the SQL fails to compare:\n%s", got.stdout)
	}
	// `line_number = <order id>` matches no row of this order, so nothing was read
	// and a partial read cannot claim satisfied.
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want undecided: no row survived the condition and a partial read cannot claim satisfied",
			noOverlapRuleID, answer)
	}
}
