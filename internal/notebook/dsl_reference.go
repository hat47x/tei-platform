package notebook

// Predicate lowering to the reference DSL surface. The reference package
// already implements a small set of comparison built-ins; this file maps the
// notebook comparison shapes that are exactly expressible with those built-ins
// and calls the reference implementation instead of restating its arithmetic.
//
// The boundary is explicit: equality of numbers/text/truth, strict date
// comparison, and arbitrary arithmetic expressions are not expressible by the
// reference built-ins and stay notebook-native. derive() and summarize() are
// table computations with no reference row-set API, so their null/group policy
// is checked by shared fixtures rather than by pretending they are lowered.

import (
	"fmt"
	"math"

	dslsurface "tei/reference/tei-dsl-surface"
)

// referenceCall is one lowered comparison: a reference builtin id, its typed
// arguments, and whether the result must be negated because the builtin
// implements the non-strict dual.
type referenceCall struct {
	id     string
	args   []dslsurface.TypedValue
	negate bool
}

// referenceComparison lowers a notebook comparison when the reference builtin
// expresses it exactly. It refuses null and non-finite numbers: the reference
// evaluator never receives absence, and NaN has no order.
func referenceComparison(op string, left, right Value) (*referenceCall, bool) {
	if left.Kind == KindNull || right.Kind == KindNull {
		return nil, false
	}
	switch op {
	case "<=", "<", ">=", ">":
		if left.Kind != KindNumber || right.Kind != KindNumber {
			return nil, false
		}
		if !finite(left.Number) || !finite(right.Number) {
			return nil, false
		}
		// every-at-most(value, limit) is value <= limit. The other comparisons
		// are its negation or its argument swap:
		//   value <  limit  == !(limit <= value)
		//   value >= limit  ==  limit <= value
		//   value >  limit  == !(value <= limit)
		numberLeft := dslsurface.TypedValue{Kind: dslsurface.ValueNumber, Number: left.Number}
		numberRight := dslsurface.TypedValue{Kind: dslsurface.ValueNumber, Number: right.Number}
		switch op {
		case "<=":
			return &referenceCall{id: "tei.number.every-at-most", args: []dslsurface.TypedValue{numberLeft, numberRight}}, true
		case "<":
			return &referenceCall{id: "tei.number.every-at-most", args: []dslsurface.TypedValue{numberRight, numberLeft}, negate: true}, true
		case ">=":
			return &referenceCall{id: "tei.number.every-at-most", args: []dslsurface.TypedValue{numberRight, numberLeft}}, true
		case ">":
			return &referenceCall{id: "tei.number.every-at-most", args: []dslsurface.TypedValue{numberLeft, numberRight}, negate: true}, true
		}
	case "==", "!=":
		if left.Kind == KindTruth && right.Kind == KindTruth {
			// is-false(truth) answers "the value is false". `== false` and
			// `!= true` are the same question; `== true` and `!= false` are
			// its negation.
			call := &referenceCall{
				id:   "tei.truth.is-false",
				args: []dslsurface.TypedValue{{Kind: dslsurface.ValueTruth, Truth: left.Truth}},
			}
			if (op == "==" && !right.Truth) || (op == "!=" && right.Truth) {
				return call, true
			}
			call.negate = true
			return call, true
		}
		if left.Kind == KindText && right.Kind == KindText && right.Text == "" {
			// non-empty(text) is true exactly when text != "". The empty
			// string is a value; a null left side was refused above.
			call := &referenceCall{
				id:   "tei.text.non-empty",
				args: []dslsurface.TypedValue{{Kind: dslsurface.ValueText, Text: left.Text}},
			}
			if op == "==" {
				call.negate = true
			}
			return call, true
		}
	}
	return nil, false
}

func finite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0)
}

// evalReferenceCall runs one lowered comparison in the reference package. A
// reference refusal is a programming error, not a row answer, so it is
// returned as an error rather than turned into false.
func evalReferenceCall(call *referenceCall) (bool, error) {
	result, err := dslsurface.EvaluateBuiltin(call.id, call.args)
	if err != nil {
		return false, fmt.Errorf("reference builtin %s: %w", call.id, err)
	}
	if call.negate {
		result = !result
	}
	return result, nil
}
