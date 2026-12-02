package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5, closes as a list: which type's predicates are decided
// from real PostgreSQL rows, in which form.
//
// The one-record forms are fixed for every type. The row-set forms of `presence`,
// `text` and `date` are fixed too (reference_presence_rowset_real_db_test.go).
// Two row-set predicates the reference declares were still only compared with
// their example tables, never decided from a row:
//
//	sales.settled_is_false_rows  (truth of each row, refutes on some rows)
//	sales.code_differs_rows      (any of each row, takes other, refutes on some rows)
//
// This test decides both from the reference's OWN declarations. Nothing about
// the reference changes; the copy only names the reference's operators inside
// rules, because a declaration becomes an answer through a rule.
//
// The expectations are written by hand from the seed:
//
//	row 1  settled = true    item_code = A-100
//	row 2  settled = false   item_code = B-200
//	row 3  settled = NULL    item_code = C-300
//
// `every-is-false` over those rows: row 1 refutes it, row 2 satisfies the row's
// own reading, row 3 holds no value so its row has no answer. `refutes on some
// rows` therefore makes the relation not-satisfied — a predicate that read only
// the rows it liked would answer satisfied here, which is what this fixes.
//
// `every-different-from "A-100"`: row 1 equals the constant and refutes it, so
// the relation is not-satisfied for the same reason.
func TestTheReferenceRowSetTruthAndAnyPredicatesDecideRealPostgres(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)

	// The seed is part of the expectation: read the three values back so a
	// changed seed fails here rather than silently changing what is asserted.
	for row, want := range map[int]struct {
		settled sql.NullBool
		code    string
	}{
		1: {settled: sql.NullBool{Bool: true, Valid: true}, code: "A-100"},
		2: {settled: sql.NullBool{Bool: false, Valid: true}, code: "B-200"},
		3: {settled: sql.NullBool{}, code: "C-300"},
	} {
		var gotSettled sql.NullBool
		var gotCode string
		if err := db.QueryRow(`select settled, item_code from public.order_lines where order_line_id=$1`, row).
			Scan(&gotSettled, &gotCode); err != nil {
			t.Fatal(err)
		}
		if gotSettled != want.settled || gotCode != want.code {
			t.Fatalf("row %d settled=%+v code=%q, want %+v %q: the seed changed, so the expectations below are stale",
				row, gotSettled, gotCode, want.settled, want.code)
		}
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The boolean attribute the reference lacks, mapped to the seed's column. The
	// operator itself stays the reference's own declaration.
	installOrderLinePersistenceColumns(t, root, [2]string{"settled", "sales.order_line.settled"})
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute settled type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLineResultColumns(t, root, [2]string{"settled", "sales.order_line.settled"})

	rules := "# Rules over the reference's own row-set predicates\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order.lines.every_settled_is_false:\n" +
		"  sales.order_line.settled is sales.settled_is_false_rows per sales.order.lines\n\n" +
		"rule sales.order.lines.every_code_differs:\n" +
		"  sales.order_line.item_code is sales.code_differs_rows other: \"A-100\" per sales.order.lines\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-rowset-rules.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(app), anchor,
		anchor+"    uses validation sales.order.lines.every_settled_is_false\n"+
			"    uses validation sales.order.lines.every_code_differs\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("the reference's own row-set declarations do not validate with rules over them: %s%s",
			check.stdout, check.stderr)
	}

	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view: %v %s%s", err, got.stdout, got.stderr)
	}

	const yes, no = "satisfied", "not-satisfied"
	const (
		truthRule = "sales.order.lines.every_settled_is_false"
		anyRule   = "sales.order.lines.every_code_differs"
	)
	// A `per sales.order.lines` rule answers the whole relation; the row's own
	// answer is not a per-row entry (the row-scoped form is asserted elsewhere).
	// Written by hand from the seed:
	//   row 1 settled = true   → refutes "is it false?"
	//   row 1 item_code = A-100 → refutes "differs from A-100?"
	// so both relations are refuted by a row they can see. A form that read only
	// the rows it liked would answer satisfied.
	for _, rule := range []string{truthRule, anyRule} {
		if answer := report.Result.PerRelation[rule]; answer != no {
			t.Errorf("%s=%q, want %q: the relation holds a row that refutes it", rule, answer, no)
		}
		if _, answered := report.Result.PerRow["1"][rule]; answered {
			t.Errorf("%s is answered per row as well; the row-set form answers the relation only", rule)
		}
	}

	// The other direction: no row refutes them, so both relations are satisfied.
	// Without this, a form that always answered not-satisfied would pass above.
	if _, err := db.Exec(`
		update public.order_lines set settled = false, item_code = 'Z-' || order_line_id
		where order_id = 1001
	`); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		key     int
		settled bool
	}{{1, false}, {2, false}, {3, false}} {
		var holds bool
		var settled bool
		if err := db.QueryRow(`select settled is not null, coalesce(settled, false) from public.order_lines where order_line_id = $1`, want.key).
			Scan(&holds, &settled); err != nil {
			t.Fatal(err)
		}
		if !holds || settled != want.settled {
			t.Fatalf("row %d holds settled=%v (%v), want a value %v", want.key, settled, holds, want.settled)
		}
	}
	got = runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	report = struct {
		OK     bool `json:"ok"`
		Result struct {
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
	}{}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view after satisfying update: %v %s%s", err, got.stdout, got.stderr)
	}
	for _, rule := range []string{truthRule, anyRule} {
		if answer := report.Result.PerRelation[rule]; answer != yes {
			t.Errorf("%s=%q after every row satisfies it, want %q", rule, answer, yes)
		}
	}
}
