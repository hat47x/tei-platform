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

// DecisionOrderedInference is what applying a decision after its stated
// predecessors established for one record. The inference is this package's own
// type, because the CLI reads its reasons, missing and unread inputs as the
// fields the plain inference already publishes.
type DecisionOrderedInference struct {
	// Operator is the decision that answered.
	Operator core.CanonicalID
	// Inference is what that decision made of the record once its predecessors'
	// answers were offered to it.
	Inference DecisionInference
	// Predecessors holds one entry per predecessor the order made this decision
	// read, in the order they were decided.
	Predecessors []DecisionPredecessorAnswer
}

// DecisionPredecessorAnswer is one decision decided before the decision that
// read it.
type DecisionPredecessorAnswer struct {
	// Operator is the predecessor's operator.
	Operator core.CanonicalID
	// Inference is what the predecessor made of the same record.
	Inference DecisionInference
	// Input is the input of the later decision the predecessor's answer feeds.
	Input string
	// Offered is true when the predecessor matched and its answer was offered
	// to the later decision. It is false when the predecessor did not answer, in
	// which case the later decision reads the input as not fetched.
	Offered bool
	// Predecessors preserves this predecessor's own evidence, recursively.
	// A cycle cut is a terminal observation, not a fabricated answer.
	Predecessors []DecisionPredecessorAnswer
	CycleCut     bool
}

// DecisionAnswerBinding states that a decision's answer feeds one input of the
// decision that is applied after it.
type DecisionAnswerBinding = decisiontable.DecisionAnswerBinding

// DecisionOrderedBatch is what applying an ordered decision to a set of records
// established.
type DecisionOrderedBatch struct {
	// Decision is the operator the table is of.
	Decision core.CanonicalID
	// Records holds one ordered inference per record, in the order they were
	// offered.
	Records []DecisionOrderedBatchRecord
}

// DecisionOrderedBatchRecord is one record and the decisions that answered it.
type DecisionOrderedBatchRecord struct {
	// Index is the zero-based position of the record in the call, so a caller
	// can match the answer to the record it offered without relying on a key.
	Index int
	// Ordered is what the later decision, and the predecessors it read, made of
	// the record.
	Ordered DecisionOrderedInference
}

// orderedTables returns the decisions of one Load as the shared evaluator reads
// them: the meaning alone, with the order and the feed the marks state.
func orderedTables(loaded Result) decisiontable.DecisionTables {
	tables := make(decisiontable.DecisionTables, 0, len(loaded.DecisionTables))
	for _, table := range loaded.DecisionTables {
		tables = append(tables, table.AsDecisionTable())
	}
	return tables
}

// sharedRecord converts a record of this package's types into the shared
// evaluator's record. The fields are the same; only the package names differ.
// The conformance test states the same conversion, so one meaning is handed to
// both evaluators.
func sharedRecord(record DecisionRecord) decisiontable.DecisionRecord {
	out := make(decisiontable.DecisionRecord, len(record))
	for name, value := range record {
		out[name] = decisiontable.DecisionInputValue{
			State:  decisiontable.DecisionInputValueState(value.State),
			Number: value.Number,
			Text:   value.Text,
			Truth:  value.Truth,
		}
	}
	return out
}

// sharedRecords converts records of this package's types.
func sharedRecords(records []DecisionRecord) []decisiontable.DecisionRecord {
	out := make([]decisiontable.DecisionRecord, 0, len(records))
	for _, record := range records {
		out = append(out, sharedRecord(record))
	}
	return out
}

// workspaceInference converts a shared inference back into this package's type,
// so the API the CLI already reads keeps its shape.
func workspaceInference(in decisiontable.DecisionInference) DecisionInference {
	out := DecisionInference{
		Outcome: DecisionOutcome(string(in.Outcome)),
		Row:     in.Row,
		Answer:  in.Answer,
		Missing: in.Missing,
		Unread:  in.Unread,
	}
	out.Rows = append(out.Rows, in.Rows...)
	for _, reason := range in.Reasons {
		converted := DecisionRowReason{Row: reason.Row, Applies: reason.Applies}
		for _, condition := range reason.Conditions {
			converted.Conditions = append(converted.Conditions, DecisionConditionReason{
				Input:   condition.Input,
				Stated:  condition.Stated,
				Held:    condition.Held,
				Matched: condition.Matched,
			})
		}
		out.Reasons = append(out.Reasons, converted)
	}
	return out
}

