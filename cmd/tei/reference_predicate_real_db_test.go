package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5: the reference Workspace declares typed predicates and
// writes their meaning as example tables beside the declarations
// (`semantic/sales/predicates.tei.md`). `tei validate` compares those tables
// with the selected implementations — I measured that by flipping one cell and
// reading `TEI_OPERATOR_IMPLEMENTATION_MISMATCH`. But a table compared with an
// implementation decides nothing about a row: the answer still has to be
// produced from a real PostgreSQL row, against expectations written by hand
// from the seed.
//
// This test uses the reference Workspace's OWN declarations. Nothing about the
// reference changes here; the copy only names the operators in rules, because a
// declaration becomes an answer through a rule.
//
// The two predicates below are the ones the reference's own columns can carry:
//
//   - `sales.code_non_empty` reads `text`; `sales.order_line.item_code` is a
//     text column the reference already maps.
//   - `sales.code_differs` reads `any` twice; the second input is a constant,
//     which is the shape its example table uses (`100` vs `"100"`).
//
// The reference also declares `truth` and `presence` predicates, but it carries
// no boolean or nullable-only attribute to decide them from, so they are not
// read here. Saying so is the point: this test fixes what exists.
func TestTheReferenceTypedPredicatesDecideRealPostgresRows(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)

	// One row's code becomes the empty text. The reference's own example table
	// states `""` as not-satisfied for `code_non_empty`, so the seed now holds
	// the value that table names.
	if _, err := db.Exec(`update public.order_lines set item_code='' where order_line_id=3`); err != nil {
		t.Fatal(err)
	}
	var code string
	if err := db.QueryRow(`select item_code from public.order_lines where order_line_id=3`).Scan(&code); err != nil || code != "" {
		t.Fatalf("seeded empty code: %q, %v", code, err)
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	rules := "# Rules over the reference's declared predicates\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order_line.code_non_empty:\n  sales.order_line.item_code is sales.code_non_empty\n\n" +
		"rule sales.order_line.code_differs:\n  sales.order_line.item_code is sales.code_differs other: \"A-100\"\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-predicate-rules.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(app), anchor,
		anchor+"    uses validation sales.order_line.code_non_empty\n"+
			"    uses validation sales.order_line.code_differs\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("the reference's own declarations do not validate with a rule over them: %s%s", check.stdout, check.stderr)
	}

	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool
		Result struct {
			PerRow map[string]map[string]string
		}
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view: %v %s%s", err, got.stdout, got.stderr)
	}

	const yes, no = "satisfied", "not-satisfied"
	// Order 1001's rows, written by hand from testdata/destination-order-change/seed.sql:
	//   key 1: item_code A-100
	//   key 2: item_code B-200
	//   key 3: item_code "" (set above)
	// `code_differs other: "A-100"` is satisfied when the row's code is not A-100.
	for _, expected := range []struct {
		rule string
		rows [3]string
	}{
		{"code_non_empty", [3]string{yes, yes, no}},
		{"code_differs", [3]string{no, yes, yes}},
	} {
		for i, want := range expected.rows {
			key := fmt.Sprint(i + 1)
			if answer := report.Result.PerRow[key]["sales.order_line."+expected.rule]; answer != want {
				t.Errorf("row %s sales.order_line.%s=%q, want %q", key, expected.rule, answer, want)
			}
		}
	}
}
