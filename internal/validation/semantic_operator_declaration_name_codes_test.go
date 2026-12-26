package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

func TestSemanticOperatorInputDeclarationNamesAreUnique(t *testing.T) {
	const collisionCode = "DUPLICATE_SEMANTIC_OPERATOR_INPUT_NAME"
	for _, tc := range []struct {
		name                 string
		first, second, third string
		want                 string
	}{
		{"distinct", "value", "low", "high", ""},
		{"different case is a different name", "value", "low", "LOW", ""},
		{"one unnamed input", "", "", "", ""},
		{"duplicate named", "value", "high", "high", `input "high" is declared at both inputs[1] and inputs[2]`},
		{"duplicate with implicit value", "", "low", "value", `input "value" is declared at both inputs[0] and inputs[2]`},
		{"duplicate when both implicit", "", "low", "", `input "value" is declared at both inputs[0] and inputs[2]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := semantic.Operator{ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: tc.first, Type: semantic.OperatorInputNumber},
					{Name: tc.second, Type: semantic.OperatorInputNumber},
					{Name: tc.third, Type: semantic.OperatorInputNumber},
				}}
			if tc.name == "one unnamed input" {
				op.Inputs = op.Inputs[:1]
			}
			world := func() ir.World {
				return ir.World{Semantics: []semantic.Namespace{{ID: "sales", Operators: []semantic.Operator{op}}}}
			}
			if got := Validate(world()); tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("definition without a collision was refused: %+v", got)
				}
			} else if len(got) != 1 || got[0].Severity != Error || got[0].Code != collisionCode ||
				got[0].Subject == nil || got[0].Subject.Kind != "semantic-operator" || got[0].Subject.ID != "sales.within" ||
				!strings.Contains(got[0].Message, tc.want) {
				t.Fatalf("want exact definition and declaration positions %q: %+v", tc.want, got)
			}
		})
	}
}

func TestDuplicateOperatorDeclarationKeepsIndependentDiagnostics(t *testing.T) {
	op := semantic.Operator{ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "high", Type: semantic.OperatorInputAny, AbsentAs: "zero"},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
		Cases: []semantic.OperatorCase{{Inputs: map[string]string{"value": "literal", "high": "literal"}}},
	}
	world := ir.World{Semantics: []semantic.Namespace{
		{ID: "sales", Operators: []semantic.Operator{op, {
			ID: "sales.separate", Symbol: "separate", Input: semantic.OperatorInputNumber,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputNumber}, {Name: "high", Type: semantic.OperatorInputNumber},
			},
		}},
			Data: []semantic.Data{
				{ID: "sales.order_line", Attributes: []semantic.Attribute{{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"}}},
				{ID: "sales.order", Attributes: []semantic.Attribute{{ID: "sales.order.limit", Symbol: "limit", TypeRef: "std.decimal"}}},
			},
			Validations: []semantic.Validation{
				{ID: "sales.order_line.ambiguous", Symbol: "ambiguous", Kind: semantic.ValidationOperator,
					Attribute: "sales.order_line.quantity", Operator: "sales.within",
					Inputs: []semantic.ValidationInputAssignment{{Name: "high", Value: "100"}}},
				{ID: "sales.order_line.foreign", Symbol: "foreign", Kind: semantic.ValidationOperator,
					Attribute: "sales.order_line.quantity", Operator: "sales.separate",
					Inputs: []semantic.ValidationInputAssignment{{Name: "high", Value: "sales.order.limit"}}},
			},
		},
		{ID: "std", Types: []semantic.Type{{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive}}},
	}}
	expected := map[string]string{
		"INVALID_SEMANTIC_OPERATOR_INPUT":                       "sales.within",
		"DUPLICATE_SEMANTIC_OPERATOR_INPUT_NAME":                "sales.within",
		"INVALID_SEMANTIC_OPERATOR_ABSENT_MAPPING":              "sales.within",
		"SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA": "sales.order_line.foreign",
	}
	diagnostics := Validate(world)
	for _, diagnostic := range diagnostics {
		id, ok := expected[diagnostic.Code]
		if !ok || diagnostic.Subject == nil || diagnostic.Subject.ID != id {
			t.Fatalf("unexpected derived or misplaced diagnostic: %+v (all: %+v)", diagnostic, diagnostics)
		}
		delete(expected, diagnostic.Code)
	}
	if len(expected) != 0 {
		t.Fatalf("independent diagnostics lost: %v (all: %+v)", expected, diagnostics)
	}
}
