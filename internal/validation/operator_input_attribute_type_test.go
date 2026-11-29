package validation

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule may assign an operator input to a column of the record. The column has
// to hold a value the input reads, and a text column is not a number. The read
// refuses it, but only when a screen or an example asks the rule; validate
// refuses it first for the same reason it checks the rule's own subject (#4359).
//
// The expectations come from what each input reads, not from the code.
func TestAnAssignedColumnIsReadAsItsInputsType(t *testing.T) {
	worldWith := func(assignment semantic.ValidationInputAssignment) ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
							{ID: "sales.order_line.item_code", Symbol: "itemCode", TypeRef: "std.text"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputNumber},
							{Name: "low", Type: semantic.OperatorInputNumber},
							{Name: "high", Type: semantic.OperatorInputNumber},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.within_range", Symbol: "within_range",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
						Operator: "sales.within",
						Inputs:   []semantic.ValidationInputAssignment{assignment},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
					{ID: "std.text", Symbol: "Text", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}

	// A number input reads a number column, so that assignment is accepted.
	if diagnostics := Validate(worldWith(semantic.ValidationInputAssignment{
		Name: "low", Value: "sales.order_line.quantity",
	})); len(diagnostics) != 1 { // the second declared input is unassigned
		codes := make([]string, 0, len(diagnostics))
		for _, diagnostic := range diagnostics {
			codes = append(codes, diagnostic.Code)
		}
		if len(codes) != 1 || codes[0] != "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNASSIGNED" {
			t.Fatalf("a number column assigned to a number input was refused: %v", codes)
		}
	}

	// A text column is not a number, so it is refused with the code that names
	// the column, the input and the type.
	found := false
	for _, diagnostic := range Validate(worldWith(semantic.ValidationInputAssignment{
		Name: "low", Value: "sales.order_line.item_code",
	})) {
		if diagnostic.Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_ATTRIBUTE_TYPE_MISMATCH" {
			continue
		}
		found = true
		if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.order_line.within_range" {
			t.Fatalf("subject=%v, want the rule", diagnostic.Subject)
		}
	}
	if !found {
		t.Fatal("a text column assigned to a number input was accepted")
	}
}
