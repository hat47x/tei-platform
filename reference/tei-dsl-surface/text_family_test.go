package dslsurface

import (
	"strings"
	"testing"
)

// The text family: equality of two texts (single record and every row), the
// existential dual (some row differs), and "some row holds the text of length
// zero". The expectations are written from that meaning. A row nobody read or
// a row that holds no value cannot be compared, and the empty relation holds
// for every and refutes some.
const textFamilySource = `namespace demo
data Item
  attribute left std.text
  attribute right std.text
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.same_as
  takes value: text
  takes other: text
implement demo.same_as use tei.text.same-as
operator demo.every_same_as
  takes value: text of each row
  takes other: text of each row
implement demo.every_same_as use tei.text.every-same-as
operator demo.some_different
  takes value: text of each row
  takes other: text of each row
  confirms on some rows
implement demo.some_different use tei.text.some-different-from
operator demo.some_empty
  takes value: text of each row
  confirms on some rows
implement demo.some_empty use tei.text.some-empty
rule demo.item.left_same_as_right
  demo.item.left is demo.same_as other: demo.item.right
rule demo.item.rows_same
  demo.item.left is demo.every_same_as other: demo.item.right per demo.order.items
rule demo.item.some_row_differs
  demo.item.left is demo.some_different other: demo.item.right per demo.order.items
rule demo.item.some_empty_row
  demo.item.left is demo.some_empty per demo.order.items
`

func textRows(pairs [][2]string) []Row {
	rows := make([]Row, 0, len(pairs))
	for _, p := range pairs {
		rows = append(rows, Row{
			"demo.item.left":  {Kind: ValueText, Text: p[0]},
			"demo.item.right": {Kind: ValueText, Text: p[1]},
		})
	}
	return rows
}

func TestTextSameAsDecidesTwoTexts(t *testing.T) {
	w, err := lowerSource(t, textFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	decide := func(pairs [][2]string) Decision {
		got, err := w.Decide("demo.item.left_same_as_right", Rows{"demo.item": RowSet{Rows: textRows(pairs), Coverage: CoverageComplete}})
		if err != nil {
			t.Fatalf("decide: %v", err)
		}
		return got
	}
	if got := decide([][2]string{{"A", "A"}}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("equal: %+v", got)
	}
	if got := decide([][2]string{{"A", "B"}}); got.State != StateNotSatisfied || got.Reason != "counterexample-at-row-1" {
		t.Fatalf("different: %+v", got)
	}
	// The empty text is a text; two empty texts are the same text.
	if got := decide([][2]string{{"", ""}}); got.State != StateSatisfied {
		t.Fatalf("two empty texts: %+v", got)
	}
}

func TestTextEverySameAsAndSomeDifferent(t *testing.T) {
	w, err := lowerSource(t, textFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	decide := func(ruleID string, pairs [][2]string) Decision {
		got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: textRows(pairs), Coverage: CoverageComplete}})
		if err != nil {
			t.Fatalf("decide %s: %v", ruleID, err)
		}
		return got
	}
	allSame := [][2]string{{"A", "A"}, {"B", "B"}}
	oneDiffers := [][2]string{{"A", "A"}, {"B", "C"}}

	if got := decide("demo.item.rows_same", allSame); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("every-same-as all same: %+v", got)
	}
	if got := decide("demo.item.rows_same", oneDiffers); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("every-same-as differs: %+v", got)
	}
	if got := decide("demo.item.some_row_differs", oneDiffers); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some-different witness: %+v", got)
	}
	if got := decide("demo.item.some_row_differs", allSame); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("some-different no witness: %+v", got)
	}
}

func TestTextSomeEmptyAndUnread(t *testing.T) {
	w, err := lowerSource(t, textFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	emptyRows := []Row{
		{"demo.item.left": {Kind: ValueText, Text: "A"}},
		{"demo.item.left": {Kind: ValueText, Text: ""}},
	}
	got, err := w.Decide("demo.item.some_empty_row", Rows{"demo.item": RowSet{Rows: emptyRows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some-empty witness: %+v", got)
	}
	noEmpty := []Row{
		{"demo.item.left": {Kind: ValueText, Text: "A"}},
		{"demo.item.left": {Kind: ValueText, Text: "B"}},
	}
	got, err = w.Decide("demo.item.some_empty_row", Rows{"demo.item": RowSet{Rows: noEmpty, Coverage: CoverageComplete}})
	if err != nil || got.State != StateNotSatisfied {
		t.Fatalf("some-empty no witness: %+v %v", got, err)
	}
	unread := []Row{
		{"demo.item.left": {Kind: ValueUnread}},
		{"demo.item.left": {Kind: ValueText, Text: "A"}},
	}
	got, err = w.Decide("demo.item.some_empty_row", Rows{"demo.item": RowSet{Rows: unread, Coverage: CoverageComplete}})
	if err != nil || got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("some-empty unread: %+v %v", got, err)
	}
}
