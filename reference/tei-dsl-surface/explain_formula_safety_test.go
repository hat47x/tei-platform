package dslsurface

import (
	"testing"

	"tei/internal/semantic"
)

// TestComparisonHintsMatchIndependentIntegerExpected checks that the bounded
// display hints agree with existing reference decisions over a bounded set of
// present integer values. This is evidence about these rows, not a proof about
// all rationals, missing values, or production-host execution.
func TestComparisonHintsMatchIndependentIntegerExpected(t *testing.T) {
	packet := ExplainSource([]byte(oneSidedNumberSource))
	if len(packet.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", packet.Diagnostics)
	}
	wantHints := map[string]string{
		"demo.item.qty_at_most":  "demo.item.qty <= demo.item.cap",
		"demo.item.qty_at_least": "demo.item.qty >= demo.item.floor",
	}
	for _, rule := range packet.Rules {
		if want, relevant := wantHints[rule.ID]; relevant && rule.Comparison != want {
			t.Fatalf("%s: comparison=%q want %q", rule.ID, rule.Comparison, want)
		}
	}
	for qty := -3; qty <= 3; qty++ {
		for boundary := -3; boundary <= 3; boundary++ {
			cases := []struct {
				rule string
				want string
			}{
				{"demo.item.qty_at_most", StateNotSatisfied},
				{"demo.item.qty_at_least", StateNotSatisfied},
			}
			if qty <= boundary {
				cases[0].want = StateSatisfied
			}
			if qty >= boundary {
				cases[1].want = StateSatisfied
			}
			for _, tc := range cases {
				got := decideOneSided(t, tc.rule, float64(qty), float64(boundary))
				if got.State != tc.want {
					t.Errorf("%s qty=%d boundary=%d got=%s want=%s", tc.rule, qty, boundary, got.State, tc.want)
				}
			}
		}
	}
}

// Comparison prose is deliberately narrower than decision semantics. These
// negative controls keep exceptional reads from being presented as an ordinary
// infix comparison.
func TestScalarComparisonWithholdsHintOutsidePresentScalarInputs(t *testing.T) {
	baseOperator := semantic.Operator{
		ID: "demo.at_most",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "limit", Type: semantic.OperatorInputNumber},
		},
	}
	baseRule := RuleDecl{
		Rule:       semantic.Validation{ID: "demo.a.r", Kind: semantic.ValidationOperator, Attribute: "demo.a"},
		Attribute:  "demo.a",
		OperatorID: "demo.at_most",
		Inputs: []RuleInput{
			{Name: "value", Ref: "demo.a"},
			{Name: "limit", Ref: "demo.b"},
		},
	}
	for _, tc := range []struct {
		name string
		edit func(*RuleDecl, *semantic.Operator)
	}{
		{"relation scope", func(r *RuleDecl, _ *semantic.Operator) { r.ScopeRelation = "demo.rows" }},
		{"canonical relation", func(r *RuleDecl, _ *semantic.Operator) { r.Rule.Relation = "demo.rows" }},
		{"grouping", func(r *RuleDecl, _ *semantic.Operator) { r.GroupBy = "demo.key" }},
		{"if present", func(r *RuleDecl, _ *semantic.Operator) { r.IfPresent = true }},
		{"operator partial refutation", func(_ *RuleDecl, o *semantic.Operator) { o.RefutesOnSomeRows = true }},
		{"operator partial confirmation", func(_ *RuleDecl, o *semantic.Operator) { o.ConfirmsOnSomeRows = true }},
		{"row input", func(_ *RuleDecl, o *semantic.Operator) { o.Inputs[0].OfEachRow = true }},
		{"declared absence mapping", func(_ *RuleDecl, o *semantic.Operator) { o.Inputs[1].AbsentAs = "zero" }},
		{"binding absence mapping", func(r *RuleDecl, _ *semantic.Operator) { r.Inputs[1].AbsentAs = "zero" }},
		{"conditional binding", func(r *RuleDecl, _ *semantic.Operator) { r.Inputs[1].IfPresent = true }},
		{"literal binding", func(r *RuleDecl, _ *semantic.Operator) {
			v := TypedValue{Kind: ValueNumber, Number: 5}
			r.Inputs[1].Ref = ""
			r.Inputs[1].Constant = &v
		}},
		{"reordered signature", func(_ *RuleDecl, o *semantic.Operator) { o.Inputs[0], o.Inputs[1] = o.Inputs[1], o.Inputs[0] }},
		{"wrong declared type", func(_ *RuleDecl, o *semantic.Operator) { o.Inputs[1].Type = semantic.OperatorInputText }},
		{"wrong input name", func(_ *RuleDecl, o *semantic.Operator) { o.Inputs[1].Name = "ceiling" }},
		{"wrong validation kind", func(r *RuleDecl, _ *semantic.Operator) { r.Rule.Kind = semantic.ValidationPositive }},
		{"subject does not match value input", func(r *RuleDecl, _ *semantic.Operator) { r.Attribute = "demo.other" }},
		{"canonical subject does not match value input", func(r *RuleDecl, _ *semantic.Operator) { r.Rule.Attribute = "demo.other" }},
		{"empty lowered subject", func(r *RuleDecl, _ *semantic.Operator) { r.Attribute = "" }},
		{"empty canonical subject", func(r *RuleDecl, _ *semantic.Operator) { r.Rule.Attribute = "" }},
		{"empty value input reference", func(r *RuleDecl, _ *semantic.Operator) { r.Inputs[0].Ref = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule, operator := baseRule, baseOperator
			rule.Inputs = append([]RuleInput(nil), baseRule.Inputs...)
			operator.Inputs = append([]semantic.OperatorInputDeclaration(nil), baseOperator.Inputs...)
			tc.edit(&rule, &operator)
			if got := scalarComparison(rule, operator, "tei.number.at-most"); got != "" {
				t.Fatalf("unsafe display hint %q", got)
			}
		})
	}
	// Positive control: the exact declared signature and two present references
	// produce the intended view, nothing broader.
	if got := scalarComparison(baseRule, baseOperator, "tei.number.at-most"); got != "demo.a <= demo.b" {
		t.Fatalf("safe comparison = %q", got)
	}
}
