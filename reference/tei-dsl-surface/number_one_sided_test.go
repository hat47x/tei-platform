package dslsurface

import (
	"strings"
	"testing"
)

// tei.number.at-most / at-least / non-zero are the product's one-sided number
// predicates: value <= limit, value >= floor, value != 0. The expectations are
// written from that meaning; a zero difference counts as "at most / at least",
// and non-zero is about the value, not its sign.
const oneSidedNumberSource = `namespace demo
data Item
  attribute qty std.decimal
  attribute cap std.decimal
  attribute floor std.decimal
operator demo.at_most
  takes value: number
  takes limit: number
implement demo.at_most use tei.number.at-most
operator demo.at_least
  takes value: number
  takes floor: number
implement demo.at_least use tei.number.at-least
operator demo.non_zero
  takes value: number
implement demo.non_zero use tei.number.non-zero
rule demo.item.qty_at_most:
  demo.item.qty is demo.at_most limit: demo.item.cap
rule demo.item.qty_at_least:
  demo.item.qty is demo.at_least floor: demo.item.floor
rule demo.item.qty_non_zero:
  demo.item.qty is demo.non_zero
`

func decideOneSided(t *testing.T, ruleID string, qty, bound float64) Decision {
	t.Helper()
	w, err := lowerSource(t, oneSidedNumberSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{{
		"demo.item.qty":   {Kind: ValueNumber, Number: qty},
		"demo.item.cap":   {Kind: ValueNumber, Number: bound},
		"demo.item.floor": {Kind: ValueNumber, Number: bound},
	}}, Coverage: CoverageComplete}}
	got, err := w.Decide(ruleID, rows)
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestNumberAtMostAndAtLeastIncludeTheBound(t *testing.T) {
	cases := []struct {
		name   string
		rule   string
		qty    float64
		bound  float64
		expect string
	}{
		{"at-most below", "demo.item.qty_at_most", 4, 5, StateSatisfied},
		{"at-most equal includes the bound", "demo.item.qty_at_most", 5, 5, StateSatisfied},
		{"at-most above", "demo.item.qty_at_most", 6, 5, StateNotSatisfied},
		{"at-least above", "demo.item.qty_at_least", 6, 5, StateSatisfied},
		{"at-least equal includes the bound", "demo.item.qty_at_least", 5, 5, StateSatisfied},
		{"at-least below", "demo.item.qty_at_least", 4, 5, StateNotSatisfied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideOneSided(t, tc.rule, tc.qty, tc.bound)
			if got.State != tc.expect {
				t.Fatalf("got %+v, want %s", got, tc.expect)
			}
		})
	}
}

// non-zero asks whether the value differs from zero, whatever its sign: a
// negative value is non-zero and is not refuted.
func TestNumberNonZero(t *testing.T) {
	got := decideOneSided(t, "demo.item.qty_non_zero", 3, 0)
	if got.State != StateSatisfied {
		t.Fatalf("positive is non-zero: %+v", got)
	}
	got = decideOneSided(t, "demo.item.qty_non_zero", -2, 0)
	if got.State != StateSatisfied {
		t.Fatalf("negative is non-zero: %+v", got)
	}
	got = decideOneSided(t, "demo.item.qty_non_zero", 0, 0)
	if got.State != StateNotSatisfied || !strings.Contains(got.Reason, "counterexample-at-row-1") {
		t.Fatalf("zero is not non-zero: %+v", got)
	}
}
