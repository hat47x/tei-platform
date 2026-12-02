package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5: "complete the rest as an inventory of the per-type
// predicates being decided on real PostgreSQL rows".
//
// The reference Workspace declares eight typed predicates and prints the example
// table that states each one's meaning. `tei validate` compares the tables with
// the selected implementations, and the tests added before this one decided
// `code_non_empty`, `code_non_empty_rows`, `code_differs`, `line_is_absent` and
// `line_is_absent_rows` on real rows.
//
// Three were still only decided by a table:
//
//	sales.settled_is_false        (truth)
//	sales.settled_is_false_rows   (truth of each row, refutes on some rows)
//	sales.code_differs_rows       (any of each row, refutes on some rows)
//
// This test decides all three, using the reference's own declarations and its
// own example tables: `sales.settled_is_false` states that `true` is
// not-satisfied and `false` is satisfied, and `sales.code_differs_rows` states
// that equal codes are not-satisfied while different ones are. Nothing about
// the reference changes. The copy only names the operators in rules and adds the
// column the reference does not carry yet, because a declaration becomes an
// answer through a rule and a rule needs a column.
func TestTheReferenceTruthAndAnyRowSetPredicatesDecideRealPostgres(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// `sales.order_line.settled` is a truth attribute the reference does not
	// declare. The storage is the vocabulary's `varchar`, which is how the
	// existing truth test stores it too: the reader states a truth as the text
	// `true` or `false`, and a row holding nothing stays undecided.
	const settledAttribute = "    attribute unitPrice type std.money\n"
	semanticPath := filepath.Join(root, "semantic", "sales", "order.tei")
	semantic, err := os.ReadFile(semanticPath)
	if err != nil {
		t.Fatal(err)
	}
	editedSemantic := replaceOnce(t, string(semantic), settledAttribute,
		settledAttribute+"    attribute settled type std.boolean\n")
	if err := os.WriteFile(semanticPath, []byte(editedSemantic), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLinePersistenceColumns(t, root, [2]string{"settled", "sales.order_line.settled"})
	installOrderLineResultColumns(t, root, [2]string{"settled", "sales.order_line.settled"})

	// The rules name the reference's own operators. No operator is declared here
	// and no implementation is selected here: `semantic/sales/predicates.tei.md`
	// and the manifest already do both.
	rules := "# Rules over the reference's own truth and row-set predicates\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order_line.settled_is_false:\n" +
		"  sales.order_line.settled is sales.settled_is_false\n\n" +
		"rule sales.order.lines.every_settled_is_false:\n" +
		"  sales.order_line.settled is sales.settled_is_false_rows per sales.order.lines\n\n" +
		"rule sales.order.lines.every_code_differs:\n" +
		"  sales.order_line.item_code is sales.code_differs_rows other: \"A-100\" per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-truth-any-rules.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	uses := "    uses validation sales.order_line.settled_is_false\n" +
		"    uses validation sales.order.lines.every_settled_is_false\n" +
		"    uses validation sales.order.lines.every_code_differs\n"
	editedApp := replaceOnce(t, string(app), anchor, anchor+uses)
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("the reference's own declarations do not validate with rules over them: %s%s", check.stdout, check.stderr)
	}

	// seedTruthAnyOrderLines leaves: row 1 item A-100 settled true,
	// row 2 item B-200 settled false, row 3 item C-300 settled NULL. State the
	// settled values the expectation is read from, so a seed change shows here.
	for _, want := range []struct {
		key     int
		settled string
		code    string
	}{{1, "true", "A-100"}, {2, "false", "B-200"}, {3, "", "C-300"}} {
		var settled string
		var code string
		if err := db.QueryRow(`
			select coalesce(settled::text, ''), item_code
			from public.order_lines where order_line_id = $1`, want.key).Scan(&settled, &code); err != nil {
			t.Fatal(err)
		}
		if settled != want.settled || code != want.code {
			t.Fatalf("row %d holds settled=%q code=%q, want %q/%q",
				want.key, settled, code, want.settled, want.code)
		}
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
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if got.code != 0 || !report.OK {
		code := ""
		if report.Error != nil {
			code = report.Error.Code + ": " + report.Error.Message
		}
		t.Fatalf("the read over the reference predicates failed: code=%d %s\n%s", got.code, code, got.stdout)
	}

	// Written by hand from the reference's example table, not read from the run:
	//   settled false → satisfied, settled true → not-satisfied, no value → undecided
	// The third row holds no value, and `undecided` is what the reference's own
	// example table does not state, so it is the one answer this test cannot
	// borrow from it.
	const rowRule = "sales.order_line.settled_is_false"
	for _, expected := range []struct{ key, want string }{
		{"1", "not-satisfied"}, // settled true
		{"2", "satisfied"},     // settled false
		{"3", "undecided"},     // no value
	} {
		if answer := report.Result.PerRow[expected.key][rowRule]; answer != expected.want {
			t.Fatalf("row %s %s=%q, want %q (the seed's settled value decides it)",
				expected.key, rowRule, answer, expected.want)
		}
	}

	// `refutes on some rows` for truth: rows 1 and 2 hold true and false, so the
	// relation-wide form is refuted whichever row decides it. A predicate that
	// read only the rows it liked would answer satisfied.
	if answer := report.Result.PerRelation["sales.order.lines.every_settled_is_false"]; answer != "not-satisfied" {
		t.Fatalf("every_settled_is_false=%q, want not-satisfied: a row holds true", answer)
	}
	// `refutes on some rows` for `any`: row 1's code equals the named other, so
	// the relation is refuted. The relation form is what the reference's
	// `code_differs_rows` example table states, and this is its first real row.
	if answer := report.Result.PerRelation["sales.order.lines.every_code_differs"]; answer != "not-satisfied" {
		t.Fatalf("every_code_differs=%q, want not-satisfied: row 1's code equals the other input", answer)
	}

	// The other direction, which the run above cannot show: with no row left to
	// refute either predicate, both relations must be satisfied. Without it, an
	// implementation that answered not-satisfied whenever it could see the
	// relation at all would pass the checks above. The values are written from
	// the seed's own three rows: every row now holds `false` and a code that
	// differs from "A-100".
	if _, err := db.Exec(`
		update public.order_lines set settled = false, item_code = 'Z-' || order_line_id
		where order_id = 1001
	`); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ key int }{{1}, {2}, {3}} {
		var settled sql.NullBool
		var code string
		if err := db.QueryRow(`select settled, item_code from public.order_lines where order_line_id = $1`, want.key).
			Scan(&settled, &code); err != nil {
			t.Fatal(err)
		}
		if !settled.Valid || settled.Bool || code == "A-100" {
			t.Fatalf("row %d holds settled=%+v code=%q, want a false value and a code other than A-100",
				want.key, settled, code)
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
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("the read after every row satisfies the predicates failed: code=%d\n%s", got.code, got.stdout)
	}
	for _, rule := range []string{
		"sales.order.lines.every_settled_is_false",
		"sales.order.lines.every_code_differs",
	} {
		if answer := report.Result.PerRelation[rule]; answer != "satisfied" {
			t.Errorf("%s=%q after every row satisfies it, want satisfied", rule, answer)
		}
	}
}
