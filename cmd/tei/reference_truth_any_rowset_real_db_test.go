package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5: "complete the rest as an inventory of the per-type
// predicates being decided on real PostgreSQL rows".
//
// On main, three tests decide the reference Workspace's own typed predicates:
//
//	reference_predicate_real_db_test.go           text, any (one row at a time)
//	reference_presence_rowset_real_db_test.go     presence, and the text row-set form
//	reference_truth_real_db_test.go               truth (one row at a time)
//
// The row-set form is a different operator from the one-row form (an every-
// implementation is selected against a `..._rows` declaration), so deciding one
// row says nothing about the relation form. Two remain:
//
//	sales.settled_is_false_rows  (truth of each row, refutes on some rows)
//	sales.code_differs_rows      (any of each row, refutes on some rows)
//
// This test decides both, using the reference's own declarations and its own
// example tables. Nothing about the reference changes. The copy only names the
// operators in rules and adds the column the reference does not carry yet,
// because a declaration becomes an answer through a rule and a rule needs a
// column.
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
	uses := "    uses validation sales.order.lines.every_settled_is_false\n" +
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
}
