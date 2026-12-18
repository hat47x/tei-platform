package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/syntax"
)

func readProductMarkdown(t *testing.T, path string) []syntax.RuleAuthoringMarkdownRegion {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	regions, err := syntax.ParseRuleAuthoringMarkdown(string(b))
	if err != nil {
		t.Fatalf("product Markdown reader refused %s: %v", path, err)
	}
	return regions
}

// A Markdown definition region is read through the product's scanner, and its
// declarations through the same reader as a standalone file. The prose and any
// table around the fence are not read as declarations.
func TestReadMarkdownFilePreservesPathForRegionsAndDataTables(t *testing.T) {
	const path = "sales/design.tei.md"
	source := "<!-- tei: data Order in sales -->\n| attribute | type |\n| --- | --- |\n| qty | std.decimal |\n\n```tei\nnamespace sales\nrule sales.order.qty_positive\n  sales.order.qty is positive\n```\n"
	forms, err := ReadFile(path, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var walk func([]Form)
	walk = func(items []Form) {
		for _, form := range items {
			if form.File != path {
				t.Errorf("%s form at %d:%d has file %q", form.String(), form.Line, form.Col, form.File)
			}
			walk(form.Children)
		}
	}
	walk(forms)
}

func TestMarkdownDefinitionRegionIsRead(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace", "semantic", "cases", "rules.tei.md")
	product := readProductMarkdown(t, path)
	if len(product) != 1 {
		t.Fatalf("product regions = %d", len(product))
	}
	if len(product[0].Rules.File.Rules) != 6 || len(product[0].Rules.File.Operators) != 6 {
		t.Fatalf("product rules=%d operators=%d", len(product[0].Rules.File.Rules), len(product[0].Rules.File.Operators))
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(path, string(b))
	if err != nil {
		t.Fatalf("lower markdown: %v", err)
	}
	if len(w.Rules) != len(product[0].Rules.File.Rules) {
		t.Fatalf("rules: surface %d, product %d", len(w.Rules), len(product[0].Rules.File.Rules))
	}
	if len(w.Namespace.Operators) != len(product[0].Rules.File.Operators) {
		t.Fatalf("operators: surface %d, product %d", len(w.Namespace.Operators), len(product[0].Rules.File.Operators))
	}
	for _, pr := range product[0].Rules.File.Operators {
		op, ok := w.Operators[string(pr.ID)]
		if !ok {
			t.Fatalf("operator %s missing", pr.ID)
		}
		if len(op.Inputs) != len(pr.Inputs) {
			t.Fatalf("%s inputs: surface %d, product %d", pr.ID, len(op.Inputs), len(pr.Inputs))
		}
		for i, pi := range pr.Inputs {
			name := pi.Name
			if name == "" {
				name = "value"
			}
			if op.Inputs[i].Name != name || string(op.Inputs[i].Type) != string(pi.Word) {
				t.Fatalf("%s input %d: surface %s:%s, product %s:%s", pr.ID, i, op.Inputs[i].Name, op.Inputs[i].Type, name, pi.Word)
			}
		}
	}
	// A date input and a reference binding, read from the same fence.
	rd, ok := w.RuleByID("cases.order_line.deliver_by_ordered")
	if !ok {
		t.Fatalf("date rule missing")
	}
	if rd.Rule.Kind != "operator" || rd.OperatorID != "cases.deliver_not_after" {
		t.Fatalf("date rule = %+v", rd.Rule)
	}
	if len(rd.Inputs) != 2 || rd.Inputs[1].Name != "cutoff" || rd.Inputs[1].Ref != "cases.order_line.ordered_on" {
		t.Fatalf("date bindings = %+v", rd.Inputs)
	}

	// The example table below the fence declares no rule and must not leak.
	for _, r := range w.Roles {
		if r.Role == "table" || r.Role == "example" {
			t.Fatalf("table row leaked as a role: %+v", r)
		}
	}
}

// Display math is not an alternative authoring language. Its bytes still
// shift the physical source position shown to a reviewer.
func TestExplainMarkdownDisplayMathChangesPositionNotMeaning(t *testing.T) {
	const declaration = "```tei\nnamespace demo\ndata Item\n  attribute qty std.decimal\nrule demo.item.positive\n  demo.item.qty is positive\n```\n"
	const preface = "# 計算メモ\n\n$x^2$ and \\(q > 0\\).\n\n$$\nq > 0\n$$\n\n~~~math\nrule demo.item.not_a_rule\n~~~\n\n"
	var digest string
	for i, tc := range []struct {
		name, source string
		line         int
	}{{"definition only", declaration, 5}, {"with display math", preface + declaration, 17}} {
		t.Run(tc.name, func(t *testing.T) {
			forms, err := ReadMarkdown(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			e := ExplainForms(forms)
			if len(e.Diagnostics) != 0 || len(e.Forms) != 3 || len(e.Rules) != 1 {
				t.Fatalf("unexpected explanation: %+v", e)
			}
			rule := e.Rules[0]
			if rule.ID != "demo.item.positive" || rule.Line != tc.line || rule.Col != 1 {
				t.Fatalf("unexpected rule or original source position: %+v", rule)
			}
			if i == 0 {
				digest = e.Digest
			}
			if e.Digest == "" || e.Digest != digest {
				t.Fatalf("meaning digest = %q, want %q", e.Digest, digest)
			}
		})
	}
}

func TestMarkdownDefinitionRegionReadsTwoOperators(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "model-test-cases", "contradiction", "semantic", "probe", "rules.tei.md")
	product := readProductMarkdown(t, path)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(path, string(b))
	if err != nil {
		t.Fatalf("lower markdown: %v", err)
	}
	if len(w.Rules) != 2 || len(w.Namespace.Operators) != 2 {
		t.Fatalf("surface rules=%d operators=%d", len(w.Rules), len(w.Namespace.Operators))
	}
	for _, pr := range product[0].Rules.File.Rules {
		if _, ok := w.RuleByID(string(pr.ID)); !ok {
			t.Fatalf("rule %s missing", pr.ID)
		}
	}
}

func TestMarkdownWithoutDefinitionRegionIsRefused(t *testing.T) {
	_, err := ReadMarkdown("# just prose\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n")
	if err == nil {
		t.Fatalf("a Markdown source without a tei region was accepted")
	}
	if !strings.Contains(err.Error(), "E_MARKDOWN_SCAN") && !strings.Contains(err.Error(), "defines nothing") {
		t.Fatalf("err = %v", err)
	}
}
