package semantic

import (
	"math"
	"testing"
)

func TestSharedScalarComparisonValues(t *testing.T) {
	for _, c := range []struct {
		left, right float64
		want        bool
	}{
		{-1, 0, true},
		{0, 0, true},
		{1, 0, false},
		{math.Inf(1), math.Inf(1), true},
		{math.NaN(), 0, false},
		{0, math.NaN(), false},
	} {
		if got := Float64AtMost(c.left, c.right); got != c.want {
			t.Fatalf("%v <= %v: got %v want %v", c.left, c.right, got, c.want)
		}
	}
	if !TruthIsFalse(false) || TruthIsFalse(true) {
		t.Fatal("truth comparison changed")
	}
	if TextNonEmpty("") || !TextNonEmpty(" ") || !TextNonEmpty("日本語") {
		t.Fatal("text comparison changed")
	}
}
