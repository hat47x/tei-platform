package workspace

import (
	"math/big"
	"tei/internal/core"

	"tei/internal/decisiontable"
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
//
// The meaning of the answer lives once, in internal/decisiontable
// (§77): this wrapper carries the caller's table and record into the shared
// types, asks the shared evaluator, and carries the answer back into the
// shapes this package's callers read. The conformance test in this package
// still asks this wrapper and the shared evaluator the same questions.
func ApplyDecisionTable(table DecisionTable, record DecisionRecord) (DecisionInference, error) {
	inference, err := decisiontable.ApplyDecisionTable(table.AsDecisionTable(), sharedRecord(record))
	if err != nil {
		return DecisionInference{}, err
	}
	return workspaceInference(inference), nil
}

// DecisionBatch holds what one table made of many records.
type DecisionBatch struct {
	// Decision is the operator the table is of.
	Decision core.CanonicalID
	// Records are the inferences, in the order the caller gave the records.
	Records []DecisionBatchRecord
}

// DecisionBatchRecord is one record's inference, with the index the caller
// gave the record.
type DecisionBatchRecord struct {
	Index     int
	Inference DecisionInference
}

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
// The batch is the same question asked of every record independently, so it
// delegates to the shared batch (§77). The duplicated form refused a `first`
// table where the shared one answered it; the audit
// (DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08 §4.3) named that
// divergence as a defect waiting for whoever connected either. This wrapper
// adopts the shared behavior: both hit policies are answered, like the
// single-record form above.
func ApplyDecisionTableToRecords(table DecisionTable, records []DecisionRecord) (DecisionBatch, error) {
	batch, err := decisiontable.ApplyDecisionTableToRecords(table.AsDecisionTable(), sharedRecords(records))
	if err != nil {
		return DecisionBatch{}, err
	}
	out := DecisionBatch{Decision: batch.Decision, Records: make([]DecisionBatchRecord, 0, len(batch.Records))}
	for _, record := range batch.Records {
		out.Records = append(out.Records, DecisionBatchRecord{Index: record.Index, Inference: workspaceInference(record.Inference)})
	}
	return out, nil
}
