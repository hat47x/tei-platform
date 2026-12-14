package dslsurface

import (
	"strings"
	"testing"
)

// The two absent policies the reference used to leave undecided: `open` for a
// day bound and `false` for a truth. Both follow the product: an open lower
// bound opens at the earliest day and an open upper bound at the latest, so the
// absent bound constrains nothing; `false` is the truth. Without the mapping the
// same absent cell stays undecided.
const openFalseSource = `namespace demo
data D
  attribute shipped std.date
  attribute deadline std.date
  attribute cutoff std.date
  attribute flag std.boolean

data Order
  attribute order_id std.integer
  relation rows to demo.d many

operator demo.not_before_open
  takes value: date
  takes deadline: date absent as open
implement demo.not_before_open use tei.day.not-before
operator demo.not_after_open
  takes value: date
  takes cutoff: date absent as open
implement demo.not_after_open use tei.day.not-after
operator demo.some_before_open
  takes value: date of each row
  takes deadline: date absent as open
  confirms on some rows
implement demo.some_before_open use tei.day.some-before
operator demo.is_false_absent_false
  takes value: truth absent as false
implement demo.is_false_absent_false use tei.truth.is-false
operator demo.every_false_absent_false
  takes value: truth of each row absent as false
  refutes on some rows
implement demo.every_false_absent_false use tei.truth.every-is-false
rule demo.d.shipped_not_before
  demo.d.shipped is demo.not_before_open deadline: demo.d.deadline
rule demo.d.shipped_not_after
  demo.d.shipped is demo.not_after_open cutoff: demo.d.cutoff
rule demo.d.some_shipped_before
  demo.d.shipped is demo.some_before_open deadline: demo.d.deadline or open per demo.order.rows
rule demo.d.flag_false
  demo.d.flag is demo.is_false_absent_false
rule demo.d.flag_all_false
  demo.d.flag is demo.every_false_absent_false per demo.order.rows
`

func decideOpenPolicy(t *testing.T, ruleID string, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, openFalseSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.d": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestOpenDayBoundsConstrainNothing(t *testing.T) {
	row := Row{
		"demo.d.shipped":  {Kind: ValueText, Text: "2026-04-01"},
		"demo.d.deadline": {Kind: ValueAbsent},
		"demo.d.cutoff":   {Kind: ValueAbsent},
	}
	if got := decideOpenPolicy(t, "demo.d.shipped_not_before", []Row{row}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("open lower bound: %+v", got)
	}
	if got := decideOpenPolicy(t, "demo.d.shipped_not_after", []Row{row}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("open upper bound: %+v", got)
	}
	// An open deadline at the earliest day leaves no row before it: "some row
	// is before the deadline" is refuted, not held.
	if got := decideOpenPolicy(t, "demo.d.some_shipped_before", []Row{row}); got.State != StateNotSatisfied {
		t.Fatalf("some row before an open deadline: %+v", got)
	}
}

func TestAbsentFalseTruth(t *testing.T) {
	if got := decideOpenPolicy(t, "demo.d.flag_false", []Row{{"demo.d.flag": {Kind: ValueAbsent}}}); got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("absent read as false: %+v", got)
	}
	if got := decideOpenPolicy(t, "demo.d.flag_all_false", []Row{
		{"demo.d.flag": {Kind: ValueAbsent}},
		{"demo.d.flag": {Kind: ValueTruth, Truth: false}},
	}); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("every absent read as false: %+v", got)
	}
}

// The same sources without the mapping keep the absence undecided; the mapping
// is what makes the reading explicit.
func TestMissingAbsentPolicyStaysUndecided(t *testing.T) {
	const noMapping = `namespace demo
data D
  attribute shipped std.date
  attribute deadline std.date
operator demo.not_before_plain
  takes value: date
  takes deadline: date
implement demo.not_before_plain use tei.day.not-before
rule demo.d.shipped_not_before
  demo.d.shipped is demo.not_before_plain deadline: demo.d.deadline
`
	w, err := lowerSource(t, noMapping)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide("demo.d.shipped_not_before", Rows{"demo.d": RowSet{Rows: []Row{{
		"demo.d.shipped":  {Kind: ValueText, Text: "2026-04-01"},
		"demo.d.deadline": {Kind: ValueAbsent},
	}}, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-absent-at-row-1") {
		t.Fatalf("unmapped absence: %+v", got)
	}
}

// The existing zero/empty mappings keep working through the new signature.
func TestNumberZeroMappingStillHolds(t *testing.T) {
	const src = `namespace demo
data D
  attribute amount std.decimal
  attribute limit std.decimal
operator demo.at_most_zero
  takes value: number absent as zero
  takes limit: number
implement demo.at_most_zero use tei.number.at-most
rule demo.d.amount_at_most
  demo.d.amount is demo.at_most_zero limit: demo.d.limit
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide("demo.d.amount_at_most", Rows{"demo.d": RowSet{Rows: []Row{{
		"demo.d.amount": {Kind: ValueAbsent},
		"demo.d.limit":  {Kind: ValueNumber, Number: 5},
	}}, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied {
		t.Fatalf("zero mapping: %+v", got)
	}
}
