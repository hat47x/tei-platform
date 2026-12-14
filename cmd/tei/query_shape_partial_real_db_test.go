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

// noOverlapUnionWorkspace puts a syntactically valid UNION under the detail
// Query. The synthetic test in internal/driver writes a UNION whose second
// SELECT lists five columns against the first's six, so PostgreSQL would reject
// it before the shape matcher ever saw it — which is why this shape could not be
// taken to real rows by copying that case. Here the second SELECT lists the same
// eight columns the reference Query returns (six from the reference plus the two
// period columns the no-overlap workspace adds) over the same table, so
// PostgreSQL runs it and the matcher is what refuses the read.
//
// `UNION ALL` is used so the clause cannot be confused with set de-duplication:
// the shape refusal is about a second SELECT existing at all.
func noOverlapUnionWorkspace(t *testing.T) string {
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
	// PostgreSQL requires the ORDER BY to be on the whole UNION, not on the first
	// SELECT, so the reference tail (which carries it) is replaced without one and
	// the ordering goes after the second SELECT.
	//
	// Plain `UNION` rather than `UNION ALL`: the second SELECT returns the same
	// rows, so `UNION ALL` would repeat each key and the product refuses a read
	// that returns two rows with one key before the shape is ever judged.
	union := "UNION\n" +
		"SELECT\n" +
		"    order_line_id,\n" +
		"    line_number,\n" +
		"    item_code,\n" +
		"    quantity,\n" +
		"    unit_price,\n" +
		"    shipped_on,\n" +
		"    period_start,\n" +
		"    period_end\n" +
		"FROM public.order_lines\n" +
		"WHERE order_id = :order_id\n" +
		"ORDER BY line_number, order_line_id;"
	edited := replaceOnce(t, string(sqlText), tail, union)
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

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
			name: "the same column compared twice", build: noOverlapRepeatedConditionWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "the repeated condition keeps every row, so both periods are returned and share April",
		},
		{
			name: "an or", build: noOverlapOrConditionWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "the disjunction still returns both rows (it can only add), and their periods share April",
		},
		{
			name: "a having", build: noOverlapHavingWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "HAVING count(*) >= 1 lets every per-row group through, so both rows come back and their periods share April",
		},
		{
			name: "a group by", build: noOverlapGroupByWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "order_line_id is unique, so each row is its own group and both rows come back; their periods still share April",
		},
		{
			name: "a union", build: noOverlapUnionWorkspace,
			order: "1200", rows: 2,
			answer: "not-satisfied",
			why:    "plain UNION returns the same two rows once (it de-duplicates), and their periods share April, so a seen overlap settles the rule",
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

// noOverlapUnionAllWorkspace is the UNION workspace with `UNION ALL`, which
// repeats the rows instead of de-duplicating them. It exists so the order of the
// coverage judgement and the product's key rule can be observed: the read must
// reach the row-collecting step (coverage accepted as partial) and then stop on
// the repeated key.
func noOverlapUnionAllWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapUnionWorkspace(t)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const plain = "UNION\n"
	if strings.Count(string(sqlText), plain) != 1 {
		t.Fatalf("unexpected UNION form: %s", sqlText)
	}
	all := replaceOnce(t, string(sqlText), plain, "UNION ALL\n")
	if err := os.WriteFile(sqlPath, []byte(all), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapRepeatedConditionWorkspace compares the same column with the same
// parameter twice: `WHERE order_id = :order_id AND order_id = :order_id`. The
// matcher refuses it ("the SQL compares column %s twice") because a repeated
// condition is not the single-condition read the coverage claim describes, even
// though PostgreSQL runs it and returns the same rows.
func noOverlapRepeatedConditionWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapClauseWorkspace(t, "")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const condition = "WHERE order_id = :order_id"
	if strings.Count(string(sqlText), condition) != 1 {
		t.Fatalf("unexpected Query condition: %s", sqlText)
	}
	repeated := replaceOnce(t, string(sqlText), condition,
		condition+" AND order_id = :order_id")
	if err := os.WriteFile(sqlPath, []byte(repeated), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapOrConditionWorkspace widens the condition with an OR:
// `WHERE order_id = :order_id OR order_id = :order_id`. The matcher refuses it
// ("the SQL of %s is not a plain read ...: %q is not read as a name") because a
// disjunction can only ever ADD rows, which is the opposite of what the "may
// drop a line" reason is named for — and still partial, because the read is not
// the one-condition read the coverage claim describes.
func noOverlapOrConditionWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapClauseWorkspace(t, "")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const condition = "WHERE order_id = :order_id"
	if strings.Count(string(sqlText), condition) != 1 {
		t.Fatalf("unexpected Query condition: %s", sqlText)
	}
	disjoined := replaceOnce(t, string(sqlText), condition,
		condition+" OR order_id = :order_id")
	if err := os.WriteFile(sqlPath, []byte(disjoined), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapGroupByWorkspace appends `GROUP BY order_line_id`. The selected
// columns are the same and every row is its own group (order_line_id is the
// primary key), so PostgreSQL returns the same rows — but `group` is read as a
// reserved word by the matcher, so the read is refused even though the result is
// unchanged for this table shape. That is the same point the repeated-condition
// and OR cases make: partial is about the SQL's shape, not about how many rows
// happened to come back.
func noOverlapGroupByWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapClauseWorkspace(t, "GROUP BY order_line_id")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	// The ORDER BY has to follow the GROUP BY for PostgreSQL.
	const bad = "ORDER BY line_number, order_line_id GROUP BY order_line_id;"
	const good = "GROUP BY order_line_id ORDER BY line_number, order_line_id;"
	if strings.Count(string(sqlText), bad) != 1 {
		t.Fatalf("unexpected Query tail: %s", sqlText)
	}
	if err := os.WriteFile(sqlPath, []byte(replaceOnce(t, string(sqlText), bad, good)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapHavingWorkspace adds `GROUP BY order_line_id HAVING count(*) >= 1`.
// order_line_id is the primary key, so each row is its own group and every group
// satisfies `count(*) >= 1`: the same two rows come back. `having` is read as a
// reserved word by the matcher, so the read is refused anyway.
//
// HAVING is the shape that can DROP rows while the SELECT list is unchanged —
// unlike the repeated condition and the plain GROUP BY, which keep every row.
// Writing `count(*) >= 1` rather than `count(*) > 1` is deliberate: the point is
// that the shape is refused whatever the condition lets through.
func noOverlapHavingWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapClauseWorkspace(t, "GROUP BY order_line_id HAVING count(*) >= 1")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const bad = "ORDER BY line_number, order_line_id GROUP BY order_line_id HAVING count(*) >= 1;"
	const good = "GROUP BY order_line_id HAVING count(*) >= 1 ORDER BY line_number, order_line_id;"
	if strings.Count(string(sqlText), bad) != 1 {
		t.Fatalf("unexpected Query tail: %s", sqlText)
	}
	if err := os.WriteFile(sqlPath, []byte(replaceOnce(t, string(sqlText), bad, good)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
