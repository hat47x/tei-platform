package validation_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A presence input reads whether a value is there, so it has no absent value to
// map. The syntax refuses the mapping at the declaration, which keeps a Source
// that states a mapping the presence path silently ignores out of the World
// (#4359). This file pins the other half: the declaration that reaches the
// meaning carries no mapping, so nothing downstream can claim it read one.
func TestAPresenceInputReachesTheMeaningWithoutAMapping(t *testing.T) {
	src := `namespace sales

operator sales.has_price:
  takes value: presence

rule sales.item.price_present:
  sales.order_line.unit_price is sales.has_price
`
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	value, issues := syntax.RuleNamespace(parsed.File)
	if len(issues) != 0 {
		t.Fatalf("a presence declaration without a mapping was refused: %+v", issues)
	}
	if len(value.Operators) != 1 {
		t.Fatalf("operators=%+v, want the one", value.Operators)
	}
	operator := value.Operators[0]
	if len(operator.Inputs) != 1 || operator.Inputs[0].AbsentAs != "" {
		t.Fatalf("inputs=%+v, want one presence input with no mapping", operator.Inputs)
	}
	if operator.Inputs[0].Type != semantic.OperatorInputPresence {
		t.Fatalf("input type=%q, want presence", operator.Inputs[0].Type)
	}
}

// A number input keeps its mapping, so the refusal is about presence rather
// than about mappings.
func TestANumberInputKeepsItsAbsentMapping(t *testing.T) {
	src := `namespace sales

operator sales.op: takes value: number absent as zero

rule sales.item.amount_non_negative:
  sales.item.amount is sales.op
`
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	value, issues := syntax.RuleNamespace(parsed.File)
	if len(issues) != 0 {
		t.Fatalf("a number mapping was refused: %+v", issues)
	}
	if len(value.Operators) != 1 || value.Operators[0].Inputs[0].AbsentAs != "zero" {
		t.Fatalf("operators=%+v, want the declared mapping", value.Operators)
	}
}
