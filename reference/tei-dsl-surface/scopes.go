package dslsurface

import (
	"fmt"

	"tei/internal/semantic"
)

// This file implements row-scoped operators: an operator whose input is
// declared `of each row` is asked once for the whole relation, not once per
// row. The three-valued answer (Tri) and its composition with Coverage mirror
// the product's row-scope design
// (internal/semantic/validationeval/row_scope.go), so a partly read relation
// is never answered more strongly than its declaration allows.

// Tri is an answer that may depend on something that was not read.
type Tri int

const (
	TriNo Tri = iota
	TriYes
	TriMaybe
)

func triAnd(a, b Tri) Tri {
	switch {
	case a == TriNo || b == TriNo:
		return TriNo
	case a == TriYes && b == TriYes:
		return TriYes
	default:
		return TriMaybe
	}
}

func triOr(a, b Tri) Tri {
	switch {
	case a == TriYes || b == TriYes:
		return TriYes
	case a == TriNo && b == TriNo:
		return TriNo
	default:
		return TriMaybe
	}
}

func triFold(identity Tri, join func(a, b Tri) Tri, answers []Tri) Tri {
	out := identity
	for _, answer := range answers {
		out = join(out, answer)
	}
	return out
}

// RowState distinguishes a reading of a row from the absence of a reading.
// Absent is a reading ("the record holds no value"); unread is not a reading
// ("the column was not returned").
type RowState uint8

const (
	RowPresent RowState = iota
	RowAbsent
	RowUnread
)

// RowReading is one input's state in one row.
type RowReading struct {
	State RowState
	Value TypedValue
	Index int
}

func operatorHasEachRowInput(op semantic.Operator) bool {
	for _, in := range op.Inputs {
		if in.OfEachRow {
			return true
		}
	}
	return false
}

type rowOperatorImpl func(cols map[string][]RowReading) (Tri, string, *Diagnostic)

