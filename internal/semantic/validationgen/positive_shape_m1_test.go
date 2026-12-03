package validationgen_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// M1 of #2831 / #4583: the shape a positive validation must have (an ID, one
// Attribute, no Relation) is written as TEI rules in
// reference/tei-rule-shape/definition and decided by the existing Loader,
// the existing rule surface and the shipped presence implementations
// (tei.presence.is-present / is-absent) selected by that Workspace.
//
// This is the M1 candidate only. goemit still decides the shape with its own
// Go branch (emit.go); M2 replaces that branch, M3 shows the next TEI using it.
// The expectations below are written from the shape #4583 states, not read
// from either implementation, and the comparison with goemit is a separate
// check that the two agree on the same inputs.

const shapeWorkspace = "../../../reference/tei-rule-shape/definition"

const (
	ruleIDAttribute       core.CanonicalID = "tei.positive_validation.rule_id"
	attributeIDAttribute  core.CanonicalID = "tei.positive_validation.attribute_id"
	relationIDAttribute   core.CanonicalID = "tei.positive_validation.relation_id"
	ruleIDIsStated        core.CanonicalID = "tei.positive_validation.rule_id_is_stated"
	attributeIDIsStated   core.CanonicalID = "tei.positive_validation.attribute_id_is_stated"
	relationIDIsNotStated core.CanonicalID = "tei.positive_validation.relation_id_is_not_stated"
)

// candidateReader reads one positive validation declaration as a record of the
// TEI Data tei.positive_validation. A field the caller marks unread is
// reported as not fetched, never as holding no value.
//
// semantic.Validation keeps each field as a Go string, so "no item" and "an
// empty string" cannot be told apart once a declaration is in that struct. The
// reader states the one reading it makes: the empty string is a record that
// holds no value. Whitespace is a value; it is not trimmed.
type candidateReader struct {
	rule   semantic.Validation
	unread map[core.CanonicalID]bool
}

func (r candidateReader) field(attribute core.CanonicalID) (string, bool) {
	switch attribute {
	case ruleIDAttribute:
		return string(r.rule.ID), true
	case attributeIDAttribute:
		return string(r.rule.Attribute), true
	case relationIDAttribute:
		return string(r.rule.Relation), true
	}
	return "", false
}

func (r candidateReader) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	value, known := r.field(attribute)
	if !known {
		return validationeval.PresenceReading{}, fmt.Errorf("tei.positive_validation has no attribute %s", attribute)
	}
	switch {
	case r.unread[attribute]:
		return validationeval.PresenceReading{State: validationeval.ValueNotFetched}, nil
	case value == "":
		return validationeval.PresenceReading{State: validationeval.ValueNull}, nil
	default:
		return validationeval.PresenceReading{State: validationeval.ValuePresent}, nil
	}
}

func (candidateReader) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, fmt.Errorf("the shape rules read presence only")
}

func (candidateReader) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, fmt.Errorf("the shape rules read presence only")
}

// loadShapeRules loads the TEI definition with the real Workspace Loader and
// returns its rules and the operators the Workspace selected implementations
// for, resolved against the implementations this binary ships.
func loadShapeRules(t *testing.T) (map[core.CanonicalID]semantic.Validation, validationeval.Operators) {
	t.Helper()
	loaded, err := workspace.Load(filepath.FromSlash(shapeWorkspace))
	if err != nil {
		t.Fatalf("load the shape definition: %v", err)
	}
	rules := map[core.CanonicalID]semantic.Validation{}
	var declared []semantic.Operator
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			rules[rule.ID] = rule
		}
		declared = append(declared, namespace.Operators...)
	}
	var selections []validationeval.ImplementationSelection
	for _, s := range loaded.OperatorImplementations {
		selections = append(selections, validationeval.ImplementationSelection{
			Operator: core.CanonicalID(s.Operator), Implementation: s.Implementation,
		})
	}
	implementations, err := validationeval.ResolveImplementations(selections, validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("resolve the selected implementations: %v", err)
	}
	return rules, validationeval.Operators{Declared: declared, Implementations: implementations}
}

// answer is one rule's outcome: satisfied, not-satisfied or undecided.
type answer string

const (
	holds     answer = "satisfied"
	fails     answer = "not-satisfied"
	undecided answer = "undecided"
)

