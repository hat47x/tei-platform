package semantic

import (
	"reflect"
	"strings"
	"testing"
)

func TestProjectRuleDirectReadsKeepsSignatureAndDeclaredReferences(t *testing.T) {
	// The operator may have been declared by a different Source.
	operator := Operator{ID: "sales.inside", Input: OperatorInputNumber, Inputs: []OperatorInputDeclaration{
		{Name: "value", Type: OperatorInputNumber},
		{Name: "low", Type: OperatorInputNumber},
		{Name: "high", Type: OperatorInputNumber},
	}}
	rule := Validation{ID: "sales.quantity_inside", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Operator: "sales.inside",
		Inputs: []ValidationInputAssignment{
			{Name: "high", Value: "sales.line.unit_price"},
			{Name: "low", Value: "0"},
		},
	}
	got, err := ProjectRuleDirectReads(rule, []Operator{operator})
	if err != nil {
		t.Fatal(err)
	}
	want := RuleDirectReads{
		Rule: "sales.quantity_inside", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Operator: "sales.inside",
		Inputs: []RuleInputRead{
			{Name: "value", Attribute: "sales.line.quantity"},
			{Name: "low", Literal: "0", IsLiteral: true},
			{Name: "high", Attribute: "sales.line.unit_price"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestProjectRuleDirectReadsKeepsRelationMembershipAndRowInput(t *testing.T) {
	op := Operator{ID: "sales.every_positive", Input: OperatorInputNumber,
		Inputs: []OperatorInputDeclaration{{Name: "value", Type: OperatorInputNumber, OfEachRow: true}}}
	rule := Validation{ID: "sales.all_positive", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Relation: "sales.order.lines", Operator: op.ID}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if got.Relation != "sales.order.lines" || len(got.Inputs) != 1 ||
		!got.Inputs[0].OfEachRow || got.Inputs[0].Attribute != rule.Attribute {
		t.Fatalf("row or relation dependency was lost: %+v", got)
	}
}

func TestProjectRuleDirectReadsKeepsNonOperatorComparisons(t *testing.T) {
	rule := Validation{ID: "sales.periods", Kind: ValidationNoOverlap,
		Attribute: "sales.line.start", Compared: "sales.line.end",
		GroupBy: "sales.line.team", Relation: "sales.order.lines"}
	got, err := ProjectRuleDirectReads(rule, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attribute != rule.Attribute || got.Compared != rule.Compared ||
		got.GroupBy != rule.GroupBy || got.Relation != rule.Relation || len(got.Inputs) != 0 {
		t.Fatalf("non-operator dependencies were dropped: %+v", got)
	}
}

func TestProjectRuleDirectReadsFailsClosedOnIncompleteOrAmbiguousSignature(t *testing.T) {
	op := Operator{ID: "sales.inside", Input: OperatorInputNumber, Inputs: []OperatorInputDeclaration{
		{Name: "value", Type: OperatorInputNumber}, {Name: "high", Type: OperatorInputNumber},
	}}
	base := Validation{ID: "sales.quantity_inside", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Operator: op.ID}
	cases := []struct {
		name      string
		rule      Validation
		operators []Operator
		want      string
	}{
		{"missing contract", base, nil, "undeclared operator"},
		{"duplicate contract", base, []Operator{op, op}, "duplicate declarations"},
		{"missing input", base, []Operator{op}, "no assignment"},
		{"undeclared input", Validation{ID: base.ID, Kind: base.Kind, Attribute: base.Attribute, Operator: base.Operator,
			Inputs: []ValidationInputAssignment{{Name: "surprise", Value: "sales.line.unit_price"}}}, []Operator{op}, "undeclared operator input"},
		{"duplicate input", Validation{ID: base.ID, Kind: base.Kind, Attribute: base.Attribute, Operator: base.Operator,
			Inputs: []ValidationInputAssignment{{Name: "high", Value: "1"}, {Name: "high", Value: "2"}}}, []Operator{op}, "twice"},
		{"subject rebound", Validation{ID: base.ID, Kind: base.Kind, Attribute: base.Attribute, Operator: base.Operator,
			Inputs: []ValidationInputAssignment{{Name: "value", Value: "2"}}}, []Operator{op}, "second time"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ProjectRuleDirectReads(tc.rule, tc.operators)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err %v, want %q", err, tc.want)
			}
		})
	}
}

func TestProjectRuleDirectReadsPrefersTypedTruthLiteral(t *testing.T) {
	// A single-segment CanonicalID can also spell "true"; type wins.
	operator := Operator{ID: "sales.test_truth", Input: OperatorInputTruth,
		Inputs: []OperatorInputDeclaration{
			{Name: "value", Type: OperatorInputTruth}, {Name: "expected", Type: OperatorInputTruth},
		}}
	rule := Validation{ID: "sales.check_truth", Kind: ValidationOperator,
		Attribute: "sales.line.active", Operator: operator.ID,
		Inputs: []ValidationInputAssignment{{Name: "expected", Value: "true"}}}
	got, err := ProjectRuleDirectReads(rule, []Operator{operator})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Inputs) != 2 || !got.Inputs[1].IsLiteral ||
		got.Inputs[1].Literal != "true" || got.Inputs[1].Attribute != "" {
		t.Fatalf("truth literal was mistaken for an attribute: %+v", got.Inputs)
	}
}

func TestProjectRuleDirectReadsDoesNotSilentlyEraseUnrecognizedInputs(t *testing.T) {
	operator := Operator{ID: "sales.inside", Input: OperatorInputNumber,
		Inputs: []OperatorInputDeclaration{
			{Name: "value", Type: OperatorInputNumber}, {Name: "low", Type: OperatorInputNumber},
		}}
	rule := Validation{ID: "sales.check_low", Kind: ValidationOperator,
		Attribute: "sales.line.amount", Operator: operator.ID,
		Inputs: []ValidationInputAssignment{{Name: "low", Value: "0.5abc"}}}
	_, err := ProjectRuleDirectReads(rule, []Operator{operator})
	if err == nil || !strings.Contains(err.Error(), "neither a number literal nor a canonical attribute") {
		t.Fatalf("unreadable input was accepted or hidden: %v", err)
	}
}