var rowReferenceOperators = map[string]rowOperatorImpl{
	// The row day predicates: every row's day not before its deadline / not
	// after its cutoff, and "some row is before its deadline / after its
	// cutoff". A day that was not read or holds no value cannot answer; a row
	// that is not a day is a type error.
	"tei.day.every-not-before": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return dayEveryFold(cols, "value", "deadline", "tei.day.every-not-before", func(c int) bool { return c >= 0 })
	},
	"tei.day.every-not-after": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return dayEveryFold(cols, "value", "cutoff", "tei.day.every-not-after", func(c int) bool { return c <= 0 })
	},
	"tei.day.some-before": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return daySomeFold(cols, "value", "deadline", "tei.day.some-before", func(c int) bool { return c < 0 })
	},
	"tei.day.some-after": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return daySomeFold(cols, "value", "cutoff", "tei.day.some-after", func(c int) bool { return c > 0 })
	},
	// The remaining number row-scoped predicates (#6485's shipped set).
	"tei.number.every-non-negative": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryPredicate(cols, "tei.number.every-non-negative", func(n float64) bool { return n >= 0 }, TriYes, triAnd)
	},
	"tei.number.every-non-zero": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryPredicate(cols, "tei.number.every-non-zero", func(n float64) bool { return n != 0 }, TriYes, triAnd)
	},
	"tei.number.every-at-least": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryFoldCompare(cols, "value", "floor", "tei.number.every-at-least", func(value, bound float64) bool { return value >= bound })
	},
	"tei.number.some-negative": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryPredicate(cols, "tei.number.some-negative", func(n float64) bool { return n < 0 }, TriNo, triOr)
	},
	"tei.number.some-zero": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryPredicate(cols, "tei.number.some-zero", func(n float64) bool { return n == 0 }, TriNo, triOr)
	},
	// tei.number.every-at-most is the product's row-scoped universal.
	"tei.number.every-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryFold(cols, "value", "limit", "tei.number.every-at-most")
	},
	"tei.number.every-within": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		values, lows, dg := pairedColumns(cols, "value", "low")
		if dg != nil {
			return TriMaybe, "", dg
		}
		highs, _, dg := pairedColumns(cols, "high", "high")
		if dg != nil {
			return TriMaybe, "", dg
		}
		var answers []Tri
		reason := ""
		for i := range values {
			v, l, h := values[i], lows[i], highs[i]
			if v.State != RowPresent || l.State != RowPresent || h.State != RowPresent {
				answers = append(answers, TriMaybe)
				if reason == "" {
					reason = rowReason(v, l, i)
				}
				continue
			}
			if v.Value.Kind != ValueNumber || l.Value.Kind != ValueNumber || h.Value.Kind != ValueNumber {
				return TriMaybe, "", numberAtRow("tei.number.every-within", i)
			}
			if l.Value.Number > h.Value.Number {
				return TriMaybe, "", &Diagnostic{Code: "E_OPERATION", Message: fmt.Sprintf("tei.number.every-within low %g is greater than high %g at row %d", l.Value.Number, h.Value.Number, i+1)}
			}
			if v.Value.Number < l.Value.Number || v.Value.Number > h.Value.Number {
				answers = append(answers, TriNo)
				continue
			}
			answers = append(answers, TriYes)
		}
		return triFold(TriYes, triAnd, answers), reason, nil
	},
	"tei.number.some-above": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberSomeFold(cols, "value", "limit", "above", "tei.number.some-above")
	},
	"tei.number.some-below": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberSomeFold(cols, "value", "floor", "below", "tei.number.some-below")
	},
	"tei.number.some-outside": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		values, lows, dg := pairedColumns(cols, "value", "low")
		if dg != nil {
			return TriMaybe, "", dg
		}
		highs, _, dg := pairedColumns(cols, "high", "high")
		if dg != nil {
			return TriMaybe, "", dg
		}
		// The bounds run in one direction: a low above its high is the same
		// wrong range specification every-within refuses, reported before any
		// row is compared rather than turned into a decided answer.
		for i := range values {
			l, h := lows[i], highs[i]
			if l.State != RowPresent || h.State != RowPresent {
				continue
			}
			if l.Value.Kind == ValueNumber && h.Value.Kind == ValueNumber && l.Value.Number > h.Value.Number {
				return TriMaybe, "", &Diagnostic{Code: "E_OPERATION", Message: fmt.Sprintf("tei.number.some-outside low %g is greater than high %g at row %d", l.Value.Number, h.Value.Number, i+1)}
			}
		}
		var answers []Tri
		reason := ""
		for i := range values {
			v, l, h := values[i], lows[i], highs[i]
			if v.State != RowPresent || l.State != RowPresent || h.State != RowPresent {
				answers = append(answers, TriMaybe)
				if reason == "" {
					reason = rowReason(v, l, i)
				}
				continue
			}
			if v.Value.Kind != ValueNumber || l.Value.Kind != ValueNumber || h.Value.Kind != ValueNumber {
				return TriMaybe, "", numberAtRow("tei.number.some-outside", i)
			}
			if v.Value.Number < l.Value.Number || v.Value.Number > h.Value.Number {
				answers = append(answers, TriYes)
				continue
			}
			answers = append(answers, TriNo)
		}
		return triFold(TriNo, triOr, answers), reason, nil
	},
	"tei.text.every-non-empty": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		values, _, dg := pairedColumns(cols, "value", "value")
		if dg != nil {
			return TriMaybe, "", dg
		}
		var answers []Tri
		reason := ""
		for i, v := range values {
			if v.State != RowPresent {
				answers = append(answers, TriMaybe)
				if reason == "" {
					reason = rowReason(v, v, i)
				}
				continue
			}
			if v.Value.Kind != ValueText {
				return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("tei.text.every-non-empty reads text at row %d, got %s", i+1, v.Value.Kind)}
			}
			if v.Value.Text == "" {
				answers = append(answers, TriNo)
				continue
			}
			answers = append(answers, TriYes)
		}
		return triFold(TriYes, triAnd, answers), reason, nil
	},
	"tei.any.every-same-as": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triAnd, TriYes, true)
	},
	"tei.any.every-different-from": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triAnd, TriYes, false)
	},
	"tei.any.some-same-as": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triOr, TriNo, true)
	},
	"tei.any.some-different-from": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triOr, TriNo, false)
	},
	// tei.text.every-same-as / some-different-from compare value with other row
	// by row, never across rows: a column reordering must not pair texts that
	// do not belong together. They are the text reading of the same row fold
	// the any-kind predicates use.
	"tei.text.every-same-as": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triAnd, TriYes, true)
	},
	"tei.text.some-different-from": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return anyRowFold(cols, triOr, TriNo, false)
	},
	// tei.text.some-empty asks whether some row holds the text of length zero.
	// A row nobody read or a row that holds no value cannot answer it, and the
	// empty relation refutes "some row".
	"tei.text.some-empty": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		values, _, dg := pairedColumns(cols, "value", "value")
		if dg != nil {
			return TriMaybe, "", dg
		}
		var answers []Tri
		reason := ""
		for i := range values {
			v := values[i]
			if v.State != RowPresent {
				answers = append(answers, TriMaybe)
				if reason == "" {
					reason = rowReason(v, v, i)
				}
				continue
			}
			if v.Value.Kind != ValueText {
				return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("tei.text.some-empty reads a text at row %d, got %s", i+1, v.Value.Kind)}
			}
			if v.Value.Text == "" {
				answers = append(answers, TriYes)
				continue
			}
			answers = append(answers, TriNo)
		}
		return triFold(TriNo, triOr, answers), reason, nil
	},
	// tei.presence.some-present / some-absent are the existential duals: does
	// some row hold a value (or hold none)? An unread row cannot answer, and
	// the empty relation refutes "some row".
	"tei.presence.some-present": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return presenceSomeFold(cols, true, "tei.presence.some-present")
	},
	"tei.presence.some-absent": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return presenceSomeFold(cols, false, "tei.presence.some-absent")
	},
	// tei.truth.some-is-true / some-is-false are the existential duals of the
	// row truth predicates: does some row's truth equal the asked truth?
	"tei.truth.some-is-true": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return truthSomeFold(cols, true, "tei.truth.some-is-true")
	},
	"tei.truth.some-is-false": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return truthSomeFold(cols, false, "tei.truth.some-is-false")
	},
	// tei.presence.every-present / every-absent are the row-scoped presence
	// predicates: of every row, ask whether that row holds a value (or holds
	// none). A present value is the answer for every-present; an absent cell
	// is the reading that the record holds no value; a column nobody read
	// leaves the answer undecided. The empty relation holds.
	"tei.presence.every-present": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return presenceEveryFold(cols, true, "tei.presence.every-present")
	},
	"tei.presence.every-absent": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return presenceEveryFold(cols, false, "tei.presence.every-absent")
	},
	// tei.truth.every-is-true is the positive twin of every-is-false: every
	// row's truth is asked whether it is true.
	"tei.truth.every-is-true": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return truthEveryFold(cols, true, "tei.truth.every-is-true")
	},
	// tei.truth.every-is-false is the product's row-scoped truth predicate:
	// it asks, of every row, whether that row's truth is false. A row that
	// holds no value or was not read cannot be compared, so the answer is
	// Maybe unless another row refutes it; the empty relation holds (every
	// over no rows).
	"tei.truth.every-is-false": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		values, _, dg := pairedColumns(cols, "value", "value")
		if dg != nil {
			return TriMaybe, "", dg
		}
		if len(values) == 0 {
			return TriYes, "", nil
		}
		var answers []Tri
		reason := ""
		for i := range values {
			v := values[i]
			if v.State != RowPresent {
				answers = append(answers, TriMaybe)
				if reason == "" {
					reason = rowReason(v, v, i)
				}
				continue
			}
			if v.Value.Kind != ValueTruth {
				return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("tei.truth.every-is-false reads a truth at row %d, got %s", i+1, v.Value.Kind)}
			}
			if v.Value.Truth {
				answers = append(answers, TriNo)
				continue
			}
			answers = append(answers, TriYes)
		}
		return triFold(TriYes, triAnd, answers), reason, nil
	},
	"tei.number.mean-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return meanAtMost(cols, "amount")
	},
	"tei.number.min-at-least": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return minAtLeast(cols, "amount")
	},
	"tei.number.max-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return maxAtMost(cols, "amount")
	},
	"tei.any.distinct-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return distinctAtMost(cols, "value")
	},
	"stock.at_most_limit": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return numberEveryFold(cols, "value", "limit", "stock.at_most_limit")
	},
	"tei.number.sum-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return sumAtMost(cols, "amount", "tei.number.sum-at-most")
	},
	"sales.sum-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return sumAtMost(cols, "amount", "sales.sum-at-most")
	},
	"tei.number.count-at-most": func(cols map[string][]RowReading) (Tri, string, *Diagnostic) {
		return countAtMost(cols, "value", "limit", "tei.number.count-at-most")
	},
}

