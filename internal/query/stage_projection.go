package query

import (
	"fmt"
)

// A stage boundary is one place where a multi-stage query's rows change shape: a
// CTE's output, a subquery's output, or the root's result. #2387 QX-02 requires
// each boundary's expected rows and actually-observed rows to be shown in
// separate fields, so a displayed expectation is never read as a measurement.
//
// This file builds that projection. It runs nothing and observes nothing: it
// carries a caller's declaration of what it expects beside a caller's record of
// what a real execution returned, and it refuses to fill one in from the other.

// BoundaryState is what a boundary's comparison supports.
type BoundaryState string

const (
	// BoundaryNotObserved means the boundary has an expectation and no
	// observation. It is the normal state before an execution. It is not a
	// pass and not a failure.
	BoundaryNotObserved BoundaryState = "not-observed"
	// BoundaryMatched means an observation is present and every declared row
	// matched. It is still not "the query is correct": matching rows do not
	// show that the expectation was the right one.
	BoundaryMatched BoundaryState = "matched"
	// BoundaryMismatched means an observation is present and at least one row
	// differs.
	BoundaryMismatched BoundaryState = "mismatched"
	// BoundaryObservationIncomplete means an observation exists but did not
	// reach the end of what it was measuring, so a match cannot be claimed.
	BoundaryObservationIncomplete BoundaryState = "observation-incomplete"
)

// BoundaryCell is one value in a row.
//
// The kinds are separate because #2387 forbids treating NULL as zero. A SUM over
// no rows with COALESCE gives zero; a SUM over no rows without it gives NULL; and
// a column that was never fetched is neither. One float64 with a zero default
// cannot carry that difference, so the type does not allow it.
type BoundaryCell struct {
	// Kind is one of the BoundaryCell* constants.
	Kind string `json:"kind"`
	// Text is the value rendered as a decimal string, when the kind carries a
	// value. Decimal is text so an amount never round-trips through float64.
	Text string `json:"text,omitempty"`
}

// The cell kinds.
const (
	// BoundaryCellNull is a value the source reported as NULL.
	BoundaryCellNull = "null"
	// BoundaryCellZero is the number zero, which is a value.
	BoundaryCellZero = "zero"
	// BoundaryCellDecimal is a non-zero decimal value, in Text.
	BoundaryCellDecimal = "decimal"
	// BoundaryCellText is a non-numeric value, in Text.
	BoundaryCellText = "text"
	// BoundaryCellAbsent is a column the row does not carry at all. It is not
	// NULL: NULL is a value the source produced, absence is one it did not.
	BoundaryCellAbsent = "absent"
)

// NullCell is a NULL value.
func NullCell() BoundaryCell { return BoundaryCell{Kind: BoundaryCellNull} }

// DecimalCell is a decimal value written as text. "0", "0.0" and "-0" are the
// zero kind, so a caller cannot accidentally record zero as a decimal that
// happens to print as zero and then be unable to find it again.
func DecimalCell(text string) BoundaryCell {
	if isZeroDecimal(text) {
		return BoundaryCell{Kind: BoundaryCellZero}
	}
	return BoundaryCell{Kind: BoundaryCellDecimal, Text: text}
}

// TextCell is a non-numeric value.
func TextCell(text string) BoundaryCell { return BoundaryCell{Kind: BoundaryCellText, Text: text} }

// AbsentCell is a cell the row does not carry.
func AbsentCell() BoundaryCell { return BoundaryCell{Kind: BoundaryCellAbsent} }

// isZeroDecimal reports whether a decimal string is zero, in any spelling.
//
// It accepts an optional sign, digits, and an optional fraction, and requires at
// least one digit. A digit other than 0 anywhere makes it non-zero; a sign or a
// decimal point with no digit of its own does not. Exponent notation is not a
// decimal spelling here, so it is not zero.
func isZeroDecimal(text string) bool {
	sawDigit := false
	sawPoint := false
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '-', '+':
			// A sign does not make the number non-zero.
		case '.':
			// A decimal point does not make the number non-zero. More than one
			// is not a decimal spelling, so reject it.
			if sawPoint {
				return false
			}
			sawPoint = true
		case '0':
			sawDigit = true
		default:
			return false
		}
	}
	return sawDigit
}

