package workspace

import (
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

// The record and the answer of a decision are one meaning decided in one
// place (§97): these names are aliases of the shared types, so this package's
// callers read the shapes they already read while the meaning is written only
// in internal/decisiontable.

type DecisionOutcome = decisiontable.DecisionOutcome

const (
	DecisionMatched   = decisiontable.DecisionMatched
	DecisionNoMatch   = decisiontable.DecisionNoMatch
	DecisionConflict  = decisiontable.DecisionConflict
	DecisionUndecided = decisiontable.DecisionUndecided
)

type DecisionInference = decisiontable.DecisionInference

type DecisionRowReason = decisiontable.DecisionRowReason

type DecisionConditionReason = decisiontable.DecisionConditionReason

// DecisionRecord is one record offered to a decision: for each input of the
// table, the value the record holds, or that it holds none, or that nobody
// read it.
type DecisionRecord = decisiontable.DecisionRecord

type DecisionInputValueState = decisiontable.DecisionInputValueState

const (
	DecisionValuePresent    = decisiontable.DecisionValuePresent
	DecisionValueNull       = decisiontable.DecisionValueNull
	DecisionValueNotFetched = decisiontable.DecisionValueNotFetched
)

type DecisionInputValue = decisiontable.DecisionInputValue

// ApplyDecisionTable applies one decision table to one record.
//
// The meaning of the answer lives once, in internal/decisiontable
// (§77): this wrapper carries the caller's table and record into the shared
// types, asks the shared evaluator, and carries the answer back into the
// shapes this package's callers read. The conformance test in this package
// still asks this wrapper and the shared evaluator the same questions.
func ApplyDecisionTable(table DecisionTable, record DecisionRecord) (DecisionInference, error) {
	return decisiontable.ApplyDecisionTable(table.AsDecisionTable(), record)
}

// The batch types are aliases of the shared ones, for the same reason: the
// meaning is written once. The shared type carries the Counts method this
// package used to declare.

type DecisionBatch = decisiontable.DecisionBatch

type DecisionBatchRecord = decisiontable.DecisionBatchRecord

type DecisionBatchCounts = decisiontable.DecisionBatchCounts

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
	return decisiontable.ApplyDecisionTableToRecords(table.AsDecisionTable(), records)
}
