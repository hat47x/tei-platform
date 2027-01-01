package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

func TestParseCommandPatternTransition(t *testing.T) {
	src := `pattern order_entry.cancel_order command {
    capability sales.order.cancel
    transition sales.order.status from "T" -> F requires sales.order.cancel_without_payment_instruction
}`

	got, err := syntax.NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatalf("parse command transition: %v", err)
	}
	if got.Transition == nil {
		t.Fatal("transition was not read")
	}
	if got.Transition.Attribute != "sales.order.status" ||
		got.Transition.From != "T" || got.Transition.To != "F" {
		t.Fatalf("transition=%+v", got.Transition)
	}
	if len(got.Transition.Requires) != 1 ||
		got.Transition.Requires[0] != "sales.order.cancel_without_payment_instruction" {
		t.Fatalf("transition requires=%v", got.Transition.Requires)
	}
}

func TestParseCommandPatternTransitionWithoutExtraRequirement(t *testing.T) {
	src := `pattern order_entry.approve_order command {
    capability sales.order.approve
    transition sales.order.status from F -> T
}`

	got, err := syntax.NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatalf("parse command transition: %v", err)
	}
	if got.Transition == nil || got.Transition.From != "F" || got.Transition.To != "T" ||
		len(got.Transition.Requires) != 0 {
		t.Fatalf("transition=%+v", got.Transition)
	}
}

func TestParseCommandPatternTransitionRefusesUndeclaredShapes(t *testing.T) {
	for name, src := range map[string]string{
		"browse": `pattern order_entry.orders browse {
    data sales.order
    transition sales.order.status from F -> T
}`,
		"missing from": `pattern order_entry.orders command {
    capability sales.order.approve
    transition sales.order.status F -> T
}`,
		"missing arrow": `pattern order_entry.orders command {
    capability sales.order.approve
    transition sales.order.status from F T
}`,
		"missing target": `pattern order_entry.orders command {
    capability sales.order.approve
    transition sales.order.status from F ->
}`,
		"duplicate requirement": `pattern order_entry.orders command {
    capability sales.order.approve
    transition sales.order.status from F -> T requires sales.order.rule_a requires sales.order.rule_a
}`,
		"duplicate transition": `pattern order_entry.orders command {
    capability sales.order.approve
    transition sales.order.status from F -> T
    transition sales.order.status from T -> F
}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := syntax.NewParser(src).ParseApplicationPattern(); err == nil {
				t.Fatalf("invalid transition shape was accepted: %s", src)
			}
		})
	}
}
