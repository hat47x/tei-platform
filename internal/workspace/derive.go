package workspace

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// DerivedInput is one truth input filled from the decision's derivations.
//
// Value is "true" or "false" exactly when the rules decided it. When Value is
// empty the input stayed undecided and Undecided says why; an undecided input is
// not filled with a default.
type DerivedInput struct {
	// Input is the input the derivation fills.
	Input string
	// Value is "true" or "false" when the rules decided the input.
	Value string
	// Undecided is why the input stayed undecided.
	Undecided string
	// Rules are the rules the mark declares for this input, in written order.
	// They are the declared references, not the set the evaluation reached:
	// short-circuiting can leave a later declared rule unread.
	Rules []core.CanonicalID
	// EvaluatedRules contains only rules actually evaluated, in evaluation order.
	EvaluatedRules []core.CanonicalID
	// UndecidedReasons preserves the observed causes when this input stays undecided.
	UndecidedReasons []DerivedUndecidedReason
}

// DerivedUndecidedReason associates an existing rule-level reason with its rule.
type DerivedUndecidedReason struct {
	Rule  core.CanonicalID
	Cause validationeval.Undecided
}

// DeriveInputs evaluates the decision's declared derivations over one record.
//
// Each derivation is the conjunction of its rules: a rule that is not satisfied
// makes the input false, every rule satisfied makes it true, and a rule that
// cannot be decided leaves the input undecided unless another rule already says
// it is false. An undecided input is not written into the returned map, so a
// caller that fills only what it read leaves the rest to the caller's values or
// to the decision's undecided answer.
func DeriveInputs(loaded Result, table DecisionTable, record Record) (map[string]string, []DerivedInput, error) {
	return DeriveInputsFrom(loaded, table, RecordSource{Values: record})
}

// DeriveInputsFrom is DeriveInputs over any reader of one record, so a row read
// from a database is judged by the same derivation as a record in a file.
func DeriveInputsFrom(loaded Result, table DecisionTable, source validationeval.StatefulSource) (map[string]string, []DerivedInput, error) {
	if len(table.Derivations) == 0 {
		return nil, nil, nil
	}
	rules := map[core.CanonicalID]semantic.Validation{}
	declared := make([]semantic.Operator, 0)
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			rules[rule.ID] = rule
		}
		declared = append(declared, namespace.Operators...)
	}
	// A rule of kind operator is decided by the implementation the Workspace
	// selected. The runner is the same resolution the validator uses; a
	// selection that cannot be resolved is an error, never a satisfied rule.
	selections := make([]validationeval.ImplementationSelection, 0, len(loaded.OperatorImplementations))
	for _, selection := range loaded.OperatorImplementations {
		selections = append(selections, validationeval.ImplementationSelection{
			Operator:       core.CanonicalID(selection.Operator),
			Implementation: selection.Implementation,
		})
	}
	implementations, err := validationeval.ResolveImplementations(selections, validationeval.BuiltinImplementations(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("the Workspace's operator implementation selection cannot be resolved: %w", err)
	}
	operators := validationeval.Operators{Declared: declared, Implementations: implementations}
	values := map[string]string{}
	derived := make([]DerivedInput, 0, len(table.Derivations))
	for _, derivation := range table.Derivations {
		result := DerivedInput{Input: derivation.Input, Rules: derivation.Rules}
		falseRule := core.CanonicalID("")
		undecided := ""
		for _, ruleID := range derivation.Rules {
			rule, declared := rules[ruleID]
			if !declared {
				return nil, nil, fmt.Errorf("the derivation of input %s names rule %s, but no source declares that rule", derivation.Input, ruleID)
			}
			decision, err := validationeval.Decide(rule, source, operators)
			if err != nil {
				// An observed evaluation error is not a missing value.
				// Return it before a later false can hide it.
				return nil, nil, fmt.Errorf("derive input %s from rule %s: %w", derivation.Input, ruleID, err)
			}
			result.EvaluatedRules = append(result.EvaluatedRules, ruleID)
			if decision.Result == validationeval.ResultNotSatisfied {
				falseRule = ruleID
				break
			}
			if decision.Result != validationeval.ResultSatisfied {
				undecided = fmt.Sprintf("rule %s is undecided", ruleID)
				if decision.Undecided != nil {
					result.UndecidedReasons = append(result.UndecidedReasons, DerivedUndecidedReason{Rule: ruleID, Cause: *decision.Undecided})
				}
			}
		}
		switch {
		case falseRule != "":
			result.Value = "false"
			// An earlier undecided rule is not a reason for a decided input.
			result.UndecidedReasons = nil
		case undecided != "":
			result.Undecided = undecided
		default:
			result.Value = "true"
		}
		if result.Value != "" {
			values[derivation.Input] = result.Value
		}
		derived = append(derived, result)
	}
	return values, derived, nil
}