// commonLimit reads the one limit the relation states. Each row's limit is
// read from the same relation, so limits that differ are a declaration error
// rather than an answer about one of the rows.
func commonLimit(limits []RowReading) (float64, bool, string, *Diagnostic) {
	if len(limits) == 0 {
		return 0, false, "rows-not-read", nil
	}
	for i, l := range limits {
		if l.State != RowPresent {
			return 0, false, rowReason(l, l, i), nil
		}
		if l.Value.Kind != ValueNumber {
			bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("the limit at row %d is not a number", i+1)}
			return 0, false, "", &bad
		}
		if i > 0 && l.Value.Number != limits[0].Value.Number {
			bad := Diagnostic{Code: "E_OPERATION", Message: fmt.Sprintf("the rows state different limits (%g and %g); a row-scoped aggregate compares against one limit", limits[0].Value.Number, l.Value.Number)}
			return 0, false, "", &bad
		}
	}
	return limits[0].Value.Number, true, "", nil
}

// sumAtMost sums the amounts of the rows and compares the total with the
// relation's limit. An absent amount with an explicit `absent as zero` mapping
// is a zero in the sum; without a mapping the total is not known.
func sumAtMost(cols map[string][]RowReading, amountName, operator string) (Tri, string, *Diagnostic) {
	amounts, limits, dg := pairedColumns(cols, amountName, "limit")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(amounts) == 0 {
		return TriYes, "", nil
	}
	limit, known, reason, dg := commonLimit(limits)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if !known {
		return TriMaybe, reason, nil
	}
	sum := 0.0
	for i, a := range amounts {
		if a.State != RowPresent {
			// An amount nobody could read leaves the total unknown. It is not
			// zero: zero is a value the record stated or the mapping declared.
			return TriMaybe, rowReason(a, a, i), nil
		}
		if a.Value.Kind != ValueNumber {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s reads numbers at row %d", operator, i+1)}
		}
		sum += a.Value.Number
	}
	if sum > limit {
		return TriNo, "", nil
	}
	return TriYes, "", nil
}

