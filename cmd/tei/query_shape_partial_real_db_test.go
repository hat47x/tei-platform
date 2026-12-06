package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The design record §15.5 named `LIMIT` as the second way a read becomes
// partial. It is one of the SQL shapes the matcher refuses: internal/driver's
// TestAQueryThatMayDropALineIsPartial lists "a limit", "an offset", "a fetch",
// "distinct" and "a union" together. Only `LIMIT` was taken to real rows
// (cmd/tei/limit_partial_real_db_test.go); the other four were decided only by
// parsing the SQL text, so no database ever returned rows for them.
//
// The claim they share is that the *text* can drop a row the relation holds,
// whether or not it happened to on this read. This test runs each of them
// against PostgreSQL and checks both halves: the read is partial, and the rule
// answers from the rows that actually came back.
//
// The expectations are written from the seeded rows and the rules' meaning, not
// read back from the run.

// noOverlapShapeWorkspace puts the given clause into the detail Query before its
// semicolon. `before` is inserted between `ORDER BY line_number, order_line_id`
// and `;`, and `leading` replaces the SELECT list's opening word when a clause
// has to go before the columns (`DISTINCT`).
func noOverlapClauseWorkspace(t *testing.T, trailing string) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const tail = "ORDER BY line_number, order_line_id;"
	if strings.Count(string(sqlText), tail) != 1 {
		t.Fatalf("unexpected Query tail: %s", sqlText)
	}
	clause := "ORDER BY line_number, order_line_id"
	if trailing != "" {
		clause += " " + trailing
	}
	edited := replaceOnce(t, string(sqlText), tail, clause+";")
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapDistinctWorkspace puts DISTINCT on the SELECT, which the matcher
// refuses because a DISTINCT can return fewer rows than the table holds even
// when no two rows are equal on the selected columns today.
func noOverlapDistinctWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const head = "SELECT\n"
	if strings.Count(string(sqlText), head) != 1 {
		t.Fatalf("unexpected Query head: %s", sqlText)
	}
	edited := replaceOnce(t, string(sqlText), head, "SELECT DISTINCT\n")
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestQueryShapesThatMayDropARowArePartialOnRealRows fixes the shapes the matcher
// refuses, on rows PostgreSQL returned. Each subtest states the clause, the
// coverage it must produce, and the answer the rule must give from the rows that
// came back.
func TestQueryShapesThatMayDropARowArePartialOnRealRows(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	for _, tc := range []struct {
		name   string
		build  func(*testing.T) string
		order  string
		rows   int
		answer string
		why    string
	}{
		{
			name: "an offset", build: func(t *testing.T) string { return noOverlapClauseWorkspace(t, "OFFSET 1") },
			order: "1200", rows: 1,
			answer: "undecided",
			why:    "OFFSET 1 keeps one row; a single row shows no pair to compare and a partial read cannot deny an overlap",
		},
		{
			name: "a fetch", build: func(t *testing.T) string { return noOverlapClauseWorkspace(t, "FETCH FIRST 1 ROWS ONLY") },
			order: "1200", rows: 1,
			answer: "undecided",
			why:    "FETCH FIRST 1 keeps one row, the same as OFFSET for this purpose",
		},
		{
			name: "distinct", build: noOverlapDistinctWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "the two rows differ, so DISTINCT keeps both and their periods still share April; a seen overlap settles the rule whatever the coverage",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := tc.build(t)
			if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
				t.Fatalf("the Workspace carrying %q did not validate: %s%s", tc.name, validated.stdout, validated.stderr)
			}
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			// The clause is what makes the read partial, whether or not it
			// happened to keep fewer rows on this read.
			if read.Coverage != "partial" {
				t.Fatalf("%s: coverage=%q, want partial", tc.name, read.Coverage)
			}
			if len(read.Rows) != tc.rows {
				t.Fatalf("%s: rows=%d, want %d", tc.name, len(read.Rows), tc.rows)
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s: %s is absent from perRelation: %+v", tc.name, noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s: %s=%q, independently expected %q (%s)", tc.name, noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[noOverlapRuleID]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s: undecided=%v, want reason relation-partially-read", tc.name, read.PerRelationUndecided)
				}
			}
		})
	}
}
