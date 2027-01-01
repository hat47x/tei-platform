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
	const grouping = "org.assignment.group_code"
	const relation = "org.person.assignments"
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
		bindGroup bool
		want      string
	}{
		{
			name: "comparison missing",
			rule: semantic.Validation{ID: ruleID, Kind: semantic.ValidationNotAfter, Attribute: start, Compared: end},
			want: end,
		},
		{
			name:    "comparison bound",
			rule:    semantic.Validation{ID: ruleID, Kind: semantic.ValidationNotAfter, Attribute: start, Compared: end},
			bindEnd: true,
		},
		{
			name:    "group missing from function",
			rule:    semantic.Validation{ID: ruleID, Kind: semantic.ValidationNoOverlap, Attribute: start, Compared: end, GroupBy: grouping, Relation: relation},
			bindEnd: true, want: grouping,
		},
		{
			name:    "group and comparison bound",
			rule:    semantic.Validation{ID: ruleID, Kind: semantic.ValidationNoOverlap, Attribute: start, Compared: end, GroupBy: grouping, Relation: relation},
			bindEnd: true, bindGroup: true,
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
			name:      "duplicate operator declaration",
			rule:      semantic.Validation{ID: ruleID, Kind: semantic.ValidationOperator, Attribute: start, Operator: operator.ID},
			operators: []semantic.Operator{operator, operator}, want: "direct reads cannot be resolved",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := compositionWorld()
			// The grouping attribute belongs to the same detail Data as the
			// compared dates. The relation is declared even when its read
			// has not been qualified.
			world.Semantics[2].Data[0].Relations = append(world.Semantics[2].Data[0].Relations, semantic.Relation{
				ID: relation, Symbol: "assignments", Target: "org.assignment", Cardinality: semantic.CardinalityMany,
			})
			world.Semantics[2].Data[1].Attributes = append(world.Semantics[2].Data[1].Attributes, semantic.Attribute{
				ID: grouping, Symbol: "groupCode", TypeRef: "std.identifier",
			})
			world.Semantics[2].Validations = []semantic.Validation{tc.rule}
			world.Semantics[2].Operators = tc.operators
			components := compositionComponents()
			components[1].ItemGroups[1].Items = append(components[1].ItemGroups[1].Items, standardcomponent.Item{
				Name: "groupCode", Type: "std.identifier",
			})
			components[1].Functions[0].Validations = []core.CanonicalID{ruleID}
			bindings := compositionBindings()
			if tc.bindEnd {
				bindings[1].Items = append(bindings[1].Items, standardcomponent.ItemBinding{Group: "assignment", Item: "validTo", Attribute: end})
			}
			if tc.bindGroup {
				bindings[1].Items = append(bindings[1].Items, standardcomponent.ItemBinding{Group: "assignment", Item: "groupCode", Attribute: grouping})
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
					if tc.rule.Relation != "" && !strings.Contains(composition.Detail, "read not qualified") {
						t.Fatalf("a declared relation was mistaken for a qualified read: %+v", composition)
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