// countAtMost counts the rows that were read. A count over a partly read
// relation is a lower bound: exceeding the limit refutes, but staying under it
// is settled only by Coverage or by the declaration's policy.
func countAtMost(cols map[string][]RowReading, valueName, limitName, operator string) (Tri, string, *Diagnostic) {
	values, limits, dg := pairedColumns(cols, valueName, limitName)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	limit, known, reason, dg := commonLimit(limits)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if !known {
		return TriMaybe, reason, nil
	}
	if float64(len(values)) > limit {
		return TriNo, "", nil
	}
	return TriYes, "", nil
}

func numberEveryFold(cols map[string][]RowReading, name, limitName, operator string) (Tri, string, *Diagnostic) {
	values, limits, dg := pairedColumns(cols, name, limitName)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v, l := values[i], limits[i]
		if v.State != RowPresent || l.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, l, i)
			}
			continue
		}
		if v.Value.Kind != ValueNumber || l.Value.Kind != ValueNumber {
			return TriMaybe, "", numberAtRow(operator, i)
		}
		if v.Value.Number > l.Value.Number {
			answers = append(answers, TriNo)
			continue
		}
		answers = append(answers, TriYes)
	}
	return triFold(TriYes, triAnd, answers), reason, nil
}

// presenceEveryFold answers "every row holds a value" (wantPresent) or "every
// row holds no value": a present value answers yes for wantPresent and no
// otherwise; an absent cell answers the opposite. A column nobody read is
// undecided, and the empty relation holds.
func presenceEveryFold(cols map[string][]RowReading, wantPresent bool, operator string) (Tri, string, *Diagnostic) {
	values, _, dg := pairedColumns(cols, "value", "value")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v := values[i]
		switch v.State {
		case RowUnread:
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, v, i)
			}
		case RowPresent:
			if wantPresent {
				answers = append(answers, TriYes)
			} else {
				answers = append(answers, TriNo)
			}
		case RowAbsent:
			if wantPresent {
				answers = append(answers, TriNo)
			} else {
				answers = append(answers, TriYes)
			}
		default:
			return TriMaybe, "", &Diagnostic{Code: "E_OPERATION", Message: fmt.Sprintf("%s received unknown presence state at row %d", operator, i+1)}
		}
	}
	return triFold(TriYes, triAnd, answers), reason, nil
}

// presenceSomeFold answers "some row holds a value" (wantPresent) or "some row
// holds no value". A present value answers yes for wantPresent and no
// otherwise; an absent cell answers the opposite. A column nobody read cannot
// witness or refute, and the empty relation refutes "some row".
func presenceSomeFold(cols map[string][]RowReading, wantPresent bool, operator string) (Tri, string, *Diagnostic) {
	values, _, dg := pairedColumns(cols, "value", "value")
	if dg != nil {
		return TriMaybe, "", dg
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v := values[i]
		switch v.State {
		case RowUnread:
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, v, i)
			}
		case RowPresent:
			if wantPresent {
				answers = append(answers, TriYes)
			} else {
				answers = append(answers, TriNo)
			}
		case RowAbsent:
			if wantPresent {
				answers = append(answers, TriNo)
			} else {
				answers = append(answers, TriYes)
			}
		default:
			return TriMaybe, "", &Diagnostic{Code: "E_OPERATION", Message: fmt.Sprintf("%s received unknown presence state at row %d", operator, i+1)}
		}
	}
	return triFold(TriNo, triOr, answers), reason, nil
}

