package dslsurface

import (
	"strings"
	"testing"
)

// tei.presence.is-absent / is-present ask whether a record holds a value.
// The three states stay distinct: a value is present, an absent cell is the
// reading "holds no value", and a column nobody read is undecided. The
// expectations are written from that meaning, not read back.
const presenceSource = `namespace demo
data Item
  attribute note std.text
operator demo.is_absent
  takes value: presence
implement demo.is_absent use tei.presence.is-absent
operator demo.is_present
  takes value: presence
implement demo.is_present use tei.presence.is-present
rule demo.item.note_absent:
  demo.item.note is demo.is_absent
rule demo.item.note_present:
  demo.item.note is demo.is_present
`

func decidePresenceRule(t *testing.T, ruleID string, rows []Row) Decision {
	t.Helper()
	w, err := lowerSource(t, presenceSource)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	got, err := w.Decide(ruleID, Rows{"demo.item": RowSet{Rows: rows, Coverage: CoverageComplete}})
	if err != nil {
		t.Fatalf("decide %s: %v", ruleID, err)
	}
	return got
}

func TestPresenceIsAbsentDecidesThreeStates(t *testing.T) {
	// A value: absent is false, present is true.
	got := decidePresenceRule(t, "demo.item.note_absent", []Row{
		{"demo.item.note": {Kind: ValueText, Text: "note"}},
	})
	if got.State != StateNotSatisfied || got.Reason != "counterexample-at-row-1" {
		t.Fatalf("value row: %+v", got)
	}
	got = decidePresenceRule(t, "demo.item.note_present", []Row{
		{"demo.item.note": {Kind: ValueText, Text: "note"}},
	})
	if got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("value row present: %+v", got)
	}

	// An absent cell is a reading: it holds no value.
	got = decidePresenceRule(t, "demo.item.note_absent", []Row{
		{"demo.item.note": {Kind: ValueAbsent}},
	})
	if got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("absent row: %+v", got)
	}
	got = decidePresenceRule(t, "demo.item.note_present", []Row{
		{"demo.item.note": {Kind: ValueAbsent}},
	})
	if got.State != StateNotSatisfied {
		t.Fatalf("absent row present: %+v", got)
	}

	// A column nobody read is not a reading: undecided.
	got = decidePresenceRule(t, "demo.item.note_absent", []Row{
		{"demo.item.note": {Kind: ValueUnread}},
	})
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("unread row: %+v", got)
	}
	got = decidePresenceRule(t, "demo.item.note_absent", []Row{{}})
	if got.State != StateUndecided || !strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("missing cell: %+v", got)
	}
}
