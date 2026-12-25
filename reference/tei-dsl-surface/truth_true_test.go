package dslsurface

import (
	"strings"
	"testing"
)

// tei.truth.is-true / every-is-true are the positive twins of is-false /
// every-is-false: the same three states (present truth, absent, unread) answer
// the opposite question.
const truthTrueSource = `namespace demo
data Item
  attribute flag std.boolean
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.is_true
  takes value: truth
implement demo.is_true use tei.truth.is-true
operator demo.every_is_true
  takes value: truth of each row
implement demo.every_is_true use tei.truth.every-is-true
rule demo.item.flag_is_true:
  demo.item.flag is demo.is_true
rule demo.item.all_flags_true:
  demo.item.flag is demo.every_is_true per demo.order.items
`

func TestTruthIsTrueAndEveryIsTrue(t *testing.T) {
	w, err := lowerSource(t, truthTrueSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	per := func(ruleID string, rows []Row) Decision {
		got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
		if err != nil {
			t.Fatalf("decide %s: %v", ruleID, err)
		}
		return got
	}
	tr := Row{"demo.item.flag": {Kind: ValueTruth, Truth: true}}
	fa := Row{"demo.item.flag": {Kind: ValueTruth, Truth: false}}
	unread := Row{"demo.item.flag": {Kind: ValueUnread}}

	if got := per("demo.item.flag_is_true", []Row{tr}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("is-true true: %+v", got)
	}
	if got := per("demo.item.flag_is_true", []Row{fa}); got.State != StateNotSatisfied {
		t.Fatalf("is-true false: %+v", got)
	}
	if got := per("demo.item.all_flags_true", []Row{tr, tr}); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("every-is-true all: %+v", got)
	}
	if got := per("demo.item.all_flags_true", []Row{tr, fa}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("every-is-true with false: %+v", got)
	}
	if got := per("demo.item.all_flags_true", []Row{tr, unread}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-2") {
		t.Fatalf("every-is-true unread: %+v", got)
	}
	if got := per("demo.item.all_flags_true", nil); got.State != StateSatisfied {
		t.Fatalf("every-is-true empty: %+v", got)
	}
}
