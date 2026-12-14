package notebook

// Predicate lowering to shared scalar operations. The DSL reference surface
// uses the same operations, without the Notebook importing a reference
// package. Type admission and absence stay at each surface's boundary;
// exact-decimal rule evaluation is not replaced by float64 comparison.

import (
	"math"

	"tei/internal/semantic"
)

// sharedComparison returns the result and whether the shape is supported by
// the common operations. Null and non-finite values are not lowered; the
// existing native comparison handles those and the other unsupported shapes.
func sharedComparison(op string, left, right Value) (bool, bool) {
	if left.Kind == KindNull || right.Kind == KindNull {
		return false, false
	}
	switch op {
	case "<=", "<", ">=", ">":
		if left.Kind != KindNumber || right.Kind != KindNumber {
			return false, false
		}
		if !finite(left.Number) || !finite(right.Number) {
			return false, false
		}
		switch op {
		case "<=":
			return semantic.Float64AtMost(left.Number, right.Number), true
		case "<":
			return !semantic.Float64AtMost(right.Number, left.Number), true
		case ">=":
			return semantic.Float64AtMost(right.Number, left.Number), true
		case ">":
			return !semantic.Float64AtMost(left.Number, right.Number), true
		}
	case "==", "!=":
		if left.Kind == KindTruth && right.Kind == KindTruth {
			result := semantic.TruthIsFalse(left.Truth)
			if (op == "==" && !right.Truth) || (op == "!=" && right.Truth) {
				return result, true
			}
			return !result, true
		}
		if left.Kind == KindText && right.Kind == KindText && right.Text == "" {
			result := semantic.TextNonEmpty(left.Text)
			if op == "==" {
				return !result, true
			}
			return result, true
		}
	}
	return false, false
}

func finite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0)
}
