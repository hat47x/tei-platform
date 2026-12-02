package workspace

import (
	"fmt"
	"math/big"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A decision table answers one question about one record. This file applies
// one to a record: it says which row applies, or that none does, or that the
// record does not let it be decided.
//
// The result distinguishes what the table can say:
//
//	matched        exactly one row applies, and the record holds every value
//	               the row's conditions need
//	no-match       the record holds every value the table reads, and no row
//	               applies
//	conflict       more than one row applies; unique needs exactly one
//	undecided      a value the table reads is missing or was not read, so
//	               whether a row applies cannot be told
//
// A record with a value of the wrong type for the input is refused rather than
// read as a near value. A decision is not a rule: it does not say the record
// is valid, and the answer it returns is not a permission or a commit.
//
// The inference is over one record. It does not read a database, and a
// "no-match" is about the record it was given, not about every record the
// business has.

// DecisionOutcome is what applying one decision table to one record established.
type DecisionOutcome string

const (
	// DecisionMatched: one row applies.
	DecisionMatched DecisionOutcome = "matched"
	// DecisionNoMatch: the record holds every value the table reads, and no
	// row applies.
	DecisionNoMatch DecisionOutcome = "no-match"
	// DecisionConflict: more than one row applies, under a hit policy that
	// selects exactly one.
	DecisionConflict DecisionOutcome = "conflict"
	// DecisionUndecided: a value the table reads is missing or was not read.
	DecisionUndecided DecisionOutcome = "undecided"
)

// DecisionInference is what one decision table made of one record.
type DecisionInference struct {
	Outcome DecisionOutcome
	// Row is the row number that applies, counted from 1 as a business reader
	// counts the rows of the table. It is set only when Outcome is
	// DecisionMatched.
	Row int
	// Answer is the answer the matched row states, as written. It is set only
	// when Outcome is DecisionMatched.
	Answer string
	// Rows are every row that applies. It is set when Outcome is matched (one
	// row) or conflict (more than one).
	Rows []int
	// Missing names the inputs whose value the record did not hold, in table
	// order. It is set only when Outcome is DecisionUndecided.
	Missing []string
	// Unread names the inputs the reader did not fetch, in table order. It is
	// set only when Outcome is DecisionUndecided.
	Unread []string
}

// DecisionRecord is one record offered to a decision: for each input of the
// table, the value the record holds, or that it holds none, or that nobody
// read it.
type DecisionRecord map[string]DecisionInputValue

// DecisionInputValueState is what a record states about one input.
type DecisionInputValueState string

const (
	// DecisionValuePresent: the record holds a value of the input's type.
	DecisionValuePresent DecisionInputValueState = "present"
	// DecisionValueNull: the record holds no value for the input.
	DecisionValueNull DecisionInputValueState = "null"
	// DecisionValueNotFetched: nobody read the input for this record. It is
	// not the same as holding no value.
	DecisionValueNotFetched DecisionInputValueState = "not-fetched"
)

// DecisionInputValue is one input's value in one record.
type DecisionInputValue struct {
	State DecisionInputValueState
	// Number, Text and Truth hold the value for each input kind the table
	// reads. A value of the wrong kind for the input is refused, not coerced.
	Number *big.Rat
	Text   string
	Truth  bool
}

// ApplyDecisionTable applies one decision table to one record.
func ApplyDecisionTable(table DecisionTable, record DecisionRecord) (DecisionInference, error) {
	if table.HitPolicy != syntax.DecisionHitPolicyUnique {
		return DecisionInference{}, fmt.Errorf("decision %s has hit policy %q, which this inference does not decide", table.Operator, table.HitPolicy)
	}

	// A value nobody read leaves the question open; a value the record does
	// not hold also leaves it open, because no row can be shown to apply or not
	// to apply without it. An input the record does not mention at all is the
	// same as one nobody read: the caller stated nothing about it, and filling
	// it in from a default would answer a question the record does not answer.
	var missing, unread []string
	for _, input := range table.Inputs {
		value, stated := record[input.Name]
		if !stated {
			unread = append(unread, input.Name)
			continue
		}
		switch value.State {
		case DecisionValueNotFetched:
			unread = append(unread, input.Name)
		case DecisionValueNull:
			missing = append(missing, input.Name)
		case DecisionValuePresent:
		default:
			return DecisionInference{}, fmt.Errorf("decision %s: input %s is in the unknown state %q", table.Operator, input.Name, value.State)
		}
	}
	// A reason that reading more could settle comes before one it could not.
	if len(unread) != 0 {
		return DecisionInference{Outcome: DecisionUndecided, Unread: unread, Missing: missing}, nil
	}
	if len(missing) != 0 {
		return DecisionInference{Outcome: DecisionUndecided, Missing: missing}, nil
	}

	var matched []int
	for i, row := range table.Rows {
		applies, err := decisionRowApplies(table, row, record)
		if err != nil {
			return DecisionInference{}, err
		}
		if applies {
			matched = append(matched, i+1)
		}
	}
	switch len(matched) {
	case 0:
		return DecisionInference{Outcome: DecisionNoMatch}, nil
	case 1:
		row := table.Rows[matched[0]-1]
		return DecisionInference{Outcome: DecisionMatched, Row: matched[0], Answer: row.Answer, Rows: matched}, nil
	}
	return DecisionInference{Outcome: DecisionConflict, Rows: matched}, nil
}

// decisionRowApplies reports whether one row accepts the record.
func decisionRowApplies(table DecisionTable, row DecisionTableRow, record DecisionRecord) (bool, error) {
	for i, input := range table.Inputs {
		value := record[input.Name]
		condition := row.Conditions[i]
		switch input.Input.Type {
		case semantic.OperatorInputNumber:
			if value.Number == nil {
				return false, fmt.Errorf("decision %s: input %s holds no number", table.Operator, input.Name)
			}
			if !decisionRangeContains(condition.RangeValue, value.Number) {
				return false, nil
			}
		case semantic.OperatorInputText:
			if condition.ExactValue != value.Text {
				return false, nil
			}
		case semantic.OperatorInputTruth:
			if condition.ExactValue != decisionTruthWord(value.Truth) {
				return false, nil
			}
		default:
			return false, fmt.Errorf("decision %s: input %s is read as %s, which this inference does not decide", table.Operator, input.Name, input.Input.Type)
		}
	}
	return true, nil
}

// decisionRangeContains reports whether a number is inside a range, keeping the
// open and closed ends of the range apart.
func decisionRangeContains(r syntax.DecisionRange, value *big.Rat) bool {
	if r.Lower != nil {
		switch comparison := value.Cmp(r.Lower); {
		case comparison < 0:
			return false
		case comparison == 0 && !r.LowerClosed:
			return false
		}
	}
	if r.Upper != nil {
		switch comparison := value.Cmp(r.Upper); {
		case comparison > 0:
			return false
		case comparison == 0 && !r.UpperClosed:
			return false
		}
	}
	return true
}

// decisionTruthWord writes a truth the way a cell of a decision table writes it.
func decisionTruthWord(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
