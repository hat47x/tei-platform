package workspaceinput

import (
	"fmt"

	"tei/internal/codegen/cemit"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// PrepareC lowers every Rule of the loaded Workspace into one C bundle input.
// It refuses the bundle if any Rule cannot be lowered.
//
// Unlike the Go paths, presence and relation-unique rules need no
// type resolution. A decimal or date rule still resolves its types,
// and a rule whose types cemit cannot generate is refused with the reason.
//
// A Workspace with no such rule is an error: a generation that silently
// produces an empty bundle would look like one that checks nothing.
func PrepareC(loaded workspace.Result, prefix string, scale uint8) (cemit.Input, error) {
	input := cemit.Input{
		Prefix:  prefix,
		Scale:   scale,
		MaxKeys: loaded.Limits.UniqueMaxKeys,
		MaxRows: loaded.Limits.OverlapMaxRows,
	}
	if prefix == "" {
		input.Prefix = "tei"
	}
	types := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range loaded.World.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if _, exists := types[attribute.ID]; exists {
					return input, fmt.Errorf("attribute %s is declared more than once", attribute.ID)
				}
				types[attribute.ID] = attribute.TypeRef
			}
		}
	}
	implementations := map[core.CanonicalID]string{}
	for _, selection := range loaded.OperatorImplementations {
		id := core.CanonicalID(selection.Operator)
		if _, exists := implementations[id]; exists {
			return input, fmt.Errorf("operator %s has multiple implementation selections", id)
		}
		implementations[id] = selection.Implementation
	}
	var overlapDiagnostics map[string]string
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			switch rule.Kind {
			case semantic.ValidationPositive:
				attributeType, declared := types[rule.Attribute]
				if !declared {
					return input, fmt.Errorf("validation %s reads attribute %s, which the Workspace does not declare", rule.ID, rule.Attribute)
				}
				if !isNumericCType(attributeType) {
					return input, fmt.Errorf("validation %s is a positive rule over %s, which cemit does not generate", rule.ID, attributeType)
				}
				input.Rules = append(input.Rules, cemit.Rule{Validation: rule, AttributeType: attributeType})
			case semantic.ValidationOperator:
				implementation, selected := implementations[rule.Operator]
				if !selected {
					return cemit.Input{}, fmt.Errorf("validation %s uses operator %s with no implementation selection", rule.ID, rule.Operator)
				}
				// The built-in non-negative implementation lowers as its own
				// C kind: it accepts zero, which the positive kind does not.
				if implementation == "tei.number.non-negative" {
					if !isNumericCType(types[rule.Attribute]) {
						return input, fmt.Errorf("validation %s is a non-negative rule over %s, which cemit does not generate", rule.ID, types[rule.Attribute])
					}
					input.Rules = append(input.Rules, cemit.Rule{
						Validation: rule, AttributeType: types[rule.Attribute], NonNegative: true,
					})
					continue
				}
				if implementation != "tei.number.within" {
					return cemit.Input{}, fmt.Errorf("validation %s selects implementation %s, which cemit does not generate", rule.ID, implementation)
				}
				var high core.CanonicalID
				for _, assignment := range rule.Inputs {
					if assignment.Name == "high" {
						if high != "" {
							return input, fmt.Errorf("validation %s assigns high more than once", rule.ID)
						}
						high = core.CanonicalID(assignment.Value)
					}
				}
				if !isNumericCType(types[rule.Attribute]) || !isNumericCType(types[high]) {
					return input, fmt.Errorf("validation %s requires resolved numeric value and high attributes", rule.ID)
				}
				var operator semantic.Operator
				for _, candidate := range loaded.World.Semantics {
					for _, declared := range candidate.Operators {
						if declared.ID == rule.Operator {
							operator = declared
						}
					}
				}
				if operator.ID == "" {
					return input, fmt.Errorf("validation %s uses operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
				}
				rule.Inputs = slicesClone(rule.Inputs)
				operator.Inputs = slicesClone(operator.Inputs)
				input.Rules = append(input.Rules, cemit.Rule{
					Validation: rule, AttributeType: types[rule.Attribute],
					Within: &cemit.WithinBinding{Operator: operator, Implementation: implementation,
						HighAttribute: high, HighAttributeType: types[high]},
				})
			case semantic.ValidationNotAfter:
				if types[rule.Attribute] != "std.date" || types[rule.Compared] != "std.date" {
					return input, fmt.Errorf("validation %s requires resolved std.date attributes on both sides", rule.ID)
				}
				input.Rules = append(input.Rules, cemit.Rule{
					Validation: rule, AttributeType: "std.date", ComparedType: "std.date",
				})
			case semantic.ValidationNoOverlap:
				if overlapDiagnostics == nil {
					overlapDiagnostics = semanticRuleErrors(loaded.World)
				}
				if reason, bad := overlapDiagnostics[string(rule.ID)]; bad {
					return cemit.Input{}, fmt.Errorf("invalid no-overlap rule %s: %s", rule.ID, reason)
				}
				input.Rules = append(input.Rules, cemit.Rule{
					Validation: rule, AttributeType: "std.date", ComparedType: "std.date",
				})
			case semantic.ValidationRelationUnique:
				input.Rules = append(input.Rules, cemit.Rule{Validation: rule})
			case semantic.ValidationRequiredIf:
				if rule.Compared == "" {
					return input, fmt.Errorf("validation %s names no attribute that makes %s required", rule.ID, rule.Attribute)
				}
				input.Rules = append(input.Rules, cemit.Rule{Validation: rule})
			default:
				return input, fmt.Errorf("validation %s is of kind %q, which cemit does not generate", rule.ID, rule.Kind)
			}
		}
	}
	if len(input.Rules) == 0 {
		return input, fmt.Errorf("the Workspace has no rule cemit can generate")
	}
	return input, nil
}

// semanticRuleErrors reuses Workspace validation for rules that require
// resolved types and a subject inside the declared relation.
func semanticRuleErrors(world ir.World) map[string]string {
	reasons := make(map[string]string)
	for _, diagnostic := range validation.Validate(world) {
		if diagnostic.Severity == validation.Error && diagnostic.Subject != nil &&
			diagnostic.Subject.Kind == "semantic-validation" {
			id := diagnostic.Subject.ID
			if _, recorded := reasons[id]; !recorded {
				reasons[id] = diagnostic.Code + ": " + diagnostic.Message
			}
		}
	}
	return reasons
}

// slicesClone is slices.Clone for the rule inputs, kept here so the file does
// not import slices for one call.
func slicesClone[T any](values []T) []T {
	if values == nil {
		return nil
	}
	out := make([]T, len(values))
	copy(out, values)
	return out
}

// isNumericCType reports whether a declared attribute type is one of the
// numeric roots the C bundle represents. The evaluator carries every number
// as a rational, and the C decimal is a fixed-point 96-bit at the generation's
// scale, so std.integer and std.money lower to the same representation as
// std.decimal: what differs is how a host reads the value, which the caller
// does with the parser for the declared type.
func isNumericCType(id core.CanonicalID) bool {
	switch id {
	case "std.integer", "std.decimal", "std.money":
		return true
	}
	return false
}
