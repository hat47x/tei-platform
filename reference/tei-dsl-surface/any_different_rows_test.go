package dslsurface

import (
	"strings"
	"testing"
)

// tei.any.every-different-from / some-different-from are the row forms over an
// `any` input: every row's value differs from its other (∀), and some row's
// value differs (∃). Values are compared as the values they were read as, so a
// number and a text are different values. A row nobody read cannot answer.
const anyDifferentRowsSource = `namespace demo
data Pair
  attribute left std.any
  attribute right std.any
data Group
  attribute group_id std.identifier
  relation pairs to demo.pair many
operator demo.every_different
  takes value: any of each row
  takes other: any of each row
implement demo.every_different use tei.any.every-different-from
operator demo.some_different
  takes value: any of each row
  takes other: any of each row
  confirms on some rows
implement demo.some_different use tei.any.some-different-from
rule demo.pair.all_different:
  demo.pair.left is demo.every_different other: demo.pair.right per demo.group.pairs
rule demo.pair.some_differs:
  demo.pair.left is demo.some_different other: demo.pair.right per demo.group.pairs
`

func decideAnyRowRule(t *testing.T, ruleID string, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, anyDifferentRowsSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.pair": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestAnyEveryDifferentFrom(t *testing.T) {
	num := func(n float64) TypedValue { return TypedValue{Kind: ValueNumber, Number: n} }
	row := func(l, r TypedValue) Row {
		return Row{"demo.pair.left": l, "demo.pair.right": r}
	}

	// Every row differs: holds.
	if got := decideAnyRowRule(t, "demo.pair.all_different", []Row{row(num(1), num(2)), row(num(3), num(4))}); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("all different: %+v", got)
	}
	// One equal pair refutes the universal.
	if got := decideAnyRowRule(t, "demo.pair.all_different", []Row{row(num(1), num(1))}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("equal pair: %+v", got)
	}
	// A number and a text spelling the same characters are different values.
	if got := decideAnyRowRule(t, "demo.pair.all_different", []Row{row(num(5), TypedValue{Kind: ValueText, Text: "5"})}); got.State != StateSatisfied {
		t.Fatalf("number vs text is different: %+v", got)
	}
	// A row nobody read cannot answer.
	if got := decideAnyRowRule(t, "demo.pair.all_different", []Row{
		{"demo.pair.left": {Kind: ValueUnread}, "demo.pair.right": {Kind: ValueNumber, Number: 2}},
	}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread: %+v", got)
	}
	// The empty relation holds (every over no rows).
	if got := decideAnyRowRule(t, "demo.pair.all_different", nil); got.State != StateSatisfied {
		t.Fatalf("empty every: %+v", got)
	}
}

func TestAnySomeDifferentFrom(t *testing.T) {
	num := func(n float64) TypedValue { return TypedValue{Kind: ValueNumber, Number: n} }
	row := func(l, r TypedValue) Row {
		return Row{"demo.pair.left": l, "demo.pair.right": r}
	}

	// A differing row is the witness.
	if got := decideAnyRowRule(t, "demo.pair.some_differs", []Row{row(num(1), num(1)), row(num(2), num(3))}); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some differs witness: %+v", got)
	}
	// All pairs equal: refuted on complete rows.
	if got := decideAnyRowRule(t, "demo.pair.some_differs", []Row{row(num(1), num(1)), row(num(2), num(2))}); got.State != StateNotSatisfied {
		t.Fatalf("all equal: %+v", got)
	}
	// The empty relation refutes "some row".
	if got := decideAnyRowRule(t, "demo.pair.some_differs", nil); got.State != StateNotSatisfied {
		t.Fatalf("empty some: %+v", got)
	}
}