// truthEveryFold answers "every row's truth is the asked truth". A row that
// holds no value or was not read cannot be compared, and a non-truth cell is a
// type error. The empty relation holds.
func truthEveryFold(cols map[string][]RowReading, wantTruth bool, operator string) (Tri, string, *Diagnostic) {
	values, _, dg := pairedColumns(cols, "value", "value")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v := values[i]
		if v.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, v, i)
			}
			continue
		}
		if v.Value.Kind != ValueTruth {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s reads a truth at row %d, got %s", operator, i+1, v.Value.Kind)}
		}
		if v.Value.Truth == wantTruth {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(TriYes, triAnd, answers), reason, nil
}

// truthSomeFold answers "some row's truth is the asked truth". A row that holds
// no value or was not read cannot witness, and a non-truth cell is a type
// error. The empty relation refutes "some row".
func truthSomeFold(cols map[string][]RowReading, wantTruth bool, operator string) (Tri, string, *Diagnostic) {
	values, _, dg := pairedColumns(cols, "value", "value")
	if dg != nil {
		return TriMaybe, "", dg
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v := values[i]
		if v.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, v, i)
			}
			continue
		}
		if v.Value.Kind != ValueTruth {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s reads a truth at row %d, got %s", operator, i+1, v.Value.Kind)}
		}
		if v.Value.Truth == wantTruth {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(TriNo, triOr, answers), reason, nil
}

// numberSomeFold is the existential dual of numberEveryFold: a row that
// witnesses the comparison answers yes, a row that does not answers no, and a
// row nobody read answers maybe. The empty relation refutes "some row", so the
// fold starts at no. A witness is never hidden by an unread or absent row.
func numberSomeFold(cols map[string][]RowReading, name, limitName, direction, operator string) (Tri, string, *Diagnostic) {
	values, limits, dg := pairedColumns(cols, name, limitName)
	if dg != nil {
		return TriMaybe, "", dg
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v, l := values[i], limits[i]
		if v.State != RowPresent || l.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, l, i)
			}
			continue
		}
		if v.Value.Kind != ValueNumber || l.Value.Kind != ValueNumber {
			return TriMaybe, "", numberAtRow(operator, i)
		}
		witness := false
		switch direction {
		case "above":
			witness = v.Value.Number > l.Value.Number
		case "below":
			witness = v.Value.Number < l.Value.Number
		}
		if witness {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(TriNo, triOr, answers), reason, nil
}

// anyRowFold compares value with other row by row and folds the answers. It
// never compares values across rows: a column reordering must not pair values
// that do not belong together.
func anyRowFold(cols map[string][]RowReading, join func(a, b Tri) Tri, identity Tri, wantSame bool) (Tri, string, *Diagnostic) {
	values, others, dg := pairedColumns(cols, "value", "other")
	if dg != nil {
		return TriMaybe, "", dg
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v, o := values[i], others[i]
		if v.State != RowPresent || o.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, o, i)
			}
			continue
		}
		same := sameTypedValue(v.Value, o.Value)
		if same == wantSame {
			answers = append(answers, TriYes)
		} else {
			answers = append(answers, TriNo)
		}
	}
	return triFold(identity, join, answers), reason, nil
}

// numberEveryPredicate folds one number column with a per-row predicate. A row
// nobody read or a row that holds no value cannot answer, so it contributes
// Maybe and its reason; a non-number cell is a type error.
func numberEveryPredicate(cols map[string][]RowReading, operator string, holds func(float64) bool, identity Tri, join func(a, b Tri) Tri) (Tri, string, *Diagnostic) {
	values, _, dg := pairedColumns(cols, "value", "value")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return identity, "", nil
	}
	answers := make([]Tri, 0, len(values))
	reason := ""
	for i := range values {
		v := values[i]
		if v.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, v, i)
			}
			continue
		}
		if v.Value.Kind != ValueNumber {
			return TriMaybe, "", numberAtRow(operator, i)
		}
		if holds(v.Value.Number) {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(identity, join, answers), reason, nil
}

// numberEveryFoldCompare folds two number columns (value and bound) with one
// comparison. Missing or unread rows contribute Maybe; non-number cells are a
// type error; the empty relation holds.
func numberEveryFoldCompare(cols map[string][]RowReading, name, boundName, operator string, holds func(value, bound float64) bool) (Tri, string, *Diagnostic) {
	values, bounds, dg := pairedColumns(cols, name, boundName)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	answers := make([]Tri, 0, len(values))
	reason := ""
	for i := range values {
		v, b := values[i], bounds[i]
		if v.State != RowPresent || b.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, b, i)
			}
			continue
		}
		if v.Value.Kind != ValueNumber || b.Value.Kind != ValueNumber {
			return TriMaybe, "", numberAtRow(operator, i)
		}
		if holds(v.Value.Number, b.Value.Number) {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(TriYes, triAnd, answers), reason, nil
}