// ApplyOrderedDecision decides a decision with the answers of the decisions it
// is applied after. See decisiontable.ApplyOrderedDecision for the meaning.
func ApplyOrderedDecision(
	loaded Result,
	operator core.CanonicalID,
	record DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedInference, error) {
	ordered, err := decisiontable.ApplyOrderedDecision(orderedTables(loaded), operator, sharedRecord(record), bindings)
	if err != nil {
		return DecisionOrderedInference{}, err
	}
	return workspaceOrdered(ordered), nil
}

// workspaceOrdered converts a shared ordered inference into this package's
// type. The Predecessors and the Inference travel field by field.
func workspaceOrdered(in decisiontable.DecisionOrderedInference) DecisionOrderedInference {
	out := DecisionOrderedInference{Operator: in.Operator}
	out.Predecessors = workspacePredecessors(in.Predecessors)
	out.Inference = workspaceInference(in.Inference)
	return out
}

func workspacePredecessors(in []decisiontable.DecisionPredecessorAnswer) []DecisionPredecessorAnswer {
	var out []DecisionPredecessorAnswer
	for _, predecessor := range in {
		out = append(out, DecisionPredecessorAnswer{
			Operator:     predecessor.Operator,
			Input:        predecessor.Input,
			Offered:      predecessor.Offered,
			Inference:    workspaceInference(predecessor.Inference),
			Predecessors: workspacePredecessors(predecessor.Predecessors),
			CycleCut:     predecessor.CycleCut,
		})
	}
	return out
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
	batch, err := decisiontable.ApplyOrderedDecisionToRecords(orderedTables(loaded), operator, sharedRecords(records), bindings)
	if err != nil {
		return DecisionOrderedBatch{}, err
	}
	out := DecisionOrderedBatch{Decision: batch.Decision, Records: make([]DecisionOrderedBatchRecord, 0, len(batch.Records))}
	for _, record := range batch.Records {
		out.Records = append(out.Records, DecisionOrderedBatchRecord{Index: record.Index, Ordered: workspaceOrdered(record.Ordered)})
	}
	return out, nil
}

// DecisionScopedRecord carries a row's independent operator-local inputs.
type DecisionScopedRecord map[core.CanonicalID]DecisionRecord

// ApplyOrderedDecisionToScopedRecords adapts a scoped caller to the existing
// shared evaluator without flattening the input names.
func ApplyOrderedDecisionToScopedRecords(
	loaded Result,
	operator core.CanonicalID,
	records []DecisionScopedRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedBatch, error) {
	shared := make([]decisiontable.DecisionScopedRecord, 0, len(records))
	for _, record := range records {
		scoped := decisiontable.DecisionScopedRecord{}
		for id, local := range record {
			scoped[id] = sharedRecord(local)
		}
		shared = append(shared, scoped)
	}
	batch, err := decisiontable.ApplyOrderedDecisionToScopedRecords(orderedTables(loaded), operator, shared, bindings)
	if err != nil {
		return DecisionOrderedBatch{}, err
	}
	out := DecisionOrderedBatch{Decision: batch.Decision, Records: make([]DecisionOrderedBatchRecord, 0, len(batch.Records))}
	for _, record := range batch.Records {
		out.Records = append(out.Records, DecisionOrderedBatchRecord{Index: record.Index, Ordered: workspaceOrdered(record.Ordered)})
	}
	return out, nil
}

// Counts counts the outcomes of the later decision, one per record.
func (b DecisionOrderedBatch) Counts() DecisionBatchCounts {
	var counts DecisionBatchCounts
	for _, record := range b.Records {
		switch record.Ordered.Inference.Outcome {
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