// BoundaryRow is one row at a boundary, keyed by column name.
type BoundaryRow struct {
	Cells map[string]BoundaryCell `json:"cells"`
}

// Cell returns one cell, or the absent cell when the row does not carry it.
func (r BoundaryRow) Cell(column string) BoundaryCell {
	if cell, ok := r.Cells[column]; ok {
		return cell
	}
	return AbsentCell()
}

// Boundary is one stage of a query with its expectation and its observation kept
// apart.
type Boundary struct {
	// ScopeID is the query scope this boundary belongs to.
	ScopeID string `json:"scopeId"`
	// Name is the CTE name or alias, when the scope has one.
	Name string `json:"name,omitempty"`
	// Columns is the declared column order for display.
	Columns []string `json:"columns"`

	// Expected is what the reviewer declared the boundary should produce. It is
	// hand-written, not generated from an execution.
	Expected []BoundaryRow `json:"expected"`
	// Observed is what a real execution returned, or nil when none was run.
	// nil is not an empty result: an execution that returned no rows is a
	// non-nil empty slice.
	Observed *Observation `json:"observed,omitempty"`

	// State is what the comparison supports.
	State BoundaryState `json:"state"`
	// Differences names each row that differs, so a reader goes to the row
	// instead of diffing the whole set.
	Differences []BoundaryDifference `json:"differences,omitempty"`

	// DisplayOrder is how the rows are ordered for reading. It is not a claim
	// about business order: #2387 requires that a display order not be promoted
	// to a row's business rank, so the field says which order was used and no
	// field claims a business one.
	DisplayOrder string `json:"displayOrder"`
	// Unresolved names what this boundary does not decide.
	Unresolved []string `json:"unresolved,omitempty"`
}

// Observation is what one real execution returned for one boundary.
type Observation struct {
	// Rows is what the execution returned. A non-nil empty slice means it
	// returned no rows; nil would mean it was not observed, which is why the
	// owning Boundary uses a pointer instead.
	Rows []BoundaryRow `json:"rows"`
	// Complete is false when the execution did not reach the end of what it was
	// measuring. A match over an incomplete observation is not a match.
	Complete bool `json:"complete"`
	// IncompleteReason says why, when Complete is false.
	IncompleteReason string `json:"incompleteReason,omitempty"`
}

// BoundaryDifference is one row-level difference.
type BoundaryDifference struct {
	// Row is the 1-based position in the compared sets, for locating the row.
	// It is a position in the comparison, not a business order.
	Row int `json:"row"`
	// Kind is missing, unexpected, or cell.
	Kind string `json:"kind"`
	// Column is set for a cell difference.
	Column string `json:"column,omitempty"`
	// Expected and Observed are the two cell kinds, for a cell difference. They
	// are named rather than printed so "NULL vs zero" is visible as itself.
	Expected string `json:"expected,omitempty"`
	Observed string `json:"observed,omitempty"`
}

// Difference kinds.
const (
	// DifferenceMissing means the expectation has a row the observation did not.
	DifferenceMissing = "missing"
	// DifferenceUnexpected means the observation has a row the expectation did
	// not.
	DifferenceUnexpected = "unexpected"
	// DifferenceCell means both rows exist and one cell differs.
	DifferenceCell = "cell"
)

// Display orders.
const (
	// DisplayOrderAsDeclared keeps the declared sequence. It is the only order
	// this projection uses, because a sort would be a claim about rank.
	DisplayOrderAsDeclared = "as-declared"
)

