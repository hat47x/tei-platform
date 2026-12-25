package dslsurface

import (
	"strings"
	"testing"
)

// tei.truth.is-false is the product's single-record truth predicate (#6485):
// a present truth answers whether it is false. The expectations are written
// from that meaning, not read back from the implementation. A row that holds
// no value or was not read stays undecided, and the two states keep distinct
// reasons.
const isFalseSource = `namespace demo
data Item
  attribute flag std.boolean
operator demo.is_false
  takes value: truth
implement demo.is_false use tei.truth.is-false
rule demo.item.flag_is_false:
  demo.item.flag is demo.is_false
`

func TestTruthIsFalseDecidesPresentTruths(t *testing.T) {
	w, err := lowerSource(t, isFalseSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	decide := func(rows []Row) (Decision, error) {
		return w.Decide("demo.item.flag_is_false", Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	}
	got, err := decide([]Row{
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
		{"demo.item.flag": {Kind: ValueTruth, Truth: true}},
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied || !strings.Contains(got.Reason, "counterexample-at-row-2") {
		t.Fatalf("true row did not refute: %+v", got)
	}

	got, err = decide([]Row{{"demo.item.flag": {Kind: ValueTruth, Truth: false}}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("false row: %+v", got)
	}

	got, err = decide([]Row{{"demo.item.flag": {Kind: ValueAbsent}}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-1") {
		t.Fatalf("absent row: %+v", got)
	}

	got, err = decide([]Row{{"demo.item.flag": {Kind: ValueUnread}}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread row: %+v", got)
	}
}

// A number in a truth input is refused with a type diagnostic rather than
// read as true or false.
func TestTruthIsFalseRefusesANumber(t *testing.T) {
	w, err := lowerSource(t, isFalseSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.flag": {Kind: ValueNumber, Number: 1}},
	}, Coverage: CoverageComplete}}
	_, decideErr := w.Decide("demo.item.flag_is_false", rows)
	ds, ok := decideErr.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TYPE" || !strings.Contains(ds.Items[0].Message, "truth") {
		t.Fatalf("err = %v", decideErr)
	}
}
