package workspace

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// A decision may state that it is applied after another (§61). This file makes
// that order visible to the inference: the earlier decision is decided first,
// and its answer is offered to the later decision as the value of one of its
// inputs.
//
// The order is a statement about deciding, not a promise that an answer exists.
// A chain that comes back to its start supplies no answer (§61.3), so the
// decision inside it reads the input as not fetched and the inference says
// undecided. That is the same meaning the inference already gives an input
// nobody read: the order does not invent a value.
//
// What a caller must state is the binding: which answer of which decision feeds
// which input. The mark writes only the order (§61.1), so the binding is the
// caller's statement, not the table's. A binding the table cannot honour -- an
// input the later decision does not read, or a decision the chain never states
// -- is refused rather than ignored, because a silently ignored binding would
// answer a different question than the caller asked.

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
}

// DecisionAnswerBinding states that a decision's answer feeds one input of the
// decision that is applied after it.
//
// From is the predecessor's operator, and To is the input name the later
// decision reads. The pair is the caller's statement: the mark writes the order
// alone.
type DecisionAnswerBinding struct {
	From core.CanonicalID
	To   string
}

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
	loaded Result,
	operator core.CanonicalID,
	record DecisionRecord,
	bindings []DecisionAnswerBinding,
) (DecisionOrderedInference, error) {
	table, err := findDecision(loaded, operator)
	if err != nil {
		return DecisionOrderedInference{}, err
	}
	return applyOrderedDecision(loaded, table, record, bindings, map[core.CanonicalID]bool{})
}

// findDecision returns the one table of an operator.
func findDecision(loaded Result, operator core.CanonicalID) (DecisionTable, error) {
	var found []DecisionTable
	for _, table := range loaded.DecisionTables {
		if table.Operator == operator {
			found = append(found, table)
		}
	}
	switch len(found) {
	case 0:
		return DecisionTable{}, fmt.Errorf("the Workspace states no decision of %s", operator)
	case 1:
		return found[0], nil
	default:
		return DecisionTable{}, fmt.Errorf("the Workspace states %d decisions of %s; one operator has one decision", len(found), operator)
	}
}

// applyOrderedDecision is the recursion. OnCycle holds the decisions already
// being decided, so a chain that returns to one of them offers no answer instead
// of recursing forever.
func applyOrderedDecision(
	loaded Result,
	table DecisionTable,
	record DecisionRecord,
	bindings []DecisionAnswerBinding,
	onCycle map[core.CanonicalID]bool,
) (DecisionOrderedInference, error) {
	// The bindings are checked against this decision first, so a caller statement
	// the table cannot honour is refused before any predecessor is decided.
	boundTo := map[string]core.CanonicalID{}
	stated := map[core.CanonicalID]bool{}
	for _, after := range table.After {
		stated[after.Operator] = true
	}
	for _, binding := range bindings {
		if !stated[binding.From] {
			return DecisionOrderedInference{}, fmt.Errorf(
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
			return DecisionOrderedInference{}, fmt.Errorf(
				"decision %s reads no input named %s, so the answer of %s cannot feed it",
				table.Operator, binding.To, binding.From,
			)
		}
		if _, duplicate := boundTo[binding.To]; duplicate {
			return DecisionOrderedInference{}, fmt.Errorf(
				"decision %s reads input %s from more than one predecessor",
				table.Operator, binding.To,
			)
		}
		boundTo[binding.To] = binding.From
	}

	// This decision is being decided. A predecessor that names it, directly or
	// through a chain, is in a cycle and supplies no answer.
	onCycle[table.Operator] = true
	defer delete(onCycle, table.Operator)

	out := DecisionOrderedInference{Operator: table.Operator}
	// The record the decision reads is the caller's record with the answers the
	// predecessors offered. Nothing else is added: an input a predecessor could
	// not answer stays as the caller left it.
	for _, after := range table.After {
		predecessor, err := findDecision(loaded, after.Operator)
		if err != nil {
			return DecisionOrderedInference{}, err
		}
		entry := DecisionPredecessorAnswer{Operator: after.Operator}
		if onCycle[after.Operator] {
			// The chain returns to a decision being decided. It supplies no
			// answer, so any input bound to it reads as not fetched.
			entry.Inference = DecisionInference{Outcome: DecisionUndecided}
		} else {
			// The bindings the caller stated name this decision's inputs. A
			// predecessor is decided with its own order, so it receives no feed
			// from those bindings: it reads the record as the caller wrote it.
			nested, err := applyOrderedDecision(loaded, predecessor, record, nil, onCycle)
			if err != nil {
				return DecisionOrderedInference{}, err
			}
			entry.Inference = nested.Inference
		}
		if input, bound := boundToInput(boundTo, after.Operator); bound {
			entry.Input = input
			if entry.Inference.Outcome == DecisionMatched {
				entry.Offered = true
				record = withBoundInput(record, table, input, entry.Inference.Answer)
			}
		}
		out.Predecessors = append(out.Predecessors, entry)
	}

	inference, err := ApplyDecisionTable(table, record)
	if err != nil {
		return DecisionOrderedInference{}, err
	}
	// The undecided reason is the table's own: an input bound to a predecessor
	// that did not answer is unread, so the reason names it as not fetched
	// rather than as missing, which is what the inference already means.
	out.Inference = inference
	return out, nil
}

// boundToInput returns the input a predecessor's answer feeds, if any.
func boundToInput(boundTo map[string]core.CanonicalID, predecessor core.CanonicalID) (string, bool) {
	for input, from := range boundTo {
		if from == predecessor {
			return input, true
		}
	}
	return "", false
}

// withBoundInput returns the record with the answer written into the input.
//
// The answer is offered as the cell the predecessor wrote: a number is read as
// a number and a text as the text without its quotes (§57). The input's declared
// type decides the reading, so a predecessor that answers a text for a number
// input leaves the value unreadable rather than converted: the record then holds
// nothing for that input, which is a fact about the answer and not a guess.
func withBoundInput(record DecisionRecord, table DecisionTable, input string, answer string) DecisionRecord {
	bound := make(DecisionRecord, len(record)+1)
	for name, value := range record {
		bound[name] = value
	}
	declared, found := inputDeclaration(table, input)
	if !found {
		return bound
	}
	value, ok := readAnswerAsInput(declared, answer)
	if !ok {
		// The answer did not read as the input's type. The caller's record left
		// the input as it was, so the inference states what it can: the input is
		// still not a value this decision can use.
		bound[input] = DecisionInputValue{State: DecisionValueNotFetched}
		return bound
	}
	bound[input] = value
	return bound
}

// inputDeclaration returns the declared input of the table by name.
func inputDeclaration(table DecisionTable, name string) (semantic.OperatorInputDeclaration, bool) {
	for _, input := range table.Inputs {
		if input.Name == name {
			return input.Input, true
		}
	}
	return semantic.OperatorInputDeclaration{}, false
}

// readAnswerAsInput reads an answer cell as the value of an input.
//
// A number input reads the cell as a number, and a text input reads it as the
// text without the quotes the table wrote it in. A truth reads true or false.
// A cell that does not read as its input's type is not converted: the second
// return is false.
func readAnswerAsInput(declared semantic.OperatorInputDeclaration, answer string) (DecisionInputValue, bool) {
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
		// A text is written in the table inside double quotes (§57). The quotes
		// are the table's spelling, not part of the value.
		if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
			text = text[1 : len(text)-1]
		}
		return DecisionInputValue{State: DecisionValuePresent, Text: text}, true
	}
}