// BuildBoundary compares one boundary's expectation with its observation.
//
// The rule is that expected and observed never substitute for each other: an
// absent observation yields not-observed, never a match, and an incomplete
// observation yields observation-incomplete even when every row it did return
// agrees.
//
// Rows are compared positionally within the declared order, because the
// expectation is a sequence the reviewer wrote. A set comparison would hide a
// reordering, and #2387 forbids reading a display order as a business rank, so
// this does not sort either side.
func BuildBoundary(boundary Boundary) Boundary {
	boundary.DisplayOrder = DisplayOrderAsDeclared
	boundary.Differences = nil
	boundary.Unresolved = append([]string(nil), boundary.Unresolved...)
	boundary.Unresolved = append(boundary.Unresolved,
		"row-identity-not-asserted",
		"business-order-not-asserted",
	)

	if boundary.Observed == nil {
		// No execution: the expectation is displayed and nothing is claimed
		// about it. This is the normal state, not a failure.
		boundary.State = BoundaryNotObserved
		boundary.Unresolved = append(boundary.Unresolved, "not-executed")
		return boundary
	}

	boundary.State = BoundaryMatched
	if !boundary.Observed.Complete {
		// A partial observation cannot support a match, however many rows agreed.
		boundary.State = BoundaryObservationIncomplete
		reason := boundary.Observed.IncompleteReason
		if reason == "" {
			reason = "the observation did not reach its end"
		}
		boundary.Unresolved = append(boundary.Unresolved, "observation-incomplete: "+reason)
	}

	limit := len(boundary.Expected)
	if len(boundary.Observed.Rows) > limit {
		limit = len(boundary.Observed.Rows)
	}
	for i := 0; i < limit; i++ {
		if i >= len(boundary.Expected) {
			boundary.Differences = append(boundary.Differences, BoundaryDifference{
				Row: i + 1, Kind: DifferenceUnexpected,
			})
			continue
		}
		if i >= len(boundary.Observed.Rows) {
			boundary.Differences = append(boundary.Differences, BoundaryDifference{
				Row: i + 1, Kind: DifferenceMissing,
			})
			continue
		}
		expectedRow := boundary.Expected[i]
		observedRow := boundary.Observed.Rows[i]
		for _, column := range boundary.Columns {
			expectedCell := expectedRow.Cell(column)
			observedCell := observedRow.Cell(column)
			if expectedCell.Kind == observedCell.Kind && expectedCell.Text == observedCell.Text {
				continue
			}
			boundary.Differences = append(boundary.Differences, BoundaryDifference{
				Row: i + 1, Kind: DifferenceCell, Column: column,
				Expected: expectedCell.Kind, Observed: observedCell.Kind,
			})
			// The column kinds are named so NULL versus zero is visible as the
			// difference it is, rather than as two empty renderings.
			if expectedCell.Kind != observedCell.Kind {
				boundary.Unresolved = append(boundary.Unresolved,
					fmt.Sprintf("row %d %s: expected %s, observed %s", i+1, column, expectedCell.Kind, observedCell.Kind))
			}
		}
	}
	if len(boundary.Differences) > 0 && boundary.State == BoundaryMatched {
		boundary.State = BoundaryMismatched
	}
	return boundary
}

// StageProjection is a whole query's boundaries in dependency order, with the
// expected/observed separation preserved at every one.
type StageProjection struct {
	// Query names the query the boundaries describe.
	Query string `json:"query"`
	// Boundaries are ordered from the innermost stage to the root, so a reader
	// follows the data the way it flows.
	Boundaries []Boundary `json:"boundaries"`
	// Summary counts the states so a reader sees the shape before the detail.
	Summary StageSummary `json:"summary"`
	// Unresolved names what the projection as a whole does not decide.
	Unresolved []string `json:"unresolved,omitempty"`
}

// StageSummary counts boundary states.
type StageSummary struct {
	Boundaries            int `json:"boundaries"`
	NotObserved           int `json:"notObserved"`
	Matched               int `json:"matched"`
	Mismatched            int `json:"mismatched"`
	ObservationIncomplete int `json:"observationIncomplete"`
}

// BuildStageProjection builds and compares every boundary.
//
// The boundaries are given by the caller in the order they should be read; this
// function does not reorder them, because the order is the query's stage order
// and a sort would turn a display choice into a claim.
func BuildStageProjection(query string, boundaries []Boundary) StageProjection {
	projection := StageProjection{Query: query}
	for _, boundary := range boundaries {
		built := BuildBoundary(boundary)
		projection.Boundaries = append(projection.Boundaries, built)
		switch built.State {
		case BoundaryNotObserved:
			projection.Summary.NotObserved++
		case BoundaryMatched:
			projection.Summary.Matched++
		case BoundaryMismatched:
			projection.Summary.Mismatched++
		case BoundaryObservationIncomplete:
			projection.Summary.ObservationIncomplete++
		}
	}
	projection.Summary.Boundaries = len(projection.Boundaries)
	projection.Unresolved = append(projection.Unresolved,
		"expected-values-are-declared-not-accepted",
		"matching-rows-do-not-prove-the-expectation-was-right",
	)
	return projection
}
