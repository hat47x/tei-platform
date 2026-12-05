package goemit

import (
	"fmt"

	"tei/internal/codegen/goemit/internal/ruleshape"
	"tei/internal/semantic"
)

//go:generate go run ./internal/ruleshapegen -workspace ../../../reference/tei-rule-shape/definition -out internal/ruleshape

// The attributes of tei.PositiveValidation, the record the rule-shape
// definition speaks about (reference/tei-rule-shape/definition).
const (
	shapeRuleID      = "tei.positive_validation.rule_id"
	shapeAttributeID = "tei.positive_validation.attribute_id"
	shapeRelationID  = "tei.positive_validation.relation_id"
)

// positiveShapeHolds reports whether a positive Validation has the shape Emit
// can generate. Which fields must be stated and which must not is not written
// here: it is the TEI definition in reference/tei-rule-shape/definition,
// lowered by goemit itself into internal/ruleshape. This function only binds
// the Validation's fields to that definition's attributes and runs every
// generated rule.
//
// A Validation holds each field as a Go string, so an empty string is the only
// way it can say "not stated": it is read as null, and every field is read.
// A rule that reads an attribute this binding does not know, or that cannot
// decide, is a refusal: Emit never generates from a rule it could not check.
func positiveShapeHolds(v semantic.Validation) bool {
	failed, err := positiveShapeFailures(v)
	return err == nil && len(failed) == 0
}

// positiveShapeFailures returns the IDs of the generated rules v does not
// satisfy, in rule ID order.
func positiveShapeFailures(v semantic.Validation) ([]string, error) {
	fields := map[string]string{
		shapeRuleID:      string(v.ID),
		shapeAttributeID: string(v.Attribute),
		shapeRelationID:  string(v.Relation),
	}
	read := func(attribute string) (ruleshape.PresenceReading, error) {
		value, bound := fields[attribute]
		if !bound {
			return ruleshape.PresenceReading{}, fmt.Errorf("the rule-shape definition reads %s, which a semantic Validation does not carry", attribute)
		}
		if value == "" {
			return ruleshape.PresenceReading{State: "null"}, nil
		}
		return ruleshape.PresenceReading{State: "present"}, nil
	}
	if len(ruleshape.PresenceRules) == 0 {
		return nil, fmt.Errorf("the generated rule-shape package states no rule")
	}
	var failed []string
	for _, rule := range ruleshape.PresenceRules {
		result, reason, err := rule.Check(read)
		if err != nil {
			return nil, fmt.Errorf("rule %s: %w", rule.ID, err)
		}
		switch result {
		case ruleshape.Satisfied:
		case ruleshape.NotSatisfied:
			failed = append(failed, rule.ID)
		default:
			return nil, fmt.Errorf("rule %s is %s (%s)", rule.ID, result, reason)
		}
	}
	return failed, nil
}
