package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedValuePredicatesReadRealPostgres(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)
	if _, err := db.Exec(`update public.order_lines set item_code='' where order_line_id=3`); err != nil {
		t.Fatal(err)
	}
	var code string
	if err := db.QueryRow(`select item_code from public.order_lines where order_line_id=3`).Scan(&code); err != nil || code != "" {
		t.Fatalf("seeded empty code: %q, %v", code, err)
	}
	root := truthAnyWorkspace(t)
	var declarations, selections, uses strings.Builder
	declarations.WriteString("# Typed predicates\n\n```tei\nnamespace sales\n\n")
	for _, tc := range []struct{ name, kind, single, every, attr, extra, binding string }{
		{"code_non_empty", "text", "non-empty", "every-non-empty", "item_code", "", ""},
		{"settled_false", "truth", "is-false", "every-is-false", "settled", "", ""},
		{"code_different", "any", "different-from", "every-different-from", "item_code", "\n  takes other: any", ` other: "A-100"`},
	} {
		for _, row := range []bool{false, true} {
			op := "sales.sol_" + tc.name
			rule := "sales.order_line." + tc.name
			impl, ofEach, scope, refutes := tc.single, "", "", ""
			extra := tc.extra
			if row {
				op += "_rows"
				rule = "sales.order.lines.every_" + tc.name
				impl, ofEach, scope, refutes = tc.every, " of each row", " per sales.order.lines", "\n  refutes on some rows"
				if extra != "" {
					extra += ofEach
				}
			}
			fmt.Fprintf(&declarations, "operator %s:\n  takes value: %s%s%s%s\n\nrule %s:\n  sales.order_line.%s is %s%s%s\n\n", op, tc.kind, ofEach, extra, refutes, rule, tc.attr, op, tc.binding, scope)
			fmt.Fprintf(&selections, "  - operator: %s\n    use: tei.%s.%s\n", op, tc.kind, impl)
			fmt.Fprintf(&uses, "    uses validation %s\n", rule)
		}
	}
	declarations.WriteString("```\n")
	write := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(rel string, f func(string) string) {
		t.Helper()
		old, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		write(rel, f(string(old)))
	}
	edit("tei.workspace.yaml", func(old string) string { return old + selections.String() })
	edit("applications/order-entry/application.tei", func(old string) string {
		const anchor = "    uses validation sales.order_line.quantity_positive\n"
		return replaceOnce(t, old, anchor, anchor+uses.String())
	})
	write("semantic/sales/zz-sol-typed-predicates.tei.md", declarations.String())
	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("validate: %s%s", check.stdout, check.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root, "-application", "order_entry", "-pattern", "order_entry.order_lines", "-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool
		Result struct {
			PerRow      map[string]map[string]string
			PerRelation map[string]string
		}
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view: %v %s%s", err, got.stdout, got.stderr)
	}
	const yes, no, unknown = "satisfied", "not-satisfied", "undecided"
	// Seed rows: (A-100,true), (B-200,false), (empty,NULL).
	for _, expected := range []struct {
		rule string
		rows [3]string
	}{
		{"code_non_empty", [3]string{yes, yes, no}},
		{"settled_false", [3]string{no, yes, unknown}},
		{"code_different", [3]string{no, yes, yes}},
	} {
		for i, want := range expected.rows {
			key := fmt.Sprint(i + 1)
			if answer := report.Result.PerRow[key]["sales.order_line."+expected.rule]; answer != want {
				t.Errorf("row %s %s=%q, want %q", key, expected.rule, answer, want)
			}
		}
		if answer := report.Result.PerRelation["sales.order.lines.every_"+expected.rule]; answer != no {
			t.Errorf("relation %s=%q, want %q", expected.rule, answer, no)
		}
	}
}
