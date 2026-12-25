package dslsurface

import (
	"strings"
	"testing"
)

// The existential duals of presence and truth: "some row holds a value / holds
// none", "some row's truth is true / false". The expectations are written from
// that meaning: a witness settles the answer, an unread row cannot witness, and
// the empty relation refutes "some row".
const someDualsSource = `namespace demo
data Item
  attribute note std.text
  attribute flag std.boolean
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.some_present
  takes value: presence of each row
  confirms on some rows
implement demo.some_present use tei.presence.some-present
operator demo.some_absent
  takes value: presence of each row
  confirms on some rows
implement demo.some_absent use tei.presence.some-absent
operator demo.some_true
  takes value: truth of each row
  confirms on some rows
implement demo.some_true use tei.truth.some-is-true
operator demo.some_false
  takes value: truth of each row
  confirms on some rows
implement demo.some_false use tei.truth.some-is-false
rule demo.item.some_note_present:
  demo.item.note is demo.some_present per demo.order.items
rule demo.item.some_note_absent:
  demo.item.note is demo.some_absent per demo.order.items
rule demo.item.some_flag_true:
  demo.item.flag is demo.some_true per demo.order.items
rule demo.item.some_flag_false:
  demo.item.flag is demo.some_false per demo.order.items
`

func decideSomeDual(t *testing.T, ruleID string, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, someDualsSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestPresenceSomePresentAndAbsent(t *testing.T) {
	value := Row{"demo.item.note": {Kind: ValueText, Text: "note"}}
	absent := Row{"demo.item.note": {Kind: ValueAbsent}}
	unread := Row{"demo.item.note": {Kind: ValueUnread}}

	if got := decideSomeDual(t, "demo.item.some_note_present", []Row{absent, value}); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some present witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_note_present", []Row{absent, absent}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("some present no witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_note_absent", []Row{value, absent}); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some absent witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_note_absent", []Row{value, value}); got.State != StateNotSatisfied {
		t.Fatalf("some absent no witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_note_present", []Row{unread, absent}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread cannot witness: %+v", got)
	}
	// The empty relation refutes "some row".
	if got := decideSomeDual(t, "demo.item.some_note_present", nil); got.State != StateNotSatisfied {
		t.Fatalf("empty some present: %+v", got)
	}
}

func TestTruthSomeIsTrueAndFalse(t *testing.T) {
	tr := Row{"demo.item.flag": {Kind: ValueTruth, Truth: true}}
	fa := Row{"demo.item.flag": {Kind: ValueTruth, Truth: false}}
	unread := Row{"demo.item.flag": {Kind: ValueUnread}}

	if got := decideSomeDual(t, "demo.item.some_flag_true", []Row{fa, tr}); got.State != StateSatisfied || got.Reason != "witness-in-rows" {
		t.Fatalf("some true witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_flag_true", []Row{fa, fa}); got.State != StateNotSatisfied {
		t.Fatalf("some true no witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_flag_false", []Row{tr, fa}); got.State != StateSatisfied {
		t.Fatalf("some false witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_flag_false", []Row{tr, tr}); got.State != StateNotSatisfied {
		t.Fatalf("some false no witness: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_flag_true", []Row{unread, fa}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread truth: %+v", got)
	}
	if got := decideSomeDual(t, "demo.item.some_flag_true", nil); got.State != StateNotSatisfied {
		t.Fatalf("empty some true: %+v", got)
	}
}
