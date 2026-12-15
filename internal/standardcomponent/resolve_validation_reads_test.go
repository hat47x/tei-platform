package standardcomponent_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
)

func TestFunctionValidationDirectReadsMustBeBound(t *testing.T) {
	const start = "org.assignment.valid_from"
	const end = "org.assignment.valid_to"
	const group = "org.assignment.role_code"
	const ruleID = "org.assignment.check_period"
	operator := semantic.Operator{
		ID: "org.check_presence", Input: semantic.OperatorInputPresence,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputPresence},
			{Name: "other", Type: semantic.OperatorInputPresence},
			{Name: "expected", Type: semantic.OperatorInputPresence},
		},
	}
	for _, tc := range []struct {
		name      string
		rule      semantic.Validation
		operators []semantic.Operator
		bindEnd   bool
		want      string
	}{
		{
			name: "comparison missing",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationNotAfter, Attribute: start, Compared: end},
			want: end,
		},
		{
			name: "comparison bound",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationNotAfter, Attribute: start, Compared: end},
			bindEnd: true,
		},
		{
			name: "group missing from function",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationNoOverlap, Attribute: start, Compared: end, GroupBy: "org.person.name", Relation: "org.person.assignments"},
			bindEnd: true, want: "org.person.name",
		},
		{
			name: "operator secondary attribute missing",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationOperator, Attribute: start, Operator: operator.ID,
				Inputs: []semantic.ValidationInputAssignment{{Name: "expected", Value: "present"}, {Name: "other", Value: end}}},
			operators: []semantic.Operator{operator}, want: end,
		},
		{
			name: "operator literal does not require a binding",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationOperator, Attribute: start, Operator: operator.ID,
				Inputs: []semantic.ValidationInputAssignment{{Name: "expected", Value: "present"}, {Name: "other", Value: group}}},
			operators: []semantic.Operator{operator},
		},
		{
			name: "missing operator declaration",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationOperator, Attribute: start, Operator: operator.ID},
			want: "direct reads cannot be resolved",
		},
		{
			name: "duplicate operator declaration",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationOperator, Attribute: start, Operator: operator.ID},
			operators: []semantic.Operator{operator, operator}, want: "direct reads cannot be resolved",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := compositionWorld()
			world.Semantics[2].Validations = []semantic.Validation{tc.rule}
			world.Semantics[2].Operators = tc.operators
			components := compositionComponents()
			components[1].Functions[0].Validations = []core.CanonicalID{ruleID}
			bindings := compositionBindings()
			if tc.bindEnd {
				bindings[1].Items = append(bindings[1].Items, standardcomponent.ItemBinding{Group: "assignment", Item: "validTo", Attribute: end})
			}
			report, err := standardcomponent.Resolve(world, components, bindings)
			if err != nil {
				t.Fatal(err)
			}
			fn := appOf(t, report, "tei.std.organization").Functions[0]
			for _, composition := range fn.Composition {
				if composition.ID != ruleID {
					continue
				}
				if tc.want == "" {
					if fn.Injection != "injected" || composition.Status != "declared" {
						t.Fatalf("complete direct bindings refused: %+v", fn)
					}
				} else if fn.Injection == "injected" || composition.Status == "declared" ||
					!strings.Contains(composition.Detail, tc.want) ||
					!hasDiagnosticCode(report.Diagnostics, standardcomponent.DiagFunctionValidationUnbound) {
					t.Fatalf("unresolved direct read %q not refused: %+v; diagnostics: %+v", tc.want, fn, report.Diagnostics)
				}
				return
			}
			t.Fatalf("missing validation composition: %+v", fn)
		})
	}
}
