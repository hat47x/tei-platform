package validation

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule may be written in one source and the operator it names in another, so
// the assignment of operator inputs is checked where both are present: the
// World. Each check reports its own code, produced here one change at a time from
// a World the validator accepts.
func TestSemanticOperatorInputAssignmentCodesAreProduced(t *testing.T) {
	valid := func() ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
							{ID: "sales.order_line.limit", Symbol: "limit", TypeRef: "std.decimal"},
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
						Inputs: []semantic.ValidationInputAssignment{
							{Name: "low", Value: "0"},
							{Name: "high", Value: "100"},
						},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("baseline world is rejected: %+v", diagnostics)
	}

	cases := []struct {
		name    string
		mutate  func(w *ir.World)
		want    string
		subject string
	}{
		{"a rule assigns an input the operator does not take", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "nope", Value: "0"},
				{Name: "high", Value: "100"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNDECLARED", "sales.order_line.within_range"},
		{"a rule leaves a declared input unassigned", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "low", Value: "0"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNASSIGNED", "sales.order_line.within_range"},
		{"a rule assigns the input the subject supplies", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "value", Value: "sales.order_line.limit"},
				{Name: "low", Value: "0"},
				{Name: "high", Value: "100"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND", "sales.order_line.within_range"},
		// A constant is written in the spelling its input's type takes. The
		// authoring surface checks this only when the declaration is in the
		// same source, so the World is where a cross-source constant is read.
		{"a rule assigns a constant that is not written as the input's type", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "low", Value: "not-a-number"},
				{Name: "high", Value: "100"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_VALUE_TYPE_MISMATCH", "sales.order_line.within_range"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			tc.mutate(&world)
			found := false
			for _, diagnostic := range Validate(world) {
				if diagnostic.Code != tc.want {
					continue
				}
				found = true
				if diagnostic.Subject == nil || diagnostic.Subject.ID != tc.subject {
					t.Fatalf("subject=%v, want %q: %s", diagnostic.Subject, tc.subject, diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("%s was not reported", tc.want)
			}
		})
	}
}
