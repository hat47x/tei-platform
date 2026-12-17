package dslsurface

import (
	"strings"
	"testing"
)

func TestExplainOperatorInputsSeparateContractFromRuleBinding(t *testing.T) {
	const source = `namespace demo

data Item
  attribute qty std.decimal
  attribute cap std.decimal
  attribute floor std.decimal

operator demo.at_most
  takes value: number of each row
  takes limit: number absent as zero
implement demo.at_most use tei.number.every-at-most

rule demo.item.qty_at_most:
  demo.item.qty is demo.at_most limit: demo.item.cap
rule demo.item.qty_at_least:
  demo.item.qty is demo.at_most limit: demo.item.floor or zero if present
`
	got := ExplainSource([]byte(source))
	if len(got.Diagnostics) != 0 || len(got.Rules) != 2 {
		t.Fatalf("diagnostics=%v rules=%+v", got.Diagnostics, got.Rules)
	}
	var ordinary, mapped ExplainedRule
	for _, rule := range got.Rules {
		switch rule.ID {
		case "demo.item.qty_at_most":
			ordinary = rule
		case "demo.item.qty_at_least":
			mapped = rule
		}
	}
	if ordinary.Operator != "demo.at_most" || ordinary.Implementation != "tei.number.every-at-most" || len(ordinary.OperatorInputs) != 2 {
		t.Fatalf("ordinary=%+v", ordinary)
	}
	value, limit := ordinary.OperatorInputs[0], ordinary.OperatorInputs[1]
	if value.Name != "value" || value.Type != "number" || !value.OfEachRow || !value.Bound || value.Binding != "demo.item.qty" {
		t.Fatalf("value input conflates contract and assignment: %+v", value)
	}
	if limit.Name != "limit" || limit.DeclaredAbsentAs != "zero" || !limit.Bound || limit.Binding != "demo.item.cap" || limit.BindingAbsentAs != "" {
		t.Fatalf("limit input conflates declared and assigned absence: %+v", limit)
	}
	if mapped.ScopeRelation != "demo.items" || len(mapped.OperatorInputs) != 2 || mapped.OperatorInputs[1].Binding != "demo.item.floor" ||
		mapped.OperatorInputs[1].BindingAbsentAs != "zero" || !mapped.OperatorInputs[1].IfPresent {
		t.Fatalf("mapped input binding lost its policy: %+v", mapped)
	}
	markdown := got.Markdown()
	for _, want := range []string{
		"### Declared operator inputs",
		"Each row names one input from the selected operator's declaration.",
		"contract type | row scope | declared absence | rule assignment | assignment absence | if-present",
		"absence has no declared remapping.",
		"| `demo.item.qty_at_most` | `limit` | number | once | zero | `demo.item.cap` | not stated | no |",
		"| `demo.item.qty_at_least` | `limit` | number | once | zero | `demo.item.floor` | zero | yes |",
	} {
		if !strings.Contains(markdown, want) {
			t.Errorf("explanation lacks %q", want)
		}
	}
}
