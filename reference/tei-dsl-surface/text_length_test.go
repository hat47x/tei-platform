package dslsurface

import (
	"strings"
	"testing"
)

// tei.text.at-most-length decides "the text holds at most limit characters",
// one character being one Unicode code point (a Go rune). The expectations are
// written from that meaning: an emoji is one character, "25" is two, the empty
// text is zero, and a fractional limit is an error rather than a rounded count.
const textLengthSource = `namespace demo
data Item
  attribute code std.text
  attribute limit std.decimal
operator demo.at_most_length
  takes value: text
  takes limit: number
implement demo.at_most_length use tei.text.at-most-length
rule demo.item.code_at_most:
  demo.item.code is demo.at_most_length limit: demo.item.limit
`

func decideTextLength(t *testing.T, text string, limit float64) (Decision, error) {
	t.Helper()
	w, err := lowerSource(t, textLengthSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{{
		"demo.item.code":  {Kind: ValueText, Text: text},
		"demo.item.limit": {Kind: ValueNumber, Number: limit},
	}}, Coverage: CoverageComplete}}
	return w.Decide("demo.item.code_at_most", rows)
}

func TestTextAtMostLengthCountsCodePoints(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		limit float64
		want  string
	}{
		{"five chars at five", "ABCDE", 5, StateSatisfied},
		{"six chars over five", "ABCDEF", 5, StateNotSatisfied},
		{"empty text at zero", "", 0, StateSatisfied},
		{"two chars at one", "25", 1, StateNotSatisfied},
		{"emoji is one character", "🙂", 1, StateSatisfied},
		{"two emoji at one", "🙂🙂", 1, StateNotSatisfied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decideTextLength(t, tc.text, tc.limit)
			if err != nil {
				t.Fatalf("decide: %v", err)
			}
			if got.State != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

// A limit that is not an integer is refused: a character count is a count, not
// a decimal rounded to whichever side the implementation chose.
func TestTextAtMostLengthRefusesFractionalLimit(t *testing.T) {
	_, err := decideTextLength(t, "AB", 1.5)
	if err == nil {
		t.Fatalf("fractional limit was accepted")
	}
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATION" || !strings.Contains(ds.Items[0].Message, "count of characters") {
		t.Fatalf("err = %v", err)
	}
}
