package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule and the operator it names may be written in different sources, so the
// value and mapping an assignment states are checked where both are present:
// the World. The expectations are read from section 8.3 (one writing per type)
// and section 3 (a mapping belongs to one input the declaration gave).
func TestSemanticOperatorInputAssignmentValueAndMappingCodesAreProduced(t *testing.T) {
	valid := func() ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
							{ID: "sales.order_line.due", Symbol: "due", TypeRef: "std.date"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.typed", Symbol: "typed", Input: semantic.OperatorInputNumber,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputNumber},
							{Name: "date", Type: semantic.OperatorInputDate},
							{Name: "amount", Type: semantic.OperatorInputNumber, AbsentAs: "zero"},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.typed_rule", Symbol: "typed_rule",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
						Operator: "sales.typed",
						Inputs: []semantic.ValidationInputAssignment{
							{Name: "date", Value: "2026-04-01"},
							{Name: "amount", Value: "100", AbsentAs: "zero"},
						},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
					{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("baseline world is rejected: %+v", diagnostics)
	}

	cases := []struct {
		name   string
		mutate func(w *ir.World)
		want   string
	}{
		{"a date input given a decimal constant", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[0].Value = "20260401"
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_VALUE_TYPE"},
		{"a number input given a quoted text", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[1].Value = `"A-100"`
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_VALUE_TYPE"},
		{"a mapping the input does not declare", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[1].AbsentAs = "open"
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_MAPPING_UNDECLARED"},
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
				if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.order_line.typed_rule" {
					t.Fatalf("subject=%v, want the rule: %s", diagnostic.Subject, diagnostic.Message)
				}
				if !strings.Contains(diagnostic.Message, "sales.typed") {
					t.Fatalf("the refusal does not name the operator: %s", diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("%s was not reported", tc.want)
			}
		})
	}
}

// An attribute reference names a column, so the assignment does not state a
// constant of the input's type; the read decides the column's type.
func TestSemanticOperatorInputAssignmentValueCheckSkipsAnAttributeReference(t *testing.T) {
	world := ir.World{
		Semantics: []semantic.Namespace{
			{
				ID: "sales",
				Data: []semantic.Data{{
					ID: "sales.order_line",
					Attributes: []semantic.Attribute{
						{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
						{ID: "sales.order_line.due", Symbol: "due", TypeRef: "std.date"},
					},
				}},
				Operators: []semantic.Operator{{
					ID: "sales.typed", Symbol: "typed", Input: semantic.OperatorInputNumber,
					Inputs: []semantic.OperatorInputDeclaration{
						{Name: "value", Type: semantic.OperatorInputNumber},
						{Name: "date", Type: semantic.OperatorInputDate},
					},
				}},
				Validations: []semantic.Validation{{
					ID: "sales.order_line.r", Symbol: "r",
					Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
					Operator: "sales.typed",
					Inputs: []semantic.ValidationInputAssignment{
						{Name: "date", Value: "sales.order_line.due"},
					},
				}},
			},
			{ID: "std", Types: []semantic.Type{
				{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
				{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive},
			}},
		},
	}
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("an attribute reference was refused as a constant: %+v", diagnostics)
	}
}