// dayEveryFold folds two day columns with one comparison per row. The empty
// relation holds; a row whose day or bound is missing contributes Maybe with
// its reason; a row that is not a day is a type error.
func dayEveryFold(cols map[string][]RowReading, dayName, boundName, operator string, holds func(int) bool) (Tri, string, *Diagnostic) {
	return dayFold(cols, dayName, boundName, operator, TriYes, triAnd, holds)
}

// daySomeFold is the existential dual: some row witnesses the comparison. The
// empty relation refutes "some row".
func daySomeFold(cols map[string][]RowReading, dayName, boundName, operator string, holds func(int) bool) (Tri, string, *Diagnostic) {
	return dayFold(cols, dayName, boundName, operator, TriNo, triOr, holds)
}

func dayFold(cols map[string][]RowReading, dayName, boundName, operator string, identity Tri, join func(a, b Tri) Tri, holds func(int) bool) (Tri, string, *Diagnostic) {
	values, bounds, dg := pairedColumns(cols, dayName, boundName)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return identity, "", nil
	}
	var answers []Tri
	reason := ""
	for i := range values {
		v, b := values[i], bounds[i]
		if v.State != RowPresent || b.State != RowPresent {
			answers = append(answers, TriMaybe)
			if reason == "" {
				reason = rowReason(v, b, i)
			}
			continue
		}
		day, err := dayText(v.Value)
		if err != nil {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s: row %d: %v", operator, i+1, err)}
		}
		bound, err := dayText(b.Value)
		if err != nil {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s: row %d: %v", operator, i+1, err)}
		}
		cmp := 0
		switch {
		case day < bound:
			cmp = -1
		case day > bound:
			cmp = 1
		}
		if holds(cmp) {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return triFold(identity, join, answers), reason, nil
}

func pairedColumns(cols map[string][]RowReading, first, second string) ([]RowReading, []RowReading, *Diagnostic) {
	a, ok := cols[first]
	if !ok {
		return nil, nil, &Diagnostic{Code: "E_INPUT_UNBOUND", Message: "operator input " + first + " is not bound"}
	}
	if second == first {
		return a, a, nil
	}
	b, ok := cols[second]
	if !ok {
		return nil, nil, &Diagnostic{Code: "E_INPUT_UNBOUND", Message: "operator input " + second + " is not bound"}
	}
	if len(a) != len(b) {
		return nil, nil, &Diagnostic{Code: "E_OPERATION", Message: "operator inputs " + first + " and " + second + " have different row counts"}
	}
	return a, b, nil
}

// sameTypedValue compares values as the kinds they were read as: a number and
// a text spelling the same characters are different values.
func sameTypedValue(a, b TypedValue) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case ValueNumber:
		return a.Number == b.Number
	case ValueText, ValueDate:
		return a.Text == b.Text
	case ValueTruth:
		return a.Truth == b.Truth
	default:
		return true
	}
}

func rowReason(a, b RowReading, index int) string {
	if a.State == RowUnread || b.State == RowUnread {
		return fmt.Sprintf("value-not-read-at-row-%d", index+1)
	}
	return fmt.Sprintf("value-absent-at-row-%d", index+1)
}

func numberAtRow(operator string, index int) *Diagnostic {
	return &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s reads numbers at row %d", operator, index+1)}
}

