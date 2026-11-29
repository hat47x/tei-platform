package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// An input assigned an attribute reads that column in the type its declaration
// gives. A column of another type is refused where the declaration and the rule
// are both present (the World), rather than at the first read, which fails the
// whole read with a message about the reader instead of the declaration (#4359).
//
// The expectations are read from section 8.3's writings and the readers' own
// guards: a calendar day reads only a calendar-date column; a truth, a text and
// an `any` value read any column that is not a calendar date.
func TestSemanticOperatorInputAttributeTypeIsCheckedAgainstTheDeclaration(t *testing.T) {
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
							{ID: "sales.order_line.code", Symbol: "code", TypeRef: "std.text"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.compare", Symbol: "compare", Input: semantic.OperatorInputNumber,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputNumber},
							{Name: "day", Type: semantic.OperatorInputDate},
							{Name: "code", Type: semantic.OperatorInputText},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.r", Symbol: "r",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
						Operator: "sales.compare",
						Inputs: []semantic.ValidationInputAssignment{
							{Name: "day", Value: "sales.order_line.due"},
							{Name: "code", Value: "sales.order_line.code"},
						},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
					{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive},
					{ID: "std.text", Symbol: "Text", Kind: semantic.TypePrimitive},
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
	}{
		{"a calendar-day input bound to a decimal column", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[0].Value = "sales.order_line.quantity"
		}},
		{"a text input bound to a calendar-date column", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[1].Value = "sales.order_line.due"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			tc.mutate(&world)
			found := false
			for _, diagnostic := range Validate(world) {
				if diagnostic.Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH" {
					continue
				}
				found = true
				if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.order_line.r" {
					t.Fatalf("subject=%v, want the rule: %s", diagnostic.Subject, diagnostic.Message)
				}
				if !strings.Contains(diagnostic.Message, "sales.compare") {
					t.Fatalf("the refusal does not name the operator: %s", diagnostic.Message)
				}
			}
			if !found {
				t.Fatal("SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH was not reported")
			}
		})
	}
}

// A truth or a text input reads any column that is not a calendar date, and a
// calendar-day input reads only a calendar-date column: the reader's own guards,
// not "the column type must equal the declared type".
func TestSemanticOperatorInputAttributeTypeFollowsTheReadersGuards(t *testing.T) {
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
					ID: "sales.compare", Symbol: "compare", Input: semantic.OperatorInputNumber,
					Inputs: []semantic.OperatorInputDeclaration{
						{Name: "value", Type: semantic.OperatorInputNumber},
						{Name: "text", Type: semantic.OperatorInputText},
					},
				}},
				Validations: []semantic.Validation{{
					ID: "sales.order_line.r", Symbol: "r",
					Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
					Operator: "sales.compare",
					Inputs: []semantic.ValidationInputAssignment{
						{Name: "text", Value: "sales.order_line.quantity"},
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
		t.Fatalf("a text input over a decimal column was refused: %+v", diagnostics)
	}
}
