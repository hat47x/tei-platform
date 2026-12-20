package validation

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func commandExpectationWorld(t *testing.T) (ir.World, *application.InteractionCommand) {
	t.Helper()
	w := applicationPatternInteractionWorld()
	w.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.confirm_order",
		Symbol: "confirm_order",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
	}}
	pattern := interactionRecordPattern(&w)
	if pattern == nil {
		t.Fatal("record pattern not found")
	}
	pattern.Interaction.Commands = []application.InteractionCommand{{
		Capability: "sales.confirm_order",
		Inputs: []application.CommandInputBinding{
			{Name: "order", Attribute: "sales.order.order_id"},
			{Name: "expected_customer", Attribute: "sales.order.customer_id", Expected: true},
		},
	}}
	w.Applications[0].SemanticUses = []core.CanonicalID{"sales", "customer"}
	return w, &pattern.Interaction.Commands[0]
}

// TestValidateCommandExpectationBindingAcceptsAnExpectedAttribute checks that an
// expected-state binding is validated as an attribute of the pattern's Data,
// not as a capability parameter it does not have to be.
func TestValidateCommandExpectationBindingAcceptsAnExpectedAttribute(t *testing.T) {
	w, _ := commandExpectationWorld(t)
	if diagnostic := diagnosticByCode(validateApplicationPatterns(w), "UNKNOWN_APPLICATION_PATTERN_INTERACTION_COMMAND_INPUT"); diagnostic != nil {
		t.Fatalf("expected-state binding was treated as an undeclared capability input: %#v", diagnostic)
	}
}

// TestValidateCommandExpectationBindingRejectsDuplicateExpectedAttribute checks
// that one write cannot state two different expected values for one attribute.
func TestValidateCommandExpectationBindingRejectsDuplicateExpectedAttribute(t *testing.T) {
	w, command := commandExpectationWorld(t)
	command.Inputs = append(command.Inputs, application.CommandInputBinding{
		Name: "other_expected_customer", Attribute: "sales.order.customer_id", Expected: true,
	})
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_COMMAND_EXPECTATION_DUPLICATE") == nil {
		t.Fatal("two expectations of the same attribute were accepted")
	}
}

// TestValidateCommandExpectationBindingRejectsUnknownExpectedAttribute checks
// that an expectation cannot name an attribute the pattern's Data does not have.
func TestValidateCommandExpectationBindingRejectsUnknownExpectedAttribute(t *testing.T) {
	w, command := commandExpectationWorld(t)
	command.Inputs[1].Attribute = "sales.order.missing"
	if diagnosticByCode(validateApplicationPatterns(w), "UNKNOWN_APPLICATION_PATTERN_INTERACTION_COMMAND_BINDING_ATTRIBUTE") == nil {
		t.Fatal("an expectation of an unknown attribute was accepted")
	}
}