// decideRowScopedOperator builds one reading column per input, asks the
// implementation once, and composes the answer with Coverage in one place. A
// constant belongs to no record, so a row-scoped input refuses it rather than
// expanding it to every row.
func decideRowScopedOperator(rows []Row, coverage string, refutes, confirms bool, d *RuleDecl, op semantic.Operator, implID string) (Decision, error) {
	impl, ok := rowReferenceOperators[implID]
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s selects implementation %s, which this reference does not provide", d.OperatorID, implID)}}}
	}
	cols := map[string][]RowReading{}
	for index, in := range d.Inputs {
		decl := operatorInputByName(op, in.Name)
		if in.Constant != nil {
			// A constant states one value for the whole relation. It is written
			// into every row, so every input of one rule is one row long.
			value := *in.Constant
			if dg := checkValueKind(decl.Type, value, in.Name); dg != nil {
				return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
			}
			readings := make([]RowReading, 0, len(rows))
			for i := range rows {
				readings = append(readings, RowReading{State: RowPresent, Value: value, Index: i})
			}
			cols[in.Name] = readings
			continue
		}
		readings := make([]RowReading, 0, len(rows))
		for i, row := range rows {
			read, present := row[in.Ref]
			switch {
			case !present:
				readings = append(readings, RowReading{State: RowUnread, Index: i})
			case read.IsUnread():
				readings = append(readings, RowReading{State: RowUnread, Index: i})
			case read.IsAbsent():
				// The subject (first input) may state its mapping on the
				// declaration; every later input must state it on its own
				// assignment. A mapping is a name the rule may ask for, not a
				// default every rule of the operator reads.
				mapping := in.AbsentAs
				if index == 0 && mapping == "" {
					mapping = decl.AbsentAs
				}
				if mapped, ok := mapAbsent(mapping, implID); ok {
					if dg := checkValueKind(decl.Type, mapped, in.Name); dg != nil {
						return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
					}
					readings = append(readings, RowReading{State: RowPresent, Value: mapped, Index: i})
				} else {
					readings = append(readings, RowReading{State: RowAbsent, Index: i})
				}
			default:
				if dg := checkValueKind(decl.Type, read, in.Name); dg != nil {
					return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
				}
				readings = append(readings, RowReading{State: RowPresent, Value: read, Index: i})
			}
		}
		cols[in.Name] = readings
	}

	if d.GroupBy == "" {
		answer, reason, dg := impl(cols)
		if dg != nil {
			return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		return composeRowScope(string(d.Rule.ID), coverage, refutes, confirms, answer, reason), nil
	}
	groups, unknownReason, dg := groupIndices(rows, d.GroupBy)
	if dg != nil {
		return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
	}
	answer := TriYes
	reason := ""
	for _, group := range groups {
		groupCols := sliceColumns(cols, group)
		a, r, dg := impl(groupCols)
		if dg != nil {
			return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		answer = triAnd(answer, a)
		if reason == "" && r != "" {
			reason = r
		}
	}
	if unknownReason != "" {
		// A row whose group key nobody read belongs to no known group. It can
		// never strengthen the answer, so it contributes Maybe.
		answer = triAnd(answer, TriMaybe)
		if reason == "" {
			reason = unknownReason
		}
	}
	return composeRowScope(string(d.Rule.ID), coverage, refutes, confirms, answer, reason), nil
}

// composeRowScope is the one place a three-valued row answer becomes a
// Decision. It mirrors decideRowScoped: a refutation settles a partial read
// only with `refutes on some rows`, a witness only with `confirms on some rows`.
func composeRowScope(ruleID, coverage string, refutes, confirms bool, answer Tri, reason string) Decision {
	settling := TriMaybe
	switch {
	case refutes:
		settling = TriNo
	case confirms:
		settling = TriYes
	}
	out := Decision{Rule: ruleID, Coverage: coverage}
	if answer == TriMaybe {
		out.State = StateUndecided
		out.Reason = reason
		if out.Reason == "" {
			out.Reason = "rows-partially-read"
		}
		out.Coverage = CoveragePartial
		return out
	}
	if answer == settling {
		if answer == TriNo {
			out.State = StateNotSatisfied
			out.Reason = "counterexample-in-rows"
		} else {
			out.State = StateSatisfied
			out.Reason = "witness-in-rows"
		}
		return out
	}
	if reason != "" {
		// Claiming the other outcome needs every row.
		out.State = StateUndecided
		out.Reason = reason
		out.Coverage = CoveragePartial
		return out
	}
	if coverage == CoverageComplete {
		if answer == TriNo {
			out.State = StateNotSatisfied
			out.Reason = "counterexample-in-rows"
		} else {
			out.State = StateSatisfied
			out.Reason = "rows-hold"
		}
		return out
	}
	out.State = StateUndecided
	out.Reason = "rows-partially-read"
	return out
}

// groupIndices partitions the rows by the value of one attribute, in first
// appearance order. A row whose key is absent or unread belongs to no group; it
// is reported as a reason so the answer can be at best Maybe.
func groupIndices(rows []Row, attr string) ([][]int, string, *Diagnostic) {
	var groups [][]int
	order := map[string]int{}
	unknown := ""
	for i, row := range rows {
		read, present := row[attr]
		if !present {
			if unknown == "" {
				unknown = fmt.Sprintf("group-key-not-read-at-row-%d", i+1)
			}
			continue
		}
		if read.IsAbsent() {
			if unknown == "" {
				unknown = fmt.Sprintf("group-key-absent-at-row-%d", i+1)
			}
			continue
		}
		key := groupKey(read)
		if idx, ok := order[key]; ok {
			groups[idx] = append(groups[idx], i)
			continue
		}
		order[key] = len(groups)
		groups = append(groups, []int{i})
	}
	return groups, unknown, nil
}

func groupKey(v TypedValue) string {
	switch v.Kind {
	case ValueNumber:
		if v.Number == 0 {
			return "number:0" // -0 is the same number
		}
		return "number:" + fmt.Sprintf("%g", v.Number)
	case ValueTruth:
		return fmt.Sprintf("truth:%t", v.Truth)
	default:
		return string(v.Kind) + ":" + v.Text
	}
}

func sliceColumns(cols map[string][]RowReading, indices []int) map[string][]RowReading {
	out := make(map[string][]RowReading, len(cols))
	for name, readings := range cols {
		sliced := make([]RowReading, 0, len(indices))
		for _, i := range indices {
			sliced = append(sliced, readings[i])
		}
		out[name] = sliced
	}
	return out
}

// meanAtMost reads the amounts of the relation and compares their mean with the
// limit. An absent amount counts as zero only when the declaration said
// `absent as zero`; otherwise the mean is not known.
func meanAtMost(cols map[string][]RowReading, amountName string) (Tri, string, *Diagnostic) {
	amounts, limits, dg := pairedColumns(cols, amountName, "limit")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(amounts) == 0 {
		return TriYes, "", nil
	}
	limit, known, reason, dg := commonLimit(limits)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if !known {
		return TriMaybe, reason, nil
	}
	sum := 0.0
	for i, a := range amounts {
		if a.State != RowPresent {
			return TriMaybe, rowReason(a, a, i), nil
		}
		if a.Value.Kind != ValueNumber {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("tei.number.mean-at-most reads numbers at row %d", i+1)}
		}
		sum += a.Value.Number
	}
	if mean := sum / float64(len(amounts)); mean > limit {
		return TriNo, "", nil
	}
	return TriYes, "", nil
}

