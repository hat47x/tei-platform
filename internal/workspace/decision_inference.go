package workspace

import (
	"fmt"
	"math/big"

	"tei/internal/core"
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
	// Reasons says, for every row, why it applies or does not: which condition
	// held and which did not. It is the explanation a business reader checks the
	// answer against, so it is written in the words of the table.
	Reasons []DecisionRowReason
}

// DecisionRowReason is why one row applies or does not apply to one record.
type DecisionRowReason struct {
	// Row is the row number, counted from 1 as a business reader counts.
	Row int
	// Applies is true when every condition of the row held.
	Applies bool
	// Conditions says, for each input, whether the row's condition held and
	// what the row states and the record holds there.
	Conditions []DecisionConditionReason
}

// DecisionConditionReason is one condition of one row, and whether it held.
type DecisionConditionReason struct {
	Input string
	// Stated is the condition as the table writes it.
	Stated string
	// Held is the value the record holds, rendered the way the table writes
	// values.
	Held string
	// Matched is true when the record is inside the condition.
	Matched bool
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
	if table.HitPolicy != syntax.DecisionHitPolicyUnique && table.HitPolicy != syntax.DecisionHitPolicyFirst {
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
	var reasons []DecisionRowReason
	for i, row := range table.Rows {
		applies, conditions, err := decideDecisionRow(table, row, record)
		if err != nil {
			return DecisionInference{}, err
		}
		reasons = append(reasons, DecisionRowReason{Row: i + 1, Applies: applies, Conditions: conditions})
		if applies {
			matched = append(matched, i+1)
		}
	}
	switch len(matched) {
	case 0:
		return DecisionInference{Outcome: DecisionNoMatch, Reasons: reasons}, nil
	case 1:
		row := table.Rows[matched[0]-1]
		return DecisionInference{Outcome: DecisionMatched, Row: matched[0], Answer: row.Answer, Rows: matched, Reasons: reasons}, nil
	}
	// Under `first` the table's order is a priority: the earliest row that
	// applies answers, and the later ones are still reported as applying so a
	// reader can see that the answer depended on the order. Under `unique`
	// more than one applying row is a conflict, because the table claims
	// exactly one and the order is not a priority.
	if table.HitPolicy == syntax.DecisionHitPolicyFirst {
		row := table.Rows[matched[0]-1]
		return DecisionInference{
			Outcome: DecisionMatched,
			Row:     matched[0],
			Answer:  row.Answer,
			Rows:    matched,
			Reasons: reasons,
		}, nil
	}
	return DecisionInference{Outcome: DecisionConflict, Rows: matched, Reasons: reasons}, nil
}

// decideDecisionRow reports whether one row accepts the record, and why each
// of its conditions held or did not. Every condition is reported, not just the
// first that failed: a reader checking the answer wants to see every input, and
// the first failing condition alone would hide that the others also changed.
func decideDecisionRow(table DecisionTable, row DecisionTableRow, record DecisionRecord) (bool, []DecisionConditionReason, error) {
	applies := true
	reasons := make([]DecisionConditionReason, 0, len(table.Inputs))
	for i, input := range table.Inputs {
		value := record[input.Name]
		condition := row.Conditions[i]
		reason := DecisionConditionReason{Input: input.Name, Stated: decisionConditionText(input, condition)}
		switch input.Input.Type {
		case semantic.OperatorInputNumber:
			if value.Number == nil {
				return false, nil, fmt.Errorf("decision %s: input %s holds no number", table.Operator, input.Name)
			}
			reason.Held = value.Number.RatString()
			reason.Matched = decisionRangeContains(condition.RangeValue, value.Number)
		case semantic.OperatorInputText:
			reason.Held = decisionRenderText(value.Text)
			reason.Matched = condition.ExactValue == value.Text
		case semantic.OperatorInputTruth:
			reason.Held = decisionTruthWord(value.Truth)
			reason.Matched = condition.ExactValue == reason.Held
		default:
			return false, nil, fmt.Errorf("decision %s: input %s is read as %s, which this inference does not decide", table.Operator, input.Name, input.Input.Type)
		}
		if !reason.Matched {
			applies = false
		}
		reasons = append(reasons, reason)
	}
	return applies, reasons, nil
}

// decisionConditionText writes a condition the way the table's cell writes it.
func decisionConditionText(input DecisionInput, condition DecisionCellValue) string {
	if condition.Kind == syntax.DecisionCellNumberRange {
		return renderDecisionRange(condition.RangeValue)
	}
	return renderDecisionExact(input, condition.ExactValue)
}

// decisionRenderText writes a text the way the table writes it.
func decisionRenderText(value string) string {
	return `"` + value + `"`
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

// DecisionBatch is what applying one decision table to many records established.
type DecisionBatch struct {
	// Decision is the operator the table is of.
	Decision core.CanonicalID
	// Records holds one inference per record, in the order they were offered.
	Records []DecisionBatchRecord
}

// DecisionBatchRecord is one record and what the decision made of it.
type DecisionBatchRecord struct {
	// Index is the zero-based position of the record in the call, so a caller
	// can match the answer to the row it offered without relying on a key.
	Index int
	// Inference is what the decision made of the record.
	Inference DecisionInference
}

// DecisionBatchCounts is how many records fell into each outcome. It exists so
// a reader who runs a table over a file sees the shape at a glance, and so a
// decision whose rows leave most records unanswered is visible.
type DecisionBatchCounts struct {
	Matched   int
	NoMatch   int
	Conflict  int
	Undecided int
}

// Counts counts the outcomes of a batch.
func (b DecisionBatch) Counts() DecisionBatchCounts {
	var counts DecisionBatchCounts
	for _, record := range b.Records {
		switch record.Inference.Outcome {
		case DecisionMatched:
			counts.Matched++
		case DecisionNoMatch:
			counts.NoMatch++
		case DecisionConflict:
			counts.Conflict++
		case DecisionUndecided:
			counts.Undecided++
		}
	}
	return counts
}

// ApplyDecisionTableToRecords applies one decision table to many records.
//
// The records are judged independently: one record's answer never changes
// another's. A record that cannot be decided (a value missing or unread) stays
// in the batch as undecided rather than stopping the run, because a caller
// reviewing a file wants to see every row it offered, not only the rows that
// were decided before the first problem.
//
// What this does not claim: the records are the ones the caller offered. The
// batch does not read a database, does not prove the records are every record
// of the business, and does not decide whether the answers are the business's.
func ApplyDecisionTableToRecords(table DecisionTable, records []DecisionRecord) (DecisionBatch, error) {
	if table.HitPolicy != syntax.DecisionHitPolicyUnique {
		return DecisionBatch{}, fmt.Errorf("decision %s has hit policy %q, which this inference does not decide", table.Operator, table.HitPolicy)
	}
	batch := DecisionBatch{Decision: table.Operator, Records: make([]DecisionBatchRecord, 0, len(records))}
	for index, record := range records {
		inference, err := ApplyDecisionTable(table, record)
		if err != nil {
			return DecisionBatch{}, fmt.Errorf("record %d: %w", index, err)
		}
		batch.Records = append(batch.Records, DecisionBatchRecord{Index: index, Inference: inference})
	}
	return batch, nil
}