func TestPositiveRuleShapeIsDecidedFromTheTEIDefinition(t *testing.T) {
	rules, operators := loadShapeRules(t)
	// Exactly the three rules the definition states, each an operator rule.
	if len(rules) != 3 {
		t.Fatalf("the definition must state exactly three shape rules, got %d: %v", len(rules), rules)
	}
	for _, id := range []core.CanonicalID{ruleIDIsStated, attributeIDIsStated, relationIDIsNotStated} {
		if rules[id].Kind != semantic.ValidationOperator {
			t.Fatalf("rule %s is missing or not decided by an operator: %+v", id, rules[id])
		}
	}

	valid := semantic.Validation{
		ID:        "sales.order_line.quantity_positive",
		Kind:      semantic.ValidationPositive,
		Attribute: "sales.order_line.quantity",
	}
	// Independent expectations, one row per case #4583 names.
	cases := []struct {
		name   string
		change func(*semantic.Validation)
		unread []core.CanonicalID
		want   map[core.CanonicalID]answer
	}{
		{"valid exact shape", nil, nil,
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: holds, relationIDIsNotStated: holds}},
		{"missing rule identity", func(v *semantic.Validation) { v.ID = "" }, nil,
			map[core.CanonicalID]answer{ruleIDIsStated: fails, attributeIDIsStated: holds, relationIDIsNotStated: holds}},
		{"missing referenced attribute", func(v *semantic.Validation) { v.Attribute = "" }, nil,
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: fails, relationIDIsNotStated: holds}},
		{"forbidden relation", func(v *semantic.Validation) { v.Relation = "sales.order.lines" }, nil,
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: holds, relationIDIsNotStated: fails}},
		{"whitespace is a value, not an absence", func(v *semantic.Validation) { v.Relation = " " }, nil,
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: holds, relationIDIsNotStated: fails}},
		// A field nobody read is not a field that holds nothing: the rule
		// about it stays undecided instead of passing as "no Relation".
		{"relation not read", nil, []core.CanonicalID{relationIDAttribute},
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: holds, relationIDIsNotStated: undecided}},
		{"attribute not read", nil, []core.CanonicalID{attributeIDAttribute},
			map[core.CanonicalID]answer{ruleIDIsStated: holds, attributeIDIsStated: undecided, relationIDIsNotStated: holds}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := valid
			if tc.change != nil {
				tc.change(&candidate)
			}
			reader := candidateReader{rule: candidate, unread: map[core.CanonicalID]bool{}}
			for _, a := range tc.unread {
				reader.unread[a] = true
			}
			for id, want := range tc.want {
				decision, err := validationeval.Decide(rules[id], reader, operators)
				if err != nil {
					t.Fatalf("%s: %v", id, err)
				}
				got := answer(decision.Result)
				if decision.Undecided != nil {
					got = undecided
				}
				if got != want {
					t.Errorf("%s: got %s, want %s (undecided=%+v)", id, got, want, decision.Undecided)
				}
			}
		})
	}
}

// The TEI rules and goemit's handwritten branch must agree on every fully read
// candidate before M2 may replace the branch: the shape holds exactly when all
// three rules are satisfied, and goemit refuses exactly those whose shape does
// not hold.
func TestPositiveRuleShapeTEIAgreesWithGoemit(t *testing.T) {
	rules, operators := loadShapeRules(t)
	candidates := []semantic.Validation{
		{ID: "sales.order_line.quantity_positive", Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity"},
		{Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity"},
		{ID: "sales.order_line.quantity_positive", Kind: semantic.ValidationPositive},
		{ID: "sales.order_line.quantity_positive", Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity", Relation: "sales.order.lines"},
		{Kind: semantic.ValidationPositive, Relation: "sales.order.lines"},
	}
	for _, candidate := range candidates {
		shapeHolds := true
		for _, id := range []core.CanonicalID{ruleIDIsStated, attributeIDIsStated, relationIDIsNotStated} {
			decision, err := validationeval.Decide(rules[id], candidateReader{rule: candidate}, operators)
			if err != nil || decision.Undecided != nil {
				t.Fatalf("%+v: %s undecided or failed: %v %+v", candidate, id, err, decision.Undecided)
			}
			shapeHolds = shapeHolds && decision.Result == validationeval.ResultSatisfied
		}
		out := goemit.Emit(goemit.Input{PackageName: "main", Rules: []goemit.Rule{{Validation: candidate, AttributeType: "std.decimal"}}})
		goemitRefused := false
		for _, d := range out.Diagnostics {
			if d.Code == goemit.CodeInvalidRuleShape {
				goemitRefused = true
			}
		}
		if shapeHolds == goemitRefused {
			t.Errorf("%+v: TEI shape holds=%v but goemit refused the shape=%v", candidate, shapeHolds, goemitRefused)
		}
	}
}