func minAtLeast(cols map[string][]RowReading, amountName string) (Tri, string, *Diagnostic) {
	return numberAggregate(cols, amountName, "tei.number.min-at-least",
		func(a, b float64) float64 {
			if a < b {
				return a
			}
			return b
		},
		func(aggregate, limit float64) bool { return aggregate >= limit })
}

func maxAtMost(cols map[string][]RowReading, amountName string) (Tri, string, *Diagnostic) {
	return numberAggregate(cols, amountName, "tei.number.max-at-most",
		func(a, b float64) float64 {
			if a > b {
				return a
			}
			return b
		},
		func(aggregate, limit float64) bool { return aggregate <= limit })
}

// numberAggregate folds one numeric column over the rows and compares the
// folded value with the relation's limit. An empty relation has no fold value
// and satisfies the universal form; absent or unread amounts leave it unknown.
func numberAggregate(cols map[string][]RowReading, amountName, operator string, fold func(a, b float64) float64, holds func(aggregate, limit float64) bool) (Tri, string, *Diagnostic) {
	amounts, limits, dg := pairedColumns(cols, amountName, "limit")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(amounts) == 0 {
		return TriYes, "", nil
	}
	limit, known, reason, dg := commonLimit(limits)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if !known {
		return TriMaybe, reason, nil
	}
	var aggregate float64
	for i, a := range amounts {
		if a.State != RowPresent {
			return TriMaybe, rowReason(a, a, i), nil
		}
		if a.Value.Kind != ValueNumber {
			return TriMaybe, "", &Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("%s reads numbers at row %d", operator, i+1)}
		}
		if i == 0 {
			aggregate = a.Value.Number
			continue
		}
		aggregate = fold(aggregate, a.Value.Number)
	}
	if holds(aggregate, limit) {
		return TriYes, "", nil
	}
	return TriNo, "", nil
}

// distinctAtMost counts the distinct values the rows hold and compares the
// count with the limit. Values are compared as the kinds they were read as.
func distinctAtMost(cols map[string][]RowReading, valueName string) (Tri, string, *Diagnostic) {
	values, limits, dg := pairedColumns(cols, valueName, "limit")
	if dg != nil {
		return TriMaybe, "", dg
	}
	if len(values) == 0 {
		return TriYes, "", nil
	}
	limit, known, reason, dg := commonLimit(limits)
	if dg != nil {
		return TriMaybe, "", dg
	}
	if !known {
		return TriMaybe, reason, nil
	}
	seen := map[string]bool{}
	for i, v := range values {
		if v.State != RowPresent {
			return TriMaybe, rowReason(v, v, i), nil
		}
		seen[groupKey(v.Value)] = true
	}
	if float64(len(seen)) > limit {
		return TriNo, "", nil
	}
	return TriYes, "", nil
}
