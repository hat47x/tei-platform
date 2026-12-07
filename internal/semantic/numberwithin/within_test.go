package numberwithin

// DecideNumberWithin is the numeric comparison shared by the evaluator
// (internal/semantic/validationeval calls it through operator selection) and by
// the standalone generated Go (internal/codegen/goemit emits it). It carried no
// tests of its own, so the two meanings its comment states were held only by
// whatever a caller happened to check:
//
//   - "tests a closed interval": both ends belong to the interval.
//   - "A reversed interval is an error": low > high is refused, not answered
//     as an empty interval.
//
// Both are pinned here, because a change to either would move the answer of
// every rule that uses `within`, in the evaluator and in generated code at once.

import (
	"math/big"
	"testing"
)

// rat parses an exact decimal.
func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("%q is not an exact decimal", s)
	}
	return r
}

// "tests a closed interval" — both bounds are inside.
func TestDecideNumberWithinIncludesBothBounds(t *testing.T) {
	low, high := rat(t, "0"), rat(t, "10")

	for _, s := range []string{"0", "10"} {
		got, err := DecideNumberWithin(rat(t, s), low, high)
		if err != nil {
			t.Fatalf("within(%s): %v", s, err)
		}
		if !got {
			t.Fatalf("within(%s) = false; a closed interval includes its own bound", s)
		}
	}
}

// A value strictly inside is within.
func TestDecideNumberWithinAcceptsAValueInside(t *testing.T) {
	got, err := DecideNumberWithin(rat(t, "5"), rat(t, "0"), rat(t, "10"))
	if err != nil {
		t.Fatalf("within(5): %v", err)
	}
	if !got {
		t.Fatal("within(5) = false; 5 is inside [0, 10]")
	}
}

// A value outside either bound is not within.
func TestDecideNumberWithinRejectsAValueOutside(t *testing.T) {
	low, high := rat(t, "0"), rat(t, "10")
	for _, s := range []string{"-1", "11"} {
		got, err := DecideNumberWithin(rat(t, s), low, high)
		if err != nil {
			t.Fatalf("within(%s): %v", s, err)
		}
		if got {
			t.Fatalf("within(%s) = true; %s is outside [0, 10]", s, s)
		}
	}
}

// The comparison is exact, not a float approximation: a value just above the
// upper bound by a tiny exact amount is outside.
func TestDecideNumberWithinComparesExactly(t *testing.T) {
	// 10^30 + 1 over 10^30 is just above 1.
	numerator, ok := new(big.Int).SetString("1000000000000000000000000000001", 10)
	if !ok {
		t.Fatal("numerator literal did not parse")
	}
	denominator, ok := new(big.Int).SetString("1000000000000000000000000000000", 10)
	if !ok {
		t.Fatal("denominator literal did not parse")
	}
	just := new(big.Rat).SetFrac(numerator, denominator)

	got, err := DecideNumberWithin(just, rat(t, "0"), rat(t, "1"))
	if err != nil {
		t.Fatalf("within: %v", err)
	}
	if got {
		t.Fatal("a value above the upper bound by an exact fraction was called within")
	}
}

// "A reversed interval is an error" — low > high is refused rather than read as
// an empty interval that nothing is within.
func TestDecideNumberWithinRefusesAReversedInterval(t *testing.T) {
	got, err := DecideNumberWithin(rat(t, "5"), rat(t, "10"), rat(t, "0"))
	if err == nil {
		t.Fatalf("a reversed interval [10, 0] was answered %v instead of refused", got)
	}
}

// A single-point interval [n, n] contains exactly n.
func TestDecideNumberWithinAcceptsASinglePointInterval(t *testing.T) {
	got, err := DecideNumberWithin(rat(t, "7"), rat(t, "7"), rat(t, "7"))
	if err != nil {
		t.Fatalf("within: %v", err)
	}
	if !got {
		t.Fatal("within(7) on [7, 7] = false; the only point is inside")
	}

	got, err = DecideNumberWithin(rat(t, "8"), rat(t, "7"), rat(t, "7"))
	if err != nil {
		t.Fatalf("within: %v", err)
	}
	if got {
		t.Fatal("within(8) on [7, 7] = true; 8 is not the only point")
	}
}

// Every argument must be present: a missing one is refused, not read as zero.
func TestDecideNumberWithinRefusesAMissingArgument(t *testing.T) {
	low, high := rat(t, "0"), rat(t, "10")
	_, err := DecideNumberWithin(nil, low, high)
	if err == nil {
		t.Fatal("a missing value was read as zero instead of refused")
	}
	_, err = DecideNumberWithin(rat(t, "5"), nil, high)
	if err == nil {
		t.Fatal("a missing low bound was read instead of refused")
	}
	_, err = DecideNumberWithin(rat(t, "5"), low, nil)
	if err == nil {
		t.Fatal("a missing high bound was read instead of refused")
	}
}
