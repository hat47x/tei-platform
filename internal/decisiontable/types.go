package decisiontable

// The decision-table types and their evaluation live here rather than in
// internal/workspace.
//
// internal/workspace is the Workspace loader: it reads Source files and holds
// the loaded World. A decision table is evaluated from a loaded table and a
// record, and nothing in evaluation reads a Workspace. Keeping the evaluator in
// the loader made every package that evaluates a decision import the loader too.
//
// Measured at befd5b209f: the fixed-World API build
// (`go list -deps -tags=tei_order_only,tei_api_only,tei_frozen_world
// ./tools/reference-first-web-target`) must not link internal/workspace or
// internal/syntax, and it did, through one edge:
//
//	tei/internal/driver/validationread -> tei/internal/workspace
//	tei/internal/workspace -> tei/internal/{syntax,sourceindex,settingsop}
//
// validationread only wanted the decision-table types and ApplyDecisionTable, so
// the evaluator moved here and the loader keeps type aliases for the names its
// own API already published.

import (
	"math/big"

	"tei/internal/core"
	"tei/internal/semantic"
)

// DecisionTable is one business decision written as a table and resolved
// against a loaded World: an operator's hit policy, its input columns and its
// rows.
type DecisionTable struct {
	Operator  core.CanonicalID
	HitPolicy DecisionHitPolicy
	// Inputs are the condition columns, in table order, each resolved to the
	// input of the operator it names.
	Inputs []DecisionInput
	// Rows are the body rows, in table order. The order is the table's own and
	// is not a priority: under unique, a second matching row is a finding
	// whatever the order.
	Rows []DecisionTableRow
	// AnswerKind is the kind every answer cell is written as. It is empty when
	// the mark states none, and the cells are then kept as written.
	AnswerKind DecisionAnswerKind
	// After names the decisions this one is applied after. The mark writes the
	// order; a feed written beside it (§67.2 候補B) names the input the earlier
	// answer reaches. The order alone makes the earlier decision answer first;
	// only a feed gives its answer to an input.
	After []DecisionFeed
}

// DecisionFeed is one decision this decision is applied after, with the input
// its answer reaches when the mark states one.
type DecisionFeed struct {
	// Operator is the decision that must be decided first.
	Operator core.CanonicalID
	// Takes is the input of this decision the earlier answer feeds. It is
	// empty when the mark states the order alone.
	Takes string
}

// DecisionInput is one condition column resolved to a declared operator input.
type DecisionInput struct {
	// Name is the input name the header states.
	Name string
	// Input is the declaration it resolved to: its type, whether it reads every
	// row, and how an absent value is read.
	Input semantic.OperatorInputDeclaration
}

// DecisionTableRow is one row: the condition of every input and the answer.
type DecisionTableRow struct {
	Conditions []DecisionCellValue
	// Answer is the cell as written.
	Answer string
}

// DecisionCellValue is one condition cell resolved against the input it
// constrains. The written value is kept beside the reading, so a finding can
// quote the cell and a view can show the statement without rewriting it.
type DecisionCellValue struct {
	// Written is the cell as the author wrote it.
	Written string
	// Kind is what the cell states.
	Kind DecisionCellKind
	// RangeValue is the range of numbers the cell states, for a number input.
	RangeValue DecisionRange
	// ExactValue is the value of a text or truth input, without the quotes of
	// a text.
	ExactValue string
}

// renderDecisionRange writes a range the way a business reader reads it.
func renderDecisionRange(r DecisionRange) string {
	if r.Lower != nil && r.Upper != nil && r.Lower.Cmp(r.Upper) == 0 && r.LowerClosed && r.UpperClosed {
		return r.Lower.RatString()
	}
	left, right := "(", ")"
	lower, upper := "-inf", "+inf"
	if r.Lower != nil {
		lower = r.Lower.RatString()
		if r.LowerClosed {
			left = "["
		}
	}
	if r.Upper != nil {
		upper = r.Upper.RatString()
		if r.UpperClosed {
			right = "]"
		}
	}
	return left + lower + ", " + upper + right
}

// renderDecisionExact writes one exact value the way the input reads it.
func renderDecisionExact(input DecisionInput, value string) string {
	if input.Input.Type == semantic.OperatorInputText {
		return `"` + value + `"`
	}
	return value
}

// renderDecisionRat writes one number.
func renderDecisionRat(value *big.Rat) string {
	if value == nil {
		return ""
	}
	return value.RatString()
}

// The decision-table vocabularies are defined here rather than in
// internal/syntax, because the fixed-World API build must not link the syntax
// package (its own build script checks `go list -deps` for exactly
// tei/internal/{workspace,syntax}). They are plain string/structure values with
// no parsing behaviour: internal/syntax keeps aliases to these, so the authoring
// code that reads a mark and the runtime that evaluates it share one definition.

// DecisionHitPolicy states how many rows may apply to one record.
type DecisionHitPolicy string

const (
	// DecisionHitPolicyUnique states that exactly one row applies to one
	// record. No row and more than one row are findings, never an implicit
	// answer.
	DecisionHitPolicyUnique DecisionHitPolicy = "unique"
	// DecisionHitPolicyFirst states that the first row in table order that
	// applies is the answer. More than one row may apply; the earlier one wins,
	// so the table's order is a priority rather than a way of writing rows.
	//
	// It is not a licence to overlap by accident: the analysis still reports
	// an overlap as a finding, because two rows that both apply mean the
	// answer depends on the order, and a reader who cannot see the order
	// cannot verify the answer. `first` makes the order meaningful; it does not
	// make an accidental overlap correct.
	DecisionHitPolicyFirst DecisionHitPolicy = "first"
)

// DecisionCellKind is what one condition cell states.
type DecisionCellKind string

const (
	// DecisionCellNumberRange is a range of one number, closed or open at
	// each end.
	DecisionCellNumberRange DecisionCellKind = "number-range"
	// DecisionCellExactValue is one value a text or truth input equals.
	DecisionCellExactValue DecisionCellKind = "exact-value"
)

// DecisionRange is a range of numbers as one condition cell writes it. Lower
// and Upper are exact decimals; a nil bound is open on that side. LowerClosed
// and UpperClosed say whether the written bound belongs to the range.
type DecisionRange struct {
	Lower       *big.Rat
	LowerClosed bool
	Upper       *big.Rat
	UpperClosed bool
}

// DecisionAnswerKind is the kind a decision's answer is written as.
type DecisionAnswerKind string

const (
	// DecisionAnswerNumber is a decimal answer, such as a rate or an amount.
	DecisionAnswerNumber DecisionAnswerKind = "number"
	// DecisionAnswerText is a text answer.
	DecisionAnswerText DecisionAnswerKind = "text"
	// DecisionAnswerTruth is a truth answer.
	DecisionAnswerTruth DecisionAnswerKind = "truth"
)
