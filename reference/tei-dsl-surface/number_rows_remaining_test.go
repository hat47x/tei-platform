package dslsurface

import (
	"testing"
)

// The remaining number row-scoped predicates (#6485's shipped set): every row
// non-negative / non-zero / at least its floor, and "some row is negative /
// zero". The expectations are written from that meaning. An unread row or a
// row holding no value cannot answer, so it leaves the fold Maybe; the empty
// relation holds for every and refutes some.
const numberRowsSource = `namespace demo
data Item
  attribute qty std.decimal
  attribute floor std.decimal
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.every_non_negative
  takes value: number of each row
implement demo.every_non_negative use tei.number.every-non-negative
operator demo.every_non_zero
  takes value: number of each row
implement demo.every_non_zero use tei.number.every-non-zero
operator demo.every_at_least
  takes value: number of each row
  takes floor: number
implement demo.every_at_least use tei.number.every-at-least
operator demo.some_negative
  takes value: number of each row
  confirms on some rows
implement demo.some_negative use tei.number.some-negative
operator demo.some_zero
  takes value: number of each row
  confirms on some rows
implement demo.some_zero use tei.number.some-zero
rule demo.item.qty_all_non_negative:
  demo.item.qty is demo.every_non_negative per demo.order.items
rule demo.item.qty_all_non_zero:
  demo.item.qty is demo.every_non_zero per demo.order.items
rule demo.item.qty_all_at_least:
  demo.item.qty is demo.every_at_least floor: demo.item.floor per demo.order.items
rule demo.item.some_qty_negative:
  demo.item.qty is demo.some_negative per demo.order.items
rule demo.item.some_qty_zero:
  demo.item.qty is demo.some_zero per demo.order.items
`

func decideNumberRows(t *testing.T, ruleID string, qty, floor []float64) Decision {
	t.Helper()
	w, err := lowerSource(t, numberRowsSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := make([]Row, 0, len(qty))
	for i := range qty {
		f := 0.0
		if i < len(floor) {
			f = floor[i]
		}
		rows = append(rows, Row{
			"demo.item.qty":   {Kind: ValueNumber, Number: qty[i]},
			"demo.item.floor": {Kind: ValueNumber, Number: f},
		})
	}
	got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestNumberEveryNonNegativeAndNonZero(t *testing.T) {
	if got := decideNumberRows(t, "demo.item.qty_all_non_negative", []float64{3, 0, 7}, nil); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("non-negative all: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.qty_all_non_negative", []float64{3, -1}, nil); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("non-negative -1: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.qty_all_non_zero", []float64{3, -2}, nil); got.State != StateSatisfied {
		t.Fatalf("non-zero all: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.qty_all_non_zero", []float64{3, 0}, nil); got.State != StateNotSatisfied {
		t.Fatalf("non-zero with 0: %+v", got)
	}
}

func TestNumberEveryAtLeastIncludesTheFloor(t *testing.T) {
	if got := decideNumberRows(t, "demo.item.qty_all_at_least", []float64{5, 6}, []float64{5, 5}); got.State != StateSatisfied {
		t.Fatalf("at least equal: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.qty_all_at_least", []float64{5, 4}, []float64{5, 5}); got.State != StateNotSatisfied {
		t.Fatalf("below floor: %+v", got)
	}
}

func TestNumberSomeNegativeAndZero(t *testing.T) {
	if got := decideNumberRows(t, "demo.item.some_qty_negative", []float64{3, -1}, nil); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some negative witness: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.some_qty_negative", []float64{3, 1}, nil); got.State != StateNotSatisfied {
		t.Fatalf("some negative no witness: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.some_qty_zero", []float64{3, 0}, nil); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some zero witness: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.some_qty_zero", []float64{3, 2}, nil); got.State != StateNotSatisfied {
		t.Fatalf("some zero no witness: %+v", got)
	}
	// The empty relation holds for "every" and is refuted by "some".
	if got := decideNumberRows(t, "demo.item.qty_all_non_negative", nil, nil); got.State != StateSatisfied {
		t.Fatalf("empty every: %+v", got)
	}
	if got := decideNumberRows(t, "demo.item.some_qty_negative", nil, nil); got.State != StateNotSatisfied {
		t.Fatalf("empty some: %+v", got)
	}
}
