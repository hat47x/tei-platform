package decisiontable

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// A decision may state that it is applied after another, and, beside the order,
// which input the earlier answer reaches. This file makes that order visible to
// the inference: the earlier decision is decided first, and its answer is
// offered to the later decision as the value of one of its inputs.
//
// The order is a statement about deciding, not a promise that an answer exists.
// A chain that comes back to its start supplies no answer, so the decision
// inside it reads the input as not fetched and the inference says undecided.
// That is the same meaning the inference already gives an input nobody read: the
// order does not invent a value.
//
// The evaluator lives here rather than in internal/workspace for the same
// reason ApplyDecisionTable does: evaluation reads a set of tables and a
// record, and nothing in it reads a Workspace. A reader that applies a decision
// to rows that came from a database holds the tables and the records, not a
// loaded Workspace, and would otherwise have to import the loader to follow the
// order the tables state.
//
// What a caller must state is the binding: which answer of which decision feeds
// which input. The mark writes the order and may write the feed (候補B); a
// caller may state a feed the table does not (候補A). A binding the table
// cannot honour -- an input the later decision does not read, or a decision the
// chain never states -- is refused rather than ignored, because a silently
// ignored binding would answer a different question than the caller asked.

// DecisionOrderedInference is what applying a decision after its stated
// predecessors established for one record.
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
//
// From is the predecessor's operator, and To is the input name the later
// decision reads. The pair is the caller's statement when the mark writes the
// order alone.
type DecisionAnswerBinding struct {
	From core.CanonicalID
	To   string
}

// DecisionTables is the decisions of one Workspace, as evaluation reads them.
type DecisionTables []DecisionTable

// ApplyOrderedDecision decides a decision with the answers of the decisions it
// is applied after.
//
// The predecessors are decided first, each over the same record. A predecessor
// that does not answer offers nothing, so the later decision reads the bound
// input as not fetched; that is the case a chain returning to its start reaches,
// because a cycle supplies no answer.
//
// A binding that names an input the decision does not read, or a predecessor the
// decision does not state it is after, is refused. A predecessor that is stated
// but has no binding is still decided, and its answer is reported: it was
// decided first, and the reader is told what it answered even though no input
// consumed it.
func ApplyOrderedDecision(
	tables DecisionTables,
	operator core.CanonicalID,
	record DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedInference, error) {
	table, merged, err := prepareOrderedDecision(tables, operator, bindings)
	if err != nil {
		return DecisionOrderedInference{}, err
	}
	return applyOrderedDecision(tables, table, func(core.CanonicalID) DecisionRecord { return record }, merged, map[core.CanonicalID]bool{})
}

