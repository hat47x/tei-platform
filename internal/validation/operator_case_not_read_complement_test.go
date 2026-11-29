package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// Section 8 adds one check for the examples: an example that states it holds or
// does not hold while one of its inputs was not read must agree with the example
// that fills that input in. The two state the same values, so they are the same
// statement about the operator, and two answers mean one is wrong.
func TestAnExampleWithAnUnreadInputMustAgreeWithTheFilledOne(t *testing.T) {
	valid := func() ir.World {
		return ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Operators: []semantic.Operator{{
				ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber},
					{Name: "low", Type: semantic.OperatorInputNumber},
					{Name: "high", Type: semantic.OperatorInputNumber},
				},
				Cases: []semantic.OperatorCase{
					{Inputs: map[string]string{"value": "5", "low": "0", "high": semantic.RowCellNotFetched}, Satisfied: true},
					{Inputs: map[string]string{"value": "5", "low": "0", "high": "10"}, Satisfied: true},
				},
			}},
		}}}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("a consistent example pair was refused: %+v", diagnostics)
	}

	cases := []struct {
		name   string
		mutate func(w *ir.World)
		want   string
	}{
		{"the filled example answers differently", func(w *ir.World) {
			w.Semantics[0].Operators[0].Cases[1].Satisfied = false
		}, "SEMANTIC_OPERATOR_CASE_NOT_READ_DISAGREES"},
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
				if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.within" {
					t.Fatalf("subject=%v, want the operator: %s", diagnostic.Subject, diagnostic.Message)
				}
				if !strings.Contains(diagnostic.Message, "high") {
					t.Fatalf("the refusal does not name the input that was not read: %s", diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("%s was not reported", tc.want)
			}
		})
	}
}

// The check applies only when the table states the filled example: an unread
// input alone says nothing about which answer is right.
func TestAnExampleWithAnUnreadInputAloneIsAccepted(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputNumber},
				{Name: "low", Type: semantic.OperatorInputNumber},
				{Name: "high", Type: semantic.OperatorInputNumber},
			},
			Cases: []semantic.OperatorCase{
				{Inputs: map[string]string{"value": "5", "low": "0", "high": semantic.RowCellNotFetched}, Satisfied: true},
			},
		}},
	}}}
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("a single example with an unread input was refused: %+v", diagnostics)
	}
}

// An example that states undecided is not a claim about the answer, so it does
// not have to agree with the filled example.
func TestAnUndecidedExampleNeedNotAgreeWithTheFilledOne(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputNumber},
				{Name: "low", Type: semantic.OperatorInputNumber},
				{Name: "high", Type: semantic.OperatorInputNumber},
			},
			Cases: []semantic.OperatorCase{
				{Inputs: map[string]string{"value": "5", "low": "0", "high": semantic.RowCellNotFetched}, Expected: semantic.OperatorExpectUndecided},
				{Inputs: map[string]string{"value": "5", "low": "0", "high": "10"}, Satisfied: true},
			},
		}},
	}}}
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("a consistent undecided example was refused: %+v", diagnostics)
	}
}
