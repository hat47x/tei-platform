package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"
)

// The day family: value before / not-before / not-after a bound, asked of one
// record and of every row, plus "some row is before / after its bound". A day
// is read as YYYY-MM-DD text and compared as the day it states; equality
// refutes the strict "before" and satisfies "not-before" / "not-after".
const dayFamilySource = `namespace demo
data Item
  attribute shipped std.date
  attribute deadline std.date
  attribute cutoff std.date
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.before
  takes value: date
  takes cutoff: date
implement demo.before use tei.day.before
operator demo.not_before
  takes value: date
  takes deadline: date
implement demo.not_before use tei.day.not-before
operator demo.not_after
  takes value: date
  takes cutoff: date
implement demo.not_after use tei.day.not-after
operator demo.every_not_before
  takes value: date of each row
  takes deadline: date
implement demo.every_not_before use tei.day.every-not-before
operator demo.every_not_after
  takes value: date of each row
  takes cutoff: date
implement demo.every_not_after use tei.day.every-not-after
operator demo.some_before
  takes value: date of each row
  takes deadline: date
  confirms on some rows
implement demo.some_before use tei.day.some-before
operator demo.some_after
  takes value: date of each row
  takes cutoff: date
  confirms on some rows
implement demo.some_after use tei.day.some-after
rule demo.item.shipped_before_cutoff:
  demo.item.shipped is demo.before cutoff: demo.item.cutoff
rule demo.item.shipped_not_before_deadline:
  demo.item.shipped is demo.not_before deadline: demo.item.deadline
rule demo.item.shipped_not_after_cutoff:
  demo.item.shipped is demo.not_after cutoff: demo.item.cutoff
rule demo.item.all_shipped_not_before:
  demo.item.shipped is demo.every_not_before deadline: demo.item.deadline per demo.order.items
rule demo.item.all_shipped_not_after:
  demo.item.shipped is demo.every_not_after cutoff: demo.item.cutoff per demo.order.items
rule demo.item.some_shipped_before:
  demo.item.shipped is demo.some_before deadline: demo.item.deadline per demo.order.items
rule demo.item.some_shipped_after:
  demo.item.shipped is demo.some_after cutoff: demo.item.cutoff per demo.order.items
`

func dayRows(shipped, bound []string, boundAttr string) []Row {
	rows := make([]Row, 0, len(shipped))
	for i := range shipped {
		rows = append(rows, Row{
			"demo.item.shipped":      {Kind: ValueText, Text: shipped[i]},
			"demo.item." + boundAttr: {Kind: ValueText, Text: bound[i]},
		})
	}
	return rows
}

func decideDayRule(t *testing.T, ruleID, boundAttr string, shipped, bound []string) Decision {
	t.Helper()
	w, err := lowerSource(t, dayFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: dayRows(shipped, bound, boundAttr), Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestDayBeforeIsStrict(t *testing.T) {
	if got := decideDayRule(t, "demo.item.shipped_before_cutoff", "cutoff",
		[]string{"2026-03-31"}, []string{"2026-04-01"}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("before: %+v", got)
	}
	if got := decideDayRule(t, "demo.item.shipped_before_cutoff", "cutoff",
		[]string{"2026-04-01"}, []string{"2026-04-01"}); got.State != StateNotSatisfied {
		t.Fatalf("equal day refutes before: %+v", got)
	}
	if got := decideDayRule(t, "demo.item.shipped_before_cutoff", "cutoff",
		[]string{"2026-04-02"}, []string{"2026-04-01"}); got.State != StateNotSatisfied {
		t.Fatalf("after refutes before: %+v", got)
	}
}

func TestDayNotBeforeAndNotAfterIncludeEquality(t *testing.T) {
	if got := decideDayRule(t, "demo.item.shipped_not_before_deadline", "deadline",
		[]string{"2026-04-01"}, []string{"2026-04-01"}); got.State != StateSatisfied {
		t.Fatalf("equal day satisfies not-before: %+v", got)
	}
	if got := decideDayRule(t, "demo.item.shipped_not_before_deadline", "deadline",
		[]string{"2026-03-31"}, []string{"2026-04-01"}); got.State != StateNotSatisfied {
		t.Fatalf("earlier day refutes not-before: %+v", got)
	}
	if got := decideDayRule(t, "demo.item.shipped_not_after_cutoff", "cutoff",
		[]string{"2026-04-01"}, []string{"2026-04-01"}); got.State != StateSatisfied {
		t.Fatalf("equal day satisfies not-after: %+v", got)
	}
	if got := decideDayRule(t, "demo.item.shipped_not_after_cutoff", "cutoff",
		[]string{"2026-04-02"}, []string{"2026-04-01"}); got.State != StateNotSatisfied {
		t.Fatalf("later day refutes not-after: %+v", got)
	}
}

func TestDayRowFormsAndUnread(t *testing.T) {
	// every-not-before: one earlier day refutes the universal.
	if got := decideDayRule(t, "demo.item.all_shipped_not_before", "deadline",
		[]string{"2026-04-02", "2026-03-31"}, []string{"2026-04-01", "2026-04-01"}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("every-not-before refuted: %+v", got)
	}
	// some-after: a later day is the witness.
	if got := decideDayRule(t, "demo.item.some_shipped_after", "cutoff",
		[]string{"2026-03-31", "2026-04-02"}, []string{"2026-04-01", "2026-04-01"}); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some-after witness: %+v", got)
	}
	// some-before with no witness on complete rows is refuted.
	if got := decideDayRule(t, "demo.item.some_shipped_before", "deadline",
		[]string{"2026-04-02", "2026-04-03"}, []string{"2026-04-01", "2026-04-01"}); got.State != StateNotSatisfied {
		t.Fatalf("some-before no witness: %+v", got)
	}

	// An unread day cannot witness or refute.
	w, err := lowerSource(t, dayFamilySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.shipped": {Kind: ValueUnread}, "demo.item.cutoff": {Kind: ValueText, Text: "2026-04-01"}},
		{"demo.item.shipped": {Kind: ValueText, Text: "2026-04-02"}, "demo.item.cutoff": {Kind: ValueText, Text: "2026-04-01"}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("demo.item.all_shipped_not_after", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread day: %+v", got)
	}

	// A non-day text is a type error, not a string comparison.
	bad := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.shipped": {Kind: ValueText, Text: "2026-13-01"}, "demo.item.cutoff": {Kind: ValueText, Text: "2026-04-01"}},
	}, Coverage: CoverageComplete}}
	_, decideErr := w.Decide("demo.item.all_shipped_not_after", bad)
	ds, ok := decideErr.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TYPE" {
		t.Fatalf("malformed day err = %v", decideErr)
	}
}

// The day family is also checked from checked-in fixtures with a hand-written
// expected file, so the answers live in data rather than only in this test body.
func TestDaysFromFixtures(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "days.demo.dsl"),
		"rows.days.json",
		filepath.Join("fixtures", "expected.days.json"))
}
