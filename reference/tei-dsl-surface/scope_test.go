package dslsurface

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// `per <relation>` states the relation the rule reads its rows from. The
// suffix is the product rule-authoring spelling; the structured line is the
// same declaration.
func TestScopeRelationIsRecordedAndProjected(t *testing.T) {
	w := lowerFiles(t, "fixtures/scope.demo.dsl")
	rd, ok := w.RuleByID("sales.order_line.quantities_bounded")
	if !ok {
		t.Fatalf("rule missing")
	}
	if rd.ScopeRelation != "sales.order.lines" {
		t.Fatalf("scope = %q", rd.ScopeRelation)
	}
	if rd.Subject != "sales.order_line" || rd.Target != "sales.order_line" {
		t.Fatalf("subject/target = %q/%q", rd.Subject, rd.Target)
	}

	md, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(md, "per sales.order.lines") {
		t.Fatalf("projection lost the scope:\n%s", md)
	}
	product, err := syntax.ParseRuleAuthoringFile("namespace sales\n\n" + strings.Replace(md, "namespace sales\n", "", 1))
	if err != nil {
		t.Fatalf("product reader refused the projected scope: %v", err)
	}
	if len(product.Rules) != 1 || product.Rules[0].Scope == nil || product.Rules[0].Scope.Text != "sales.order.lines" {
		t.Fatalf("product scope = %+v", product.Rules)
	}
}

func TestStructuredPerLowersTheSameAsTheSuffix(t *testing.T) {
	structured := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute limit std.integer
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most
rule sales.order_line.quantities_bounded
  attribute sales.order_line.quantity
  is sales.every_at_most
  input limit sales.order_line.limit
  per sales.order.lines
`
	wa, err := lowerSource(t, structured)
	if err != nil {
		t.Fatalf("structured: %v", err)
	}
	wb := lowerFiles(t, "fixtures/scope.demo.dsl")
	if canonical(t, wa) != canonical(t, wb) {
		t.Fatalf("structured and suffix candidates differ:\n%s\n%s", canonical(t, wa), canonical(t, wb))
	}
	ra, _ := wa.RuleByID("sales.order_line.quantities_bounded")
	rb, _ := wb.RuleByID("sales.order_line.quantities_bounded")
	if ra.ScopeRelation != rb.ScopeRelation {
		t.Fatalf("scope differs: %q vs %q", ra.ScopeRelation, rb.ScopeRelation)
	}
}

// The scope names the rows; the operator's answer is the same as without it.
func TestScopedRuleDecidesTheRelationsRows(t *testing.T) {
	w := lowerFiles(t, "fixtures/scope.demo.dsl")
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.quantity": {Kind: ValueNumber, Number: 12}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.quantities_bounded", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied {
		t.Fatalf("got = %+v", got)
	}
}

// A scope whose relation the source does not declare is not guessed: the
// evaluator refuses the rule.
func TestUnknownScopeRelationIsRefused(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer
operator sales.every_at_most
  takes value: number of each row
  takes limit: number
implement sales.every_at_most use tei.number.every-at-most
rule sales.order_line.quantities_bounded
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.quantity per sales.missing_lines
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	_, err = w.Decide("sales.order_line.quantities_bounded", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_RULE_RELATION" || !strings.Contains(ds.Items[0].Message, "sales.missing_lines") {
		t.Fatalf("err = %v", err)
	}
}
