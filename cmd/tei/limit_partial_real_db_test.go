package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The design record (plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_
// DECISION_2026-11.md §15.5) names two ways a read can be partial and asks for
// both "実DBの行で" — on rows a database returned:
//
//	"complete と partial（`covers some`/`LIMIT`）の両方を実DBの行で ... 照合する"
//
// `covers some` was closed by the test beside this one. `LIMIT` was decided only
// by parsing the SQL text: internal/driver's TestAQueryThatMayDropALineIsPartial
// lists "a limit" among the statements that make a read partial, and no
// `cmd/tei` test puts a LIMIT in a Query that actually runs (measured: searching
// the real-PostgreSQL test files for `LIMIT` finds nothing).
//
// The SQL text being partial is one claim; the rows being fewer is another. This
// test runs a LIMIT against PostgreSQL and checks both: the read is partial, and
// the rows the Query returned are the ones the LIMIT kept, so the rule answers
// from fewer rows than the relation holds.
//
// The expectations are written from the seeded rows and the rules' meaning, not
// read back from the run.

// noOverlapLimitWorkspace puts `ORDER BY ... LIMIT 1` on the detail Query, so
// PostgreSQL returns one row of the order instead of all of them while the
// binding still declares `covers`.
func noOverlapLimitWorkspace(t *testing.T, limit string) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	// The reference Query ends with `ORDER BY line_number, order_line_id;`.
	// The LIMIT goes before the semicolon.
	const tail = "ORDER BY line_number, order_line_id;"
	if strings.Count(string(sqlText), tail) != 1 {
		t.Fatalf("unexpected Query tail: %s", sqlText)
	}
	limited := replaceOnce(t, string(sqlText), tail,
		"ORDER BY line_number, order_line_id LIMIT "+limit+";")
	if err := os.WriteFile(sqlPath, []byte(limited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestALimitedQueryIsPartialAndKeepsFewerRows fixes the `LIMIT` side on real
// rows: the read is partial, and the answer is read off the rows the LIMIT kept.
func TestALimitedQueryIsPartialAndKeepsFewerRows(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	// Order 1200 holds two rows whose periods share April. With LIMIT 1 only the
	// first row is returned, so no pair of rows can be compared and the rule
	// cannot see the overlap even though the table holds it.
	root := noOverlapLimitWorkspace(t, "1")
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose Query carries a LIMIT did not validate: %s%s",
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
	// The LIMIT is what makes the read partial even though the binding still
	// says `covers`: the SQL can drop a row the relation holds.
	if read.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: the Query carries a LIMIT", read.Coverage)
	}
	// The rows PostgreSQL returned are the ones the LIMIT kept. Order 1200 holds
	// two rows; LIMIT 1 leaves one.
	if len(read.Rows) != 1 {
		t.Fatalf("rows=%d, want the one row the LIMIT kept", len(read.Rows))
	}
	// With one row there is no pair to compare, so the overlap the table holds
	// cannot be seen, and a partly read relation cannot be called satisfied
	// either. The rule is undecided, and says why.
	answer, present := read.PerRelation[noOverlapRuleID]
	if !present {
		t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
	}
	if answer != "undecided" {
		t.Fatalf("%s=%q, want undecided: one row cannot show an overlap and a partial read cannot deny one",
			noOverlapRuleID, answer)
	}
	reason, held := read.PerRelationUndecided[noOverlapRuleID]
	if !held || !strings.HasPrefix(reason, "relation-partially-read") {
		t.Fatalf("%s undecided=%v, want reason relation-partially-read", noOverlapRuleID, read.PerRelationUndecided)
	}
}

// TestALimitThatKeepsBothRowsStillReadsPartly keeps the two claims apart: with a
// LIMIT wide enough to keep every row, the rows are all there but the SQL can
// still drop a row the relation holds, so the read stays partial. A test that
// only counted rows would call this complete.
func TestALimitThatKeepsBothRowsStillReadsPartly(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapLimitWorkspace(t, "2")
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose Query carries a LIMIT did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if read.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: a LIMIT that happened to keep both rows is still a LIMIT", read.Coverage)
	}
	if len(read.Rows) != 2 {
		t.Fatalf("rows=%d, want the two rows the LIMIT kept", len(read.Rows))
	}
	// Both rows were returned and their periods share April, so the overlap is
	// seen and refutes the rule. Seeing it settles the rule even though the read
	// is partial — the same asymmetry the `covers some` test fixes.
	answer := read.PerRelation[noOverlapRuleID]
	if answer != "not-satisfied" {
		t.Fatalf("%s=%q, want not-satisfied: both rows were returned and overlap", noOverlapRuleID, answer)
	}
}
