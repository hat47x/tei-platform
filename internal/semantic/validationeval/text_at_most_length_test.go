package validationeval

import (
	"math/big"
	"testing"

	"tei/internal/semantic"
)

// The expected answers below are written by hand from the operator's contract:
// one character is one Unicode code point, an empty text holds zero, and the
// limit is a count of characters (so a fractional limit is refused rather than
// rounded). They are not read back from the implementation.
func TestBuiltinTextAtMostLength(t *testing.T) {
	var atMostLength NamedImplementation
	for _, impl := range BuiltinImplementations() {
		if impl.ID == "tei.text.at-most-length" {
			atMostLength = impl
		}
	}
	if atMostLength.Values == nil {
		t.Fatal("tei.text.at-most-length is not registered")
	}
	limit := func(n int64) semantic.OperatorValue {
		return semantic.OperatorValue{Number: new(big.Rat).SetInt64(n)}
	}
	cases := []struct {
		text      string
		limit     *big.Rat
		want      bool
		wantError bool
	}{
		{"", new(big.Rat), true, false},
		{"", new(big.Rat).SetInt64(5), true, false},
		{"abc", new(big.Rat).SetInt64(3), true, false},
		{"abc", new(big.Rat).SetInt64(2), false, false},
		{"abcd", new(big.Rat).SetInt64(3), false, false},
		// One code point, not three bytes: "あいう" holds three characters.
		{"あいう", new(big.Rat).SetInt64(3), true, false},
		{"あいうえ", new(big.Rat).SetInt64(3), false, false},
		// One code point, not four bytes: two emoji hold two characters.
		{"😀😀", new(big.Rat).SetInt64(2), true, false},
		{"😀😀😀", new(big.Rat).SetInt64(2), false, false},
		// A combining mark is its own code point; the contract counts code
		// points, and the example table states the same.
		{"e\u0301", new(big.Rat).SetInt64(2), true, false},
		{"e\u0301", new(big.Rat).SetInt64(1), false, false},
		{"abc", new(big.Rat).SetInt64(-1), false, false},
		{"abc", big.NewRat(5, 2), false, true},
	}
	for _, tc := range cases {
		text := tc.text
		got, err := atMostLength.Values(map[string]semantic.OperatorValue{
			"value": {Text: &text},
			"limit": {Number: tc.limit},
		})
		if tc.wantError {
			if err == nil {
				t.Fatalf("text %q limit %s: accepted without a declaration error", tc.text, tc.limit.RatString())
			}
			continue
		}
		if err != nil {
			t.Fatalf("text %q limit %s: err=%v", tc.text, tc.limit.RatString(), err)
		}
		if got != tc.want {
			t.Fatalf("text %q limit %s: got=%v want=%v", tc.text, tc.limit.RatString(), got, tc.want)
		}
	}
	if _, err := atMostLength.Values(nil); err == nil {
		t.Fatal("missing inputs accepted")
	}
	if _, err := atMostLength.Values(map[string]semantic.OperatorValue{"limit": limit(3)}); err == nil {
		t.Fatal("missing value input accepted")
	}
	if _, err := atMostLength.Values(map[string]semantic.OperatorValue{"value": {Text: nil}, "limit": limit(3)}); err == nil {
		t.Fatal("present text without a value accepted")
	}
	if _, err := atMostLength.Values(map[string]semantic.OperatorValue{"value": {Text: new(string)}, "limit": {Number: nil}}); err == nil {
		t.Fatal("present limit without a number accepted")
	}
}
