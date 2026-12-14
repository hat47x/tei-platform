package modelcases

import (
	"fmt"
	"math/big"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// decideForVerification is the evaluator the verification path asks about one
// rule. It is a variable for exactly one purpose: the fixed-candidate mutant
// harness (mutant_test.go) replaces it with a deliberately wrong evaluator and
// proves that the hand-written fixture — whose Expected stays unchanged —
// detects the wrong answer. Production code never replaces it, so everywhere
// else the value is the shipped evaluator.
var decideForVerification = validationeval.Decide

// caseSource is one synthesized record read the way a rule reads a record.
//
// Every value of one case belongs to one read: the case is one record written
// together, so a rule that reads two of its attributes reads them from the same
// statement rather than from two reads that could disagree about what the
// record held (decision section 14.2 B-10).
type caseSource struct {
	caseID string
	cells  map[core.CanonicalID]Cell
}

func (s caseSource) ReadAttempt(core.CanonicalID) (string, bool) {
	return "case " + s.caseID, true
}

func (s caseSource) stateOf(attribute core.CanonicalID) validationeval.ValueState {
	cell, known := s.cells[attribute]
	if !known {
		return validationeval.ValueNotFetched
	}
	switch cell.State {
	case CellPresent:
		return validationeval.ValuePresent
	case CellNull:
		return validationeval.ValueNull
	case CellNotGenerated:
		return validationeval.ValueNotFetched
	}
	return validationeval.ValueNotFetched
}

func (s caseSource) writtenValue(attribute core.CanonicalID) string {
	cell, known := s.cells[attribute]
	if !known || cell.State != CellPresent {
		return ""
	}
	return cell.Value
}

func (s caseSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	state := s.stateOf(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.NumberReading{State: state}, nil
	}
	text := s.writtenValue(attribute)
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return validationeval.NumberReading{}, fmt.Errorf("case %s writes %q for numeric attribute %s, which is not a number", s.caseID, text, attribute)
	}
	return validationeval.NumberReading{State: validationeval.ValuePresent, Value: value}, nil
}

func (s caseSource) ReadDate(attribute core.CanonicalID) (validationeval.DateReading, error) {
	state := s.stateOf(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.DateReading{State: state}, nil
	}
	text := s.writtenValue(attribute)
	day, err := semantic.ParseCalendarDate(text)
	if err != nil {
		return validationeval.DateReading{}, fmt.Errorf("case %s writes %q for date attribute %s: %w", s.caseID, text, attribute, err)
	}
	return validationeval.DateReading{State: validationeval.ValuePresent, Value: day}, nil
}

func (s caseSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	state := s.stateOf(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.TextReading{State: state}, nil
	}
	return validationeval.TextReading{State: validationeval.ValuePresent, Value: s.writtenValue(attribute)}, nil
}

func (s caseSource) ReadTruth(attribute core.CanonicalID) (validationeval.TruthReading, error) {
	state := s.stateOf(attribute)
	if state != validationeval.ValuePresent {
		return validationeval.TruthReading{State: state}, nil
	}
	text := s.writtenValue(attribute)
	switch text {
	case "true":
		return validationeval.TruthReading{State: validationeval.ValuePresent, Value: true}, nil
	case "false":
		return validationeval.TruthReading{State: validationeval.ValuePresent, Value: false}, nil
	}
	return validationeval.TruthReading{}, fmt.Errorf("case %s writes %q for truth attribute %s, which is not true or false", s.caseID, text, attribute)
}

// ReadPresence reports whether the record holds a value. It is not derived from
// a typed value: a rule about presence and a rule about a number ask different
// questions.
func (s caseSource) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	return validationeval.PresenceReading{State: s.stateOf(attribute)}, nil
}

func (s caseSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	// A rule over a relation is not derived by this generator, so this reading
	// is never asked for one. It answers with the one record's value rather
	// than a silently empty relation.
	reading := validationeval.RelationReading{Coverage: validationeval.CoverageComplete}
	switch s.stateOf(attribute) {
	case validationeval.ValuePresent:
		reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValuePresent, Key: "text:" + s.writtenValue(attribute)})
	case validationeval.ValueNull:
		reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValueNull})
	default:
		reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValueNotFetched})
	}
	return reading, nil
}

// verifyExpectation asks the evaluator about one case and compares its answer
// with the derived expectation.
//
// The check's Got is empty exactly when the evaluator did not answer; such a
// check is counted as not evaluated and never as a disagreement.
func verifyExpectation(facts workspaceFacts, source caseSource, expectation Expectation, operators validationeval.Operators) Check {
	check := Check{CaseID: source.caseID, RuleID: expectation.RuleID, Expected: expectation.Expected}
	if expectation.Expected == ExpectNotDerived {
		return check
	}
	rule, known := facts.ruleByID[core.CanonicalID(expectation.RuleID)]
	if !known {
		check.Detail = "the loaded model does not declare this rule"
		return check
	}
	// A rule over a relation cannot be answered by one record, so this source
	// must not answer it. VerifyExisting accepts reports from elsewhere, and a
	// caller could otherwise present one synthesized record as a completely
	// read relation and read "satisfied" from it.
	if relationScopedRule(rule, operators) {
		check.Detail = "the rule reads a relation; one synthesized record is not that relation and the rule was not asked"
		return check
	}
	decision, err := decideForVerification(rule, source, operators)
	if err != nil {
		check.Detail = "the rule could not be asked: " + err.Error()
		return check
	}
	if decision.Undecided != nil {
		check.Got = ExpectUndecided
		check.Detail = decision.Undecided.String()
	} else {
		check.Got = string(decision.Result)
	}
	check.Agrees = check.Got == expectation.Expected
	return check
}

// verifyCase maps one case's cells back to the attributes they belong to. The
// case lists its cells in the Data element's attribute order.
func verifyCase(facts workspaceFacts, c Case) map[core.CanonicalID]Cell {
	data := facts.dataByID[core.CanonicalID(c.DataID)]
	ids := facts.attributesByData[data.ID]
	out := make(map[core.CanonicalID]Cell, len(ids))
	for index, id := range ids {
		if index < len(c.Cells) {
			out[id] = c.Cells[index]
		}
	}
	return out
}

// relationScopedRule reports whether the rule reads every row of a relation.
// Such a rule is not asked about one synthesized record: that record is not the
// relation, and a complete-looking single row would be a fabricated coverage.
func relationScopedRule(rule semantic.Validation, operators validationeval.Operators) bool {
	switch rule.Kind {
	case semantic.ValidationRelationUnique, semantic.ValidationNoOverlap:
		return true
	case semantic.ValidationOperator:
		for _, contract := range operators.Declared {
			if contract.ID != rule.Operator {
				continue
			}
			for _, input := range contractInputs(contract) {
				if input.OfEachRow {
					return true
				}
			}
		}
	}
	return false
}
