package dslsurface

import (
	"strings"
	"testing"
)

// tei.truth.every-is-false is the product's row-scoped truth predicate: of
// every row, ask whether that row's truth is false. The expectations are
// written from that meaning. A true row refutes, an unread or absent row
// leaves the answer undecided unless another row refutes, and the empty
// relation holds (every over no rows).
const everyIsFalseSource = `namespace demo
data Item
  attribute flag std.boolean
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.every_is_false
  takes value: truth of each row
implement demo.every_is_false use tei.truth.every-is-false
rule demo.item.all_flags_false:
  demo.item.flag is demo.every_is_false per demo.order.items
`

func decideEveryIsFalse(t *testing.T, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, everyIsFalseSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide("demo.item.all_flags_false", Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	return got
}

func TestEveryIsFalseDecidesRows(t *testing.T) {
	got := decideEveryIsFalse(t, []Row{
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
	})
	if got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("all false: %+v", got)
	}

	got = decideEveryIsFalse(t, []Row{
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
		{"demo.item.flag": {Kind: ValueTruth, Truth: true}},
	})
	if got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("true row did not refute: %+v", got)
	}

	got = decideEveryIsFalse(t, []Row{
		{"demo.item.flag": {Kind: ValueAbsent}},
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
	})
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-1") {
		t.Fatalf("absent row: %+v", got)
	}

	got = decideEveryIsFalse(t, []Row{
		{"demo.item.flag": {Kind: ValueUnread}},
		{"demo.item.flag": {Kind: ValueTruth, Truth: false}},
	})
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread row: %+v", got)
	}

	// The empty relation holds: every row of no rows is false.
	got = decideEveryIsFalse(t, nil)
	if got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("empty relation: %+v", got)
	}
}

// A number in a truth column is a type error, not a false truth.
func TestEveryIsFalseRefusesANumber(t *testing.T) {
	w, err := lowerSource(t, everyIsFalseSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.flag": {Kind: ValueNumber, Number: 0}},
	}, Coverage: CoverageComplete}}
	_, decideErr := w.Decide("demo.item.all_flags_false", rows)
	ds, ok := decideErr.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TYPE" || !strings.Contains(ds.Items[0].Message, "truth") {
		t.Fatalf("err = %v", decideErr)
	}
}