// prepareOrderedDecision validates the reachable declaration graph independently
// of the records. A valid empty batch is still a valid question; an invalid
// question must not become valid just because there are no records.
// Revisiting a decision stops the structural walk, not the existing cycle
// semantics of evaluation. Caller bindings belong only to the root.
func prepareOrderedDecision(
	tables DecisionTables,
	operator core.CanonicalID,
	bindings []DecisionAnswerBinding,
) (DecisionTable, []DecisionAnswerBinding, error) {
	root, err := findOrderedDecision(tables, operator)
	if err != nil {
		return DecisionTable{}, nil, err
	}
	merged, err := mergeOrderedBindings(root, bindings)
	if err != nil {
		return DecisionTable{}, nil, err
	}
	seen := map[core.CanonicalID]bool{}
	var visit func(DecisionTable, []DecisionAnswerBinding) error
	visit = func(table DecisionTable, feeds []DecisionAnswerBinding) error {
		if seen[table.Operator] {
			return nil
		}
		seen[table.Operator] = true
		if _, err := validateOrderedBindings(table, feeds); err != nil {
			return err
		}
		for _, after := range table.After {
			predecessor, err := findOrderedDecision(tables, after.Operator)
			if err != nil {
				return err
			}
			if seen[predecessor.Operator] {
				continue
			}
			nested, err := mergeOrderedBindings(predecessor, nil)
			if err != nil {
				return err
			}
			if err := visit(predecessor, nested); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root, merged); err != nil {
		return DecisionTable{}, nil, err
	}
	return root, merged, nil
}

// mergeOrderedBindings joins the feeds the table states with the ones the
// caller states.
//
// A mark may write `after sales.rate takes band`, and a caller may state the
// same pair another way. When they name the same pair, the table's statement is
// the one that counts and the caller's duplicate is dropped: the table is the
// source the business reads, and a caller repeating it is agreeing, not changing
// it. When they disagree -- the caller feeds an input the table feeds from
// another decision, or the table feeds an input the caller feeds from another
// decision -- the two statements cannot both hold, and the pair is refused
// rather than resolved by precedence. Choosing one would silently ignore what a
// reader wrote somewhere.
func mergeOrderedBindings(table DecisionTable, caller []DecisionAnswerBinding) ([]DecisionAnswerBinding, error) {
	// The table's feeds first, so a caller's identical feed is recognised as a
	// repeat and a caller's competing feed is caught as a conflict.
	merged := make([]DecisionAnswerBinding, 0, len(table.After)+len(caller))
	byInput := map[string]core.CanonicalID{}
	for _, after := range table.After {
		if after.Takes == "" {
			continue
		}
		if previous, taken := byInput[after.Takes]; taken && previous != after.Operator {
			return nil, fmt.Errorf(
				"decision %s reads input %s from both %s and %s; one input has one predecessor",
				table.Operator, after.Takes, previous, after.Operator,
			)
		}
		byInput[after.Takes] = after.Operator
		merged = append(merged, DecisionAnswerBinding{From: after.Operator, To: after.Takes})
	}
	for _, binding := range caller {
		if previous, taken := byInput[binding.To]; taken {
			if previous == binding.From {
				// The caller states what the table already states.
				continue
			}
			return nil, fmt.Errorf(
				"decision %s reads input %s from %s as the mark states, but the caller feeds it from %s",
				table.Operator, binding.To, previous, binding.From,
			)
		}
		byInput[binding.To] = binding.From
		merged = append(merged, binding)
	}
	return merged, nil
}

// findOrderedDecision returns the one table of an operator.
func findOrderedDecision(tables DecisionTables, operator core.CanonicalID) (DecisionTable, error) {
	var found []DecisionTable
	for _, table := range tables {
		if table.Operator == operator {
			found = append(found, table)
		}
	}
	switch len(found) {
	case 0:
		return DecisionTable{}, fmt.Errorf("the decisions state no table of %s", operator)
	case 1:
		return found[0], nil
	default:
		return DecisionTable{}, fmt.Errorf("the decisions state %d tables of %s; one operator has one decision", len(found), operator)
	}
}

// validateOrderedBindings checks the structure without evaluating any record.
// It returns the input name fed by each predecessor.
func validateOrderedBindings(table DecisionTable, bindings []DecisionAnswerBinding) (map[core.CanonicalID]string, error) {
	// The bindings are checked against this decision first, so a caller statement
	// the table cannot honour is refused before any predecessor is decided.
	boundTo := map[string]core.CanonicalID{}
	boundFrom := map[core.CanonicalID]string{}
	stated := map[core.CanonicalID]bool{}
	for _, after := range table.After {
		stated[after.Operator] = true
	}
	for _, binding := range bindings {
		if !stated[binding.From] {
			return nil, fmt.Errorf(
				"decision %s is not applied after %s, so its answer cannot feed %s",
				table.Operator, binding.From, binding.To,
			)
		}
		reads := false
		for _, input := range table.Inputs {
			if input.Name == binding.To {
				reads = true
				break
			}
		}
		if !reads {
			return nil, fmt.Errorf(
				"decision %s reads no input named %s, so the answer of %s cannot feed it",
				table.Operator, binding.To, binding.From,
			)
		}
		if _, duplicate := boundTo[binding.To]; duplicate {
			return nil, fmt.Errorf(
				"decision %s reads input %s from more than one predecessor",
				table.Operator, binding.To,
			)
		}
		if _, duplicate := boundFrom[binding.From]; duplicate {
			return nil, fmt.Errorf("decision %s feeds more than one input from %s", table.Operator, binding.From)
		}
		boundTo[binding.To] = binding.From
		boundFrom[binding.From] = binding.To
	}

	return boundFrom, nil
}

// applyOrderedDecision is the recursion. onCycle holds the decisions already
// being decided, so a chain that returns to one of them offers no answer instead
// of recursing forever.
func applyOrderedDecision(
	tables DecisionTables,
	table DecisionTable,
	recordFor func(core.CanonicalID) DecisionRecord,
	bindings []DecisionAnswerBinding,
	onCycle map[core.CanonicalID]bool,
) (DecisionOrderedInference, error) {
	boundFrom, err := validateOrderedBindings(table, bindings)
	if err != nil {
		return DecisionOrderedInference{}, err
	}

	// This decision is being decided. A predecessor that names it, directly or
	// through a chain, is in a cycle and supplies no answer.
	onCycle[table.Operator] = true
	defer delete(onCycle, table.Operator)

	out := DecisionOrderedInference{Operator: table.Operator}
	// Each decision starts from its own original inputs for this row. Only its
	// local copy is augmented by the feeds that reach this decision.
	record := recordFor(table.Operator)
	targetRecord := make(DecisionRecord, len(record)+len(bindings))
	for name, value := range record {
		targetRecord[name] = value
	}
	for _, after := range table.After {
		predecessor, err := findOrderedDecision(tables, after.Operator)
		if err != nil {
			return DecisionOrderedInference{}, err
		}
		entry := DecisionPredecessorAnswer{Operator: after.Operator}
		if onCycle[after.Operator] {
			// The chain returns to a decision being decided. It supplies no
			// answer, so any input bound to it reads as not fetched.
			entry.Inference = DecisionInference{Outcome: DecisionUndecided}
			entry.CycleCut = true
		} else {
			// Caller bindings name this decision's inputs. The predecessor
			// instead reads its own declared feeds, never the root's bindings.
			feeds, err := mergeOrderedBindings(predecessor, nil)
			if err != nil {
				return DecisionOrderedInference{}, err
			}
			nested, err := applyOrderedDecision(tables, predecessor, recordFor, feeds, onCycle)
			if err != nil {
				return DecisionOrderedInference{}, err
			}
			entry.Inference = nested.Inference
			entry.Predecessors = nested.Predecessors
		}
		if input, bound := boundFrom[after.Operator]; bound {
			entry.Input = input
			targetRecord[input] = DecisionInputValue{State: DecisionValueNotFetched}
			if entry.Inference.Outcome == DecisionMatched {
				declared, _ := orderedInputDeclaration(table, input)
				if value, ok := ReadAnswerAsInput(declared, entry.Inference.Answer); ok {
					entry.Offered = true
					targetRecord[input] = value
				}
			}
		}
		out.Predecessors = append(out.Predecessors, entry)
	}

	inference, err := ApplyDecisionTable(table, targetRecord)
	if err != nil {
		return DecisionOrderedInference{}, err
	}
	// The undecided reason is the table's own: an input bound to a predecessor
	// that did not answer is unread, so the reason names it as not fetched
	// rather than as missing, which is what the inference already means.
	out.Inference = inference
	return out, nil
}

// orderedInputDeclaration returns the declared input of the table by name.
func orderedInputDeclaration(table DecisionTable, name string) (semantic.OperatorInputDeclaration, bool) {
	for _, input := range table.Inputs {
		if input.Name == name {
			return input.Input, true
		}
	}
	return semantic.OperatorInputDeclaration{}, false
}

// ReadAnswerAsInput reads an answer cell as the value of an input.
//
// A number input reads the cell as a number, and a text input reads it as the
// text without the quotes the table wrote it in. A truth reads true or false.
// A cell that does not read as its input's type is not converted: the second
// return is false.
func ReadAnswerAsInput(declared semantic.OperatorInputDeclaration, answer string) (DecisionInputValue, bool) {
	text := strings.TrimSpace(answer)
	switch declared.Type {
	case semantic.OperatorInputNumber:
		if text == "" {
			return DecisionInputValue{State: DecisionValueNull}, true
		}
		number, err := semantic.ParseOperatorCaseValue(text)
		if err != nil {
			return DecisionInputValue{}, false
		}
		return DecisionInputValue{State: DecisionValuePresent, Number: number}, true
	case semantic.OperatorInputTruth:
		switch text {
		case "true":
			return DecisionInputValue{State: DecisionValuePresent, Truth: true}, true
		case "false":
			return DecisionInputValue{State: DecisionValuePresent, Truth: false}, true
		}
		return DecisionInputValue{}, false
	default:
		// A text is written in the table inside double quotes. The quotes
		// are the table's spelling, not part of the value.
		if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
			text = text[1 : len(text)-1]
		}
		return DecisionInputValue{State: DecisionValuePresent, Text: text}, true
	}
}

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

