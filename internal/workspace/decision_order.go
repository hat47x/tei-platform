package workspace

import (
	"tei/internal/core"
	"tei/internal/decisiontable"
)

// The ordered evaluation (the order a table states with `after`, and the feed
// of the earlier answer into an input) lives in the shared decisiontable
// package, beside ApplyDecisionTable. The reason is written there: evaluation
// reads a set of tables and a record, and nothing in it reads a Workspace, so
// a reader that applies a decision to rows that came from a database follows
// the same order without importing the loader.
//
// This file keeps the names this package's API already published (the CLI and
// the tests call them with a loaded Result) and converts to the shared types at
// the edge. The two evaluators are two implementations of one meaning (§76);
// the conversions here are the seam between them, written out field by field
// because Go does not unify two named types with the same shape.

// The ordered answer is one meaning decided in one place (§97): these names
// are aliases of the shared types, so this package's callers read the shapes
// they already read while the meaning is written only in internal/decisiontable.

type DecisionOrderedInference = decisiontable.DecisionOrderedInference

type DecisionPredecessorAnswer = decisiontable.DecisionPredecessorAnswer

// DecisionAnswerBinding states that a decision's answer feeds one input of the
// decision that is applied after it.
type DecisionAnswerBinding = decisiontable.DecisionAnswerBinding

type DecisionOrderedBatch = decisiontable.DecisionOrderedBatch

type DecisionOrderedBatchRecord = decisiontable.DecisionOrderedBatchRecord

// orderedTables returns the decisions of one Load as the shared evaluator reads
// them: the meaning alone, with the order and the feed the marks state.
func orderedTables(loaded Result) decisiontable.DecisionTables {
	tables := make(decisiontable.DecisionTables, 0, len(loaded.DecisionTables))
	for _, table := range loaded.DecisionTables {
		tables = append(tables, table.AsDecisionTable())
	}
	return tables
}

// ApplyOrderedDecision decides a decision with the answers of the decisions it
// is applied after. See decisiontable.ApplyOrderedDecision for the meaning.
func ApplyOrderedDecision(
	loaded Result,
	operator core.CanonicalID,
	record DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedInference, error) {
	return decisiontable.ApplyOrderedDecision(orderedTables(loaded), operator, record, bindings)
}

// ApplyOrderedDecisionToRecords applies an ordered decision to every record.
// Each record is decided independently. See
// decisiontable.ApplyOrderedDecisionToRecords for the meaning.
func ApplyOrderedDecisionToRecords(
	loaded Result,
	operator core.CanonicalID,
	records []DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedBatch, error) {
	return decisiontable.ApplyOrderedDecisionToRecords(orderedTables(loaded), operator, records, bindings)
}
