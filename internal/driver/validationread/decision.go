package validationread

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// A decision table answers one question about one record. This file makes the
// rows a Detail already holds into the records a decision reads, so a decision
// is applied to rows that came from the database rather than to values typed on
// a command line.
//
// What the caller gets is one inference per row, in the order of the rows, plus
// the coverage the read stated. A value the read did not fetch and a value that
// is SQL NULL stay apart: the first leaves the question open because reading
// more could settle it, the second because the record holds no value there.
//
// What this does not claim: the coverage is what the caller stated about the
// read, not proof that the rows are every row of the relation. A decision
// answered over a partial read answers about those rows only, and nothing here
// turns "no row of that read matched" into "no record of the business matches".

// DecisionRowInference is the inference for one row of a Detail.
type DecisionRowInference struct {
	// Row is the zero-based index of the row in the Detail, in the order the
	// read returned them. It is not a business key and not a row number of the
	// decision table.
	Row int
	// Inference is what the decision made of this row.
	Inference decisiontable.DecisionInference
}

// DecisionRead is what applying one decision to the rows of a Detail established.
type DecisionRead struct {
	// Decision is the operator the table is of.
	Decision core.CanonicalID
	// Coverage is the statement the read made about its own rows.
	Coverage validationeval.Coverage
	// Rows holds one inference per row, in the order of the rows.
	Rows []DecisionRowInference
}

// ApplyDecision applies a decision table to every row of the Detail.
//
// The decision names its inputs by the names its operator declares. The caller
// states which item of the rows each input reads, because the Detail holds
// identities and not the symbols an author writes: itemOf maps an input name to
// the attribute the rows carry. An input with no item, and an item the rows do
// not hold, are refused before any row is read. A decision over values the rows
// do not carry would answer from nothing.
//
// derived holds the inputs that are not items of the rows but were derived from
// them: one value per row, in the order of the rows. An input has one source, so
// it is named in itemOf or in derived, never in both.
func (d *Detail) ApplyDecision(table decisiontable.DecisionTable, itemOf map[string]core.CanonicalID, derived map[string][]decisiontable.DecisionInputValue) (DecisionRead, error) {
	if table.HitPolicy == "" {
		return DecisionRead{}, fmt.Errorf("decision %s states no hit policy", table.Operator)
	}
	if err := d.checkDecisionInputs(table, itemOf, derived); err != nil {
		return DecisionRead{}, err
	}
	out := DecisionRead{Decision: table.Operator, Coverage: d.coverage}
	for index := range d.rows {
		record := decisiontable.DecisionRecord{}
		for _, input := range table.Inputs {
			value, err := d.decisionInputValue(index, input, itemOf, derived)
			if err != nil {
				return DecisionRead{}, fmt.Errorf("row %d: %w", index, err)
			}
			record[input.Name] = value
		}
		inference, err := decisiontable.ApplyDecisionTable(table, record)
		if err != nil {
			return DecisionRead{}, fmt.Errorf("row %d: %w", index, err)
		}
		out.Rows = append(out.Rows, DecisionRowInference{Row: index, Inference: inference})
	}
	return out, nil
}

// checkDecisionInputs refuses a table whose inputs do not each have exactly one
// source, before any row is read.
func (d *Detail) checkDecisionInputs(table decisiontable.DecisionTable, itemOf map[string]core.CanonicalID, derived map[string][]decisiontable.DecisionInputValue) error {
	if len(itemOf)+len(derived) != len(table.Inputs) {
		return fmt.Errorf("decision %s reads %d inputs, but %d items were named and %d inputs were derived", table.Operator, len(table.Inputs), len(itemOf), len(derived))
	}
	for _, input := range table.Inputs {
		if values, isDerived := derived[input.Name]; isDerived {
			if len(values) != len(d.rows) {
				return fmt.Errorf("decision %s, input %s: %d values were derived for %d rows", table.Operator, input.Name, len(values), len(d.rows))
			}
			continue
		}
		attribute, named := itemOf[input.Name]
		if !named {
			return fmt.Errorf("decision %s reads input %s, but no item was named for it", table.Operator, input.Name)
		}
		if _, err := d.kindOf(attribute); err != nil {
			return fmt.Errorf("decision %s, input %s: %w", table.Operator, input.Name, err)
		}
	}
	return nil
}

// decisionInputValue takes one input of one row from its one source.
func (d *Detail) decisionInputValue(index int, input decisiontable.DecisionInput, itemOf map[string]core.CanonicalID, derived map[string][]decisiontable.DecisionInputValue) (decisiontable.DecisionInputValue, error) {
	if values, isDerived := derived[input.Name]; isDerived {
		return values[index], nil
	}
	return d.decisionValue(index, input, itemOf[input.Name])
}

// decisionValue reads one input of one row as the value the decision wants.
func (d *Detail) decisionValue(index int, input decisiontable.DecisionInput, attribute core.CanonicalID) (decisiontable.DecisionInputValue, error) {
	value, held := d.rows[index].Attributes[attribute]
	if !held {
		return decisiontable.DecisionInputValue{State: decisiontable.DecisionValueNotFetched}, nil
	}
	if value == nil {
		return decisiontable.DecisionInputValue{State: decisiontable.DecisionValueNull}, nil
	}
	switch input.Input.Type {
	case semantic.OperatorInputNumber:
		number, err := number(value)
		if err != nil {
			return decisiontable.DecisionInputValue{}, fmt.Errorf("input %s: %w", input.Name, err)
		}
		return decisiontable.DecisionInputValue{State: decisiontable.DecisionValuePresent, Number: number}, nil
	case semantic.OperatorInputText:
		text, err := text(value)
		if err != nil {
			return decisiontable.DecisionInputValue{}, fmt.Errorf("input %s: %w", input.Name, err)
		}
		return decisiontable.DecisionInputValue{State: decisiontable.DecisionValuePresent, Text: text}, nil
	case semantic.OperatorInputTruth:
		truth, err := truth(value)
		if err != nil {
			return decisiontable.DecisionInputValue{}, fmt.Errorf("input %s: %w", input.Name, err)
		}
		return decisiontable.DecisionInputValue{State: decisiontable.DecisionValuePresent, Truth: truth}, nil
	}
	return decisiontable.DecisionInputValue{}, fmt.Errorf("input %s reads a %s, which a decision over the rows does not decide", input.Name, input.Input.Type)
}