// ApplyOrderedDecisionToRecords applies an ordered decision to every record.
//
// Each record is decided independently: a predecessor's answer for one record
// never feeds another. The order is about deciding one record, so a batch of
// records is a batch of the same question asked many times, not a chain across
// them.
//
// OnCycle is reset per record, because a cycle is a property of the decisions
// and is reached the same way for every record. Reusing one map across records
// would let a record's visit hide the next record's cycle.
func ApplyOrderedDecisionToRecords(
	tables DecisionTables,
	operator core.CanonicalID,
	records []DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedBatch, error) {
	return applyOrderedDecisionBatch(tables, operator, len(records), func(index int, _ core.CanonicalID) DecisionRecord {
		return records[index]
	}, bindings)
}

// DecisionScopedRecord is one row's inputs, partitioned by the operator that
// declares them. Different operators may have the same local input name
// without reading the same attribute. An absent scope or input is unread;
// there is no fallback to a different operator's record.
type DecisionScopedRecord map[core.CanonicalID]DecisionRecord

// ApplyOrderedDecisionToScopedRecords uses the same evaluator and graph
// validation as the flat-record entry. A provider resolves attribute identity
// before this boundary; the evaluator consumes only operator-local values.
func ApplyOrderedDecisionToScopedRecords(
	tables DecisionTables,
	operator core.CanonicalID,
	records []DecisionScopedRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedBatch, error) {
	return applyOrderedDecisionBatch(tables, operator, len(records), func(index int, id core.CanonicalID) DecisionRecord {
		return records[index][id]
	}, bindings)
}

func applyOrderedDecisionBatch(
	tables DecisionTables,
	operator core.CanonicalID,
	count int,
	recordFor func(int, core.CanonicalID) DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedBatch, error) {
	table, merged, err := prepareOrderedDecision(tables, operator, bindings)
	if err != nil {
		return DecisionOrderedBatch{}, err
	}
	batch := DecisionOrderedBatch{
		Decision: operator,
		Records:  make([]DecisionOrderedBatchRecord, 0, count),
	}
	for index := 0; index < count; index++ {
		ordered, err := applyOrderedDecision(tables, table, func(id core.CanonicalID) DecisionRecord {
			return recordFor(index, id)
		}, merged, map[core.CanonicalID]bool{})
		if err != nil {
			return DecisionOrderedBatch{}, fmt.Errorf("record %d: %w", index, err)
		}
		batch.Records = append(batch.Records, DecisionOrderedBatchRecord{Index: index, Ordered: ordered})
	}
	return batch, nil
}
