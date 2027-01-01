package dslsurface

import (
	"strings"
	"testing"
)

// tei.any.same-as / different-from compare values of an `any` input as the
// values they were read as: a number and a text spelling the same characters
// are different values. The expectations are written from that meaning.
const anyFamilySource = `namespace demo
data Pair
  attribute left std.json
  attribute right std.json
operator demo.same_as
  takes value: any
  takes other: any
implement demo.same_as use tei.any.same-as
operator demo.different_from
  takes value: any
  takes other: any
implement demo.different_from use tei.any.different-from
rule demo.pair.left_same_as_right:
  demo.pair.left is demo.same_as other: demo.pair.right
rule demo.pair.left_different_from_right:
  demo.pair.left is demo.different_from other: demo.pair.right
`

func decideAnyRule(t *testing.T, ruleID string, left, right TypedValue) Decision {
	t.Helper()
	w, err := lowerSource(t, anyFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.pair": RowSet{Rows: []Row{{
		"demo.pair.left":  left,
		"demo.pair.right": right,
	}}, Coverage: CoverageComplete}}
	got, err := w.Decide(ruleID, rows)
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestAnySameAsComparesTypedValues(t *testing.T) {
	num := func(n float64) TypedValue { return TypedValue{Kind: ValueNumber, Number: n} }
	text := func(s string) TypedValue { return TypedValue{Kind: ValueText, Text: s} }
	truth := func(b bool) TypedValue { return TypedValue{Kind: ValueTruth, Truth: b} }

	// Same kind and same value are the same value.
	if got := decideAnyRule(t, "demo.pair.left_same_as_right", num(5), num(5)); got.State != StateSatisfied {
		t.Fatalf("number 5 = 5: %+v", got)
	}
	if got := decideAnyRule(t, "demo.pair.left_same_as_right", text("A"), text("A")); got.State != StateSatisfied {
		t.Fatalf("text A = A: %+v", got)
	}
	if got := decideAnyRule(t, "demo.pair.left_same_as_right", truth(true), truth(true)); got.State != StateSatisfied {
		t.Fatalf("truth true = true: %+v", got)
	}

	// A number and a text that spell the same characters are different values.
	if got := decideAnyRule(t, "demo.pair.left_same_as_right", num(5), text("5")); got.State != StateNotSatisfied {
		t.Fatalf("number 5 vs text 5: %+v", got)
	}
	if got := decideAnyRule(t, "demo.pair.left_same_as_right", num(5), num(6)); got.State != StateNotSatisfied {
		t.Fatalf("number 5 vs 6: %+v", got)
	}
}

func TestAnyDifferentFromIsTheDual(t *testing.T) {
	num := func(n float64) TypedValue { return TypedValue{Kind: ValueNumber, Number: n} }
	text := func(s string) TypedValue { return TypedValue{Kind: ValueText, Text: s} }
	if got := decideAnyRule(t, "demo.pair.left_different_from_right", num(5), text("5")); got.State != StateSatisfied {
		t.Fatalf("different kinds differ: %+v", got)
	}
	if got := decideAnyRule(t, "demo.pair.left_different_from_right", num(5), num(5)); got.State != StateNotSatisfied {
		t.Fatalf("same number is not different: %+v", got)
	}
}

// A cell whose kind states nothing (unread) cannot be compared: the answer is
// undecided with that row's reason.
func TestAnySameAsOnUnreadIsUndecided(t *testing.T) {
	w, err := lowerSource(t, anyFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.pair": RowSet{Rows: []Row{{
		"demo.pair.left":  {Kind: ValueUnread},
		"demo.pair.right": {Kind: ValueNumber, Number: 5},
	}}, Coverage: CoverageComplete}}
	got, err := w.Decide("demo.pair.left_same_as_right", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread: %+v", got)
	}
}