// HoldsItem reports whether the rows this Detail holds carry an item. It is the
// question a caller asks before applying a decision: a decision over an item
// these rows do not have is a decision about another Data, so the caller skips
// it rather than failing the whole read.
func (d *Detail) HoldsItem(attribute core.CanonicalID) bool {
	_, known := d.kinds[attribute]
	return known
}

// FetchedItem reports whether the read returned an item for every row. An item
// the Data declares but the Query did not return is held and not fetched.
func (d *Detail) FetchedItem(attribute core.CanonicalID) bool {
	for _, row := range d.rows {
		if _, held := row.Attributes[attribute]; !held {
			return false
		}
	}
	return true
}

// OrderedDecisionRead is what applying one decision after its stated
// predecessors to the rows of a Detail established.
type OrderedDecisionRead struct {
	// Decision is the operator the table is of.
	Decision core.CanonicalID
	// Coverage is the statement the read made about its own rows.
	Coverage validationeval.Coverage
	// Rows holds one ordered inference per row, in the order of the rows.
	Rows []OrderedDecisionRowInference
}

// OrderedDecisionRowInference is the ordered inference for one row of a Detail.
type OrderedDecisionRowInference struct {
	// Row is the zero-based index of the row in the Detail, in the order the
	// read returned them.
	Row int
	// Ordered is what the later decision, and the predecessors it read, made of
	// this row.
	Ordered decisiontable.DecisionOrderedInference
}

// ApplyOrderedDecision applies a decision after its stated predecessors to
// every row of the Detail.
//
// The tables carry the order (`after`) and the feeds the marks state
// (`takes`). The predecessors are decided first, each over the same row, and a
// predecessor that answers offers its answer to the input its feed names. A
// predecessor that does not answer leaves the bound input not fetched, and the
// inference says undecided rather than inventing a value.
//
// The bindings a caller states name feeds the table does not. A table that
// states the feed itself (候補B) needs no caller statement, and a caller
// statement that competes with one is refused by the evaluator, not here.
//
// predecessorItems states which item of the rows each predecessor reads, by
// the predecessor's own input name. The predecessors decide over the same rows,
// and their inputs are names their operators declare, which are not the later
// decision's: the correspondence is the caller's statement, as itemOf is for
// the table itself. A predecessor input with no item reads as not fetched,
// which is what the inference already means for a value nobody read.
func (d *Detail) ApplyOrderedDecision(
	table decisiontable.DecisionTable,
	predecessors decisiontable.DecisionTables,
	itemOf map[string]core.CanonicalID,
	derived map[string][]decisiontable.DecisionInputValue,
	predecessorItems map[string]map[string]core.CanonicalID,
	bindings []decisiontable.DecisionAnswerBinding,
) (OrderedDecisionRead, error) {
	if table.HitPolicy == "" {
		return OrderedDecisionRead{}, fmt.Errorf("decision %s states no hit policy", table.Operator)
	}
	if err := d.checkDecisionInputs(table, itemOf, derived); err != nil {
		return OrderedDecisionRead{}, err
	}
	// The evaluator resolves the predecessors by operator among the tables it is
	// given, so the table itself leads the set and the predecessors follow.
	tables := append(decisiontable.DecisionTables{table}, predecessors...)
	out := OrderedDecisionRead{Decision: table.Operator, Coverage: d.coverage}
	for index := range d.rows {
		record := decisiontable.DecisionRecord{}
		for _, input := range table.Inputs {
			value, err := d.decisionInputValue(index, input, itemOf, derived)
			if err != nil {
				return OrderedDecisionRead{}, fmt.Errorf("row %d: %w", index, err)
			}
			record[input.Name] = value
		}
		// The predecessors read the same row. A predecessor whose input the
		// caller did not name reads it as not fetched: the evaluator offers no
		// answer from it, and the later decision says undecided rather than
		// being answered from nothing.
		for _, predecessor := range predecessors {
			items := predecessorItems[string(predecessor.Operator)]
			for _, input := range predecessor.Inputs {
				if _, stated := record[input.Name]; stated {
					continue
				}
				attribute, named := items[input.Name]
				if !named {
					record[input.Name] = decisiontable.DecisionInputValue{State: decisiontable.DecisionValueNotFetched}
					continue
				}
				value, err := d.decisionValue(index, input, attribute)
				if err != nil {
					return OrderedDecisionRead{}, fmt.Errorf("row %d, predecessor %s, input %s: %w", index, predecessor.Operator, input.Name, err)
				}
				record[input.Name] = value
			}
		}
		ordered, err := decisiontable.ApplyOrderedDecision(tables, table.Operator, record, bindings)
		if err != nil {
			return OrderedDecisionRead{}, fmt.Errorf("row %d: %w", index, err)
		}
		out.Rows = append(out.Rows, OrderedDecisionRowInference{Row: index, Ordered: ordered})
	}
	return out, nil
}

// TargetData returns the Data the rows are records of.
func (d *Detail) TargetData() core.CanonicalID {
	return d.relation.Target
}
