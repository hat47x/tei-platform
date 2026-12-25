package dslsurface

import (
	"strings"
	"testing"
)

// tei.presence.every-present / every-absent are the row-scoped presence
// predicates. The expectations are written from that meaning: a value row
// answers "holds a value", an absent cell answers "holds none", a column
// nobody read leaves the answer undecided, and the empty relation holds.
const presenceEverySource = `namespace demo
data Item
  attribute note std.text
data Order
  attribute order_id std.identifier
  relation items to demo.item many
operator demo.every_present
  takes value: presence of each row
implement demo.every_present use tei.presence.every-present
operator demo.every_absent
  takes value: presence of each row
implement demo.every_absent use tei.presence.every-absent
rule demo.item.notes_all_present:
  demo.item.note is demo.every_present per demo.order.items
rule demo.item.notes_all_absent:
  demo.item.note is demo.every_absent per demo.order.items
`

func decidePresenceEvery(t *testing.T, ruleID string, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, presenceEverySource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestPresenceEveryDecidesRows(t *testing.T) {
	value := Row{"demo.item.note": {Kind: ValueText, Text: "note"}}
	absent := Row{"demo.item.note": {Kind: ValueAbsent}}
	unread := Row{"demo.item.note": {Kind: ValueUnread}}

	// All rows hold a value: every-present holds, every-absent refutes.
	if got := decidePresenceEvery(t, "demo.item.notes_all_present", []Row{value, value}); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("all values present: %+v", got)
	}
	if got := decidePresenceEvery(t, "demo.item.notes_all_absent", []Row{value, value}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("all values absent: %+v", got)
	}

	// All rows hold none: the two answers swap.
	if got := decidePresenceEvery(t, "demo.item.notes_all_absent", []Row{absent, absent}); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("all absent: %+v", got)
	}
	if got := decidePresenceEvery(t, "demo.item.notes_all_present", []Row{absent, absent}); got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" {
		t.Fatalf("all absent present-rule: %+v", got)
	}

	// A column nobody read leaves the answer undecided with its reason.
	if got := decidePresenceEvery(t, "demo.item.notes_all_present", []Row{value, unread}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-2") {
		t.Fatalf("unread row: %+v", got)
	}
	if got := decidePresenceEvery(t, "demo.item.notes_all_absent", []Row{absent, unread}); got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-2") {
		t.Fatalf("unread row absent: %+v", got)
	}

	// The empty relation holds for both questions (every over no rows).
	if got := decidePresenceEvery(t, "demo.item.notes_all_present", nil); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("empty present: %+v", got)
	}
	if got := decidePresenceEvery(t, "demo.item.notes_all_absent", nil); got.State != StateSatisfied || got.Reason != "rows-hold" {
		t.Fatalf("empty absent: %+v", got)
	}
}
