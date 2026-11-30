package semantic

import (
	"reflect"
	"strings"
	"testing"
)

func TestProjectRuleDirectReadsKeepsSignatureAndDeclaredReferences(t *testing.T) {
	// The operator may be declared in another Source. Only the resolved
	// semantic contract and bindings determine what the rule directly reads.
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
			{Name: "value", Type: OperatorInputNumber, Attribute: "sales.line.quantity"},
			{Name: "low", Type: OperatorInputNumber, Literal: "0", IsLiteral: true},
			{Name: "high", Type: OperatorInputNumber, Attribute: "sales.line.unit_price"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestProjectRuleDirectReadsKeepsRelationMembershipAndRowInput(t *testing.T) {
	op := Operator{ID: "sales.every_positive", Input: OperatorInputNumber, RefutesOnSomeRows: true,
		Inputs: []OperatorInputDeclaration{{Name: "value", Type: OperatorInputNumber, OfEachRow: true}}}
	rule := Validation{ID: "sales.all_positive", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Relation: "sales.order.lines", Operator: op.ID}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if got.Relation != "sales.order.lines" || len(got.Inputs) != 1 ||
		!got.Inputs[0].OfEachRow || got.Inputs[0].Attribute != rule.Attribute ||
		got.Inputs[0].Type != OperatorInputNumber || !got.RefutesOnSomeRows {
		t.Fatalf("row or relation dependency was lost: %+v", got)
	}
}

// A declaration of direct reads must retain each input's type and the
// operator's witness policy. Neither field proves an actual Provider read or
// that a partial rowset contains a counterexample.
func TestProjectRuleDirectReadsKeepsMixedInputTypesAndWitnessPolicy(t *testing.T) {
	op := Operator{ID: "sales.check_lines", Input: OperatorInputNumber, RefutesOnSomeRows: true,
		Inputs: []OperatorInputDeclaration{
			{Name: "value", Type: OperatorInputNumber, OfEachRow: true},
			{Name: "gate", Type: OperatorInputPresence, OfEachRow: true},
			{Name: "limit", Type: OperatorInputNumber},
		}}
	rule := Validation{ID: "sales.check_lines", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Relation: "sales.order.lines", Operator: op.ID,
		Inputs: []ValidationInputAssignment{
			{Name: "limit", Value: "10"},
			{Name: "gate", Value: "sales.line.approved"},
		}}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	want := []RuleInputRead{
		{Name: "value", Type: OperatorInputNumber, Attribute: "sales.line.quantity", OfEachRow: true},
		{Name: "gate", Type: OperatorInputPresence, Attribute: "sales.line.approved", OfEachRow: true},
		{Name: "limit", Type: OperatorInputNumber, Literal: "10", IsLiteral: true},
	}
	if !reflect.DeepEqual(got.Inputs, want) || !got.RefutesOnSomeRows {
		t.Fatalf("typed reads or partial-read witness policy changed: got=%+v, want=%+v", got, want)
	}

	op.RefutesOnSomeRows = false
	without, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if without.RefutesOnSomeRows {
		t.Fatalf("a partial-read witness policy was invented: %+v", without)
	}
}

func TestProjectRuleDirectReadsKeepsNonOperatorComparisons(t *testing.T) {
	rule := Validation{ID: "sales.periods", Kind: ValidationNoOverlap,
		Attribute: "sales.line.start", Compared: "sales.line.end", GroupBy: "sales.line.team",
		Relation: "sales.order.lines", OpenEnded: true}
	got, err := ProjectRuleDirectReads(rule, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attribute != rule.Attribute || got.Compared != rule.Compared || got.GroupBy != rule.GroupBy ||
		got.Relation != rule.Relation || !got.OpenEnded || got.IfPresent || len(got.Inputs) != 0 {
		t.Fatalf("non-operator dependencies were dropped: %+v", got)
	}
}

// The rule declaration decides how absent values are interpreted. A
// projection that keeps Compared but drops IfPresent changes the rule even
// without changing its directly referenced attributes.
func TestProjectRuleDirectReadsPreservesIfPresentPolicy(t *testing.T) {
	rule := Validation{ID: "sales.shipped_after_ordered", Kind: ValidationNotAfter,
		Attribute: "sales.order.ordered_on", Compared: "sales.order.shipped_on", IfPresent: true}
	got, err := ProjectRuleDirectReads(rule, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Attribute != rule.Attribute || got.Compared != rule.Compared ||
		!got.IfPresent || got.OpenEnded || len(got.Inputs) != 0 {
		t.Fatalf("not-after's absent-value policy or references changed: %+v", got)
	}
	rule.IfPresent = false
	without, err := ProjectRuleDirectReads(rule, nil)
	if err != nil {
		t.Fatal(err)
	}
	if without.IfPresent {
		t.Fatalf("if-present policy was invented: %+v", without)
	}
}

// An absence mapping is a declared, named interpretation of a missing
// value, not evidence that the corresponding attribute has been read.
func TestProjectRuleDirectReadsKeepsNamedAbsenceMappings(t *testing.T) {
	op := Operator{ID: "sales.compare", Input: OperatorInputNumber,
		Inputs: []OperatorInputDeclaration{
			{Name: "value", Type: OperatorInputNumber, AbsentAs: "zero"},
			{Name: "baseline", Type: OperatorInputNumber, AbsentAs: "unavailable"},
		}}
	rule := Validation{ID: "sales.compare_values", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Operator: op.ID,
		Inputs: []ValidationInputAssignment{
			{Name: "baseline", Value: "sales.line.min_quantity", AbsentAs: "unavailable"},
		}}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Inputs) != 2 || got.Inputs[0].AbsentAs != "zero" ||
		got.Inputs[1].AbsentAs != "unavailable" ||
		got.Inputs[1].Attribute != "sales.line.min_quantity" ||
		got.Inputs[1].IsLiteral {
		t.Fatalf("declared absence mapping or source reference lost: %+v", got.Inputs)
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

func TestProjectRuleDirectReadsTreatsBareWordsAsLiterals(t *testing.T) {
	// Canonical IDs may be single words, but a rule input is a reference
	// only when it uses the qualified attribute spelling. This matches
	// semantic validation's isCanonicalReference behaviour.
	op := Operator{ID: "sales.is_enabled", Input: OperatorInputTruth, Inputs: []OperatorInputDeclaration{
		{Name: "value", Type: OperatorInputTruth}, {Name: "expected", Type: OperatorInputTruth},
	}}
	rule := Validation{ID: "sales.enabled", Kind: ValidationOperator,
		Attribute: "sales.order.enabled", Operator: op.ID,
		Inputs: []ValidationInputAssignment{{Name: "expected", Value: "true"}}}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Inputs) != 2 || !got.Inputs[1].IsLiteral || got.Inputs[1].Literal != "true" || got.Inputs[1].Attribute != "" {
		t.Fatalf("bare truth literal was mistaken for an attribute: %+v", got.Inputs)
	}
}

func TestProjectRuleDirectReadsPreservesExactDecimalAndQualifiedAttribute(t *testing.T) {
	op := Operator{ID: "sales.in_range", Input: OperatorInputNumber, Inputs: []OperatorInputDeclaration{
		{Name: "value", Type: OperatorInputNumber},
		{Name: "low", Type: OperatorInputNumber},
		{Name: "high", Type: OperatorInputNumber},
	}}
	rule := Validation{ID: "sales.check_quantity", Kind: ValidationOperator,
		Attribute: "sales.line.quantity", Operator: op.ID,
		Inputs: []ValidationInputAssignment{
			{Name: "low", Value: "0.5"},
			{Name: "high", Value: "sales.line.unit_price"},
		},
	}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Inputs) != 3 || !got.Inputs[1].IsLiteral ||
		got.Inputs[1].Literal != "0.5" || got.Inputs[1].Attribute != "" ||
		got.Inputs[2].Attribute != "sales.line.unit_price" || got.Inputs[2].IsLiteral {
		t.Fatalf("numeric literal/attribute boundary changed: %+v", got.Inputs)
	}
}

func TestProjectRuleDirectReadsRecognizesPresenceLiteral(t *testing.T) {
	op := Operator{ID: "sales.check_presence", Input: OperatorInputPresence,
		Inputs: []OperatorInputDeclaration{
			{Name: "value", Type: OperatorInputPresence},
			{Name: "expected", Type: OperatorInputPresence},
		}}
	rule := Validation{ID: "sales.check_present", Kind: ValidationOperator,
		Attribute: "sales.line.note", Operator: op.ID,
		Inputs: []ValidationInputAssignment{{Name: "expected", Value: "present"}}}
	got, err := ProjectRuleDirectReads(rule, []Operator{op})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Inputs) != 2 || !got.Inputs[1].IsLiteral ||
		got.Inputs[1].Literal != "present" || got.Inputs[1].Attribute != "" {
		t.Fatalf("presence literal was treated as a missing attribute: %+v", got.Inputs)
	}
}

func TestProjectRuleDirectReadsRejectsInvalidTypedLiteral(t *testing.T) {
	type testCase struct {
		name  string
		typ   OperatorInput
		value string
	}
	for _, tc := range []testCase{
		{name: "invalid decimal", typ: OperatorInputNumber, value: "0.5abc"},
		{name: "invalid truth", typ: OperatorInputTruth, value: "TRUE"},
		{name: "invalid presence", typ: OperatorInputPresence, value: "unknown"},
		{name: "unquoted text", typ: OperatorInputText, value: "hello"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := Operator{ID: "sales.check_literal", Input: tc.typ,
				Inputs: []OperatorInputDeclaration{
					{Name: "value", Type: tc.typ},
					{Name: "expected", Type: tc.typ},
				}}
			rule := Validation{ID: "sales.check_literal", Kind: ValidationOperator,
				Attribute: "sales.line.value", Operator: op.ID,
				Inputs: []ValidationInputAssignment{{Name: "expected", Value: tc.value}}}
			_, err := ProjectRuleDirectReads(rule, []Operator{op})
			if err == nil || !strings.Contains(err.Error(), "literal or qualified attribute") {
				t.Fatalf("invalid literal %q was accepted or reason omitted: %v", tc.value, err)
			}
		})
	}
}
