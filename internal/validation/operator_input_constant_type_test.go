package validation

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule may be written in one source and the operator it names in another, so
// the type of an assigned constant is read where both are in hand: the World.
// Section 8.3 fixes each type's spelling, so a constant written as another
// type's value is refused here rather than at the read, whose message would be
// about the read instead of about the cell.
//
// The expectations come from section 8.3's table, not from the code.
func TestAnAssignedConstantIsReadAsItsDeclaredType(t *testing.T) {
	worldWith := func(assignment semantic.ValidationInputAssignment) ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.promised_on", Symbol: "promisedOn", TypeRef: "std.date"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.not_before", Symbol: "not_before", Input: semantic.OperatorInputDate,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputDate},
							{Name: "deadline", Type: semantic.OperatorInputDate},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.promised_before", Symbol: "promised_before",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.promised_on",
						Operator: "sales.not_before",
						Inputs:   []semantic.ValidationInputAssignment{assignment},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive},
					{ID: "std.text", Symbol: "Text", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}

	// A calendar day is written YYYY-MM-DD, so that spelling is accepted.
	if diagnostics := Validate(worldWith(semantic.ValidationInputAssignment{
		Name: "deadline", Value: "2026-04-01",
	})); len(diagnostics) != 0 {
		t.Fatalf("a calendar day written as YYYY-MM-DD was refused: %+v", diagnostics)
	}

	// A decimal is not a calendar day's spelling, so it is refused with the code
	// that names the cell and the type.
	found := false
	for _, diagnostic := range Validate(worldWith(semantic.ValidationInputAssignment{
		Name: "deadline", Value: "5",
	})) {
		if diagnostic.Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_VALUE_TYPE_MISMATCH" {
			continue
		}
		found = true
		if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.order_line.promised_before" {
			t.Fatalf("subject=%v, want the rule", diagnostic.Subject)
		}
	}
	if !found {
		t.Fatal("a decimal written for a calendar day input was accepted")
	}
}
