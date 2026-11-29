package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A value-absent mapping is read by an implementation that decides the input's
// value, in the type the declaration gave (section 8.7). The authoring surface
// refuses a mapping on an input that cannot carry one, but the meaning can also
// arrive as JSON, where that refusal did not run.
func TestSemanticOperatorAbsentMappingIsRefusedWhereTheTypeCannotReadIt(t *testing.T) {
	valid := func() ir.World {
		return ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Operators: []semantic.Operator{{
				ID: "sales.typed", Symbol: "typed", Input: semantic.OperatorInputDate,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputDate},
					{Name: "deadline", Type: semantic.OperatorInputDate, AbsentAs: "open"},
				},
			}},
		}}}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("a mapping a date implementation reads was refused: %+v", diagnostics)
	}

	cases := []struct {
		name string
		typ  semantic.OperatorInput
	}{
		{"a presence input", semantic.OperatorInputPresence},
		{"an any input", semantic.OperatorInputAny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			world.Semantics[0].Operators[0].Inputs = []semantic.OperatorInputDeclaration{
				{Name: "value", Type: tc.typ},
				{Name: "other", Type: tc.typ, AbsentAs: "open"},
			}
			found := false
			for _, diagnostic := range Validate(world) {
				if diagnostic.Code != "INVALID_SEMANTIC_OPERATOR_ABSENT_MAPPING" {
					continue
				}
				found = true
				if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.typed" {
					t.Fatalf("subject=%v, want the operator: %s", diagnostic.Subject, diagnostic.Message)
				}
				if !strings.Contains(diagnostic.Message, "other") {
					t.Fatalf("the refusal does not name the input: %s", diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("a mapping on %s was accepted", tc.name)
			}
		})
	}
}
