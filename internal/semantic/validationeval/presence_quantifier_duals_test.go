package validationeval_test

import (
	"testing"

	"tei/internal/semantic/validationeval"
)

// The four quantifiers over a relation's rows are four different questions, and
// the three-valued answers keep them apart (decision section 17.7):
//
//	every-present  ∀x. P(x)
//	some-present   ∃x. P(x)
//	every-absent   ∀x.¬P(x)
//	some-absent    ∃x.¬P(x)
//
// `some-absent` is NOT the negation of `some-present`. Writing
// TriNot(some-present) and calling it `some-absent` would answer a different
// question, and this test states the case where the two disagree: a relation
// with one row that holds a value and one that holds none. There some-present
// is TriYes (so its negation is TriNo) while some-absent is also TriYes,
// because each has a witness among the same two rows.
//
// The expectations below are written from the four definitions, not read out of
// the implementations.

func shippedPresenceRows(t *testing.T, id string) func(map[string][]validationeval.PresenceReading) (validationeval.Tri, error) {
	t.Helper()
	for _, implementation := range validationeval.BuiltinImplementations() {
		if implementation.ID != id {
			continue
		}
		if implementation.PresenceRows == nil {
			t.Fatalf("%s states no row form", id)
		}
		return implementation.PresenceRows
	}
	t.Fatalf("the shipped implementation %s is missing", id)
	return nil
}

func presenceRows(t *testing.T, id string, states ...validationeval.ValueState) validationeval.Tri {
	t.Helper()
	column := make([]validationeval.PresenceReading, 0, len(states))
	for _, state := range states {
		column = append(column, validationeval.PresenceReading{State: state})
	}
	answer, err := shippedPresenceRows(t, id)(map[string][]validationeval.PresenceReading{"value": column})
	if err != nil {
		t.Fatalf("%s over %v: %v", id, states, err)
	}
	return answer
}

// TestSomeAbsentIsNotTheNegationOfSomePresent states the disagreement on the
// mixed relation, and the agreement on the relations where it happens to hold.
func TestSomeAbsentIsNotTheNegationOfSomePresent(t *testing.T) {
	const present = validationeval.ValuePresent
	const null = validationeval.ValueNull

	// The witness case: one row holds a value, one holds none. Both
	// existential questions have a witness, so both answer TriYes, while the
	// negation of some-present answers TriNo.
	gotPresent := presenceRows(t, "tei.presence.some-present", present, null)
	gotAbsent := presenceRows(t, "tei.presence.some-absent", present, null)
	if gotPresent != validationeval.TriYes || gotAbsent != validationeval.TriYes {
		t.Fatalf("the mixed relation: some-present=%s some-absent=%s, want both yes",
			triWord(gotPresent), triWord(gotAbsent))
	}
	if negated := validationeval.TriNot(gotPresent); negated == gotAbsent {
		t.Fatalf("TriNot(some-present)=%s matched some-absent on the mixed relation; "+
			"the two are different questions and this is the case that tells them apart",
			triWord(negated))
	}

	// Every row holds a value: some-present holds, some-absent does not.
	if got := presenceRows(t, "tei.presence.some-absent", present, present); got != validationeval.TriNo {
		t.Fatalf("every row holding a value: some-absent=%s, want no", triWord(got))
	}
	// No row holds a value: the other way round.
	if got := presenceRows(t, "tei.presence.some-present", null, null); got != validationeval.TriNo {
		t.Fatalf("no row holding a value: some-present=%s, want no", triWord(got))
	}

	// The empty relation answers the opposite of the universal forms, which is
	// what the fold's identity decides.
	if got := presenceRows(t, "tei.presence.some-absent"); got != validationeval.TriNo {
		t.Fatalf("the empty relation: some-absent=%s, want no", triWord(got))
	}
	if got := presenceRows(t, "tei.presence.every-absent"); got != validationeval.TriYes {
		t.Fatalf("the empty relation: every-absent=%s, want yes", triWord(got))
	}
}

// TestAbsenceDualsAreDualsOfEachOther fixes the pair that does negate: on a
// fully read relation, every-absent is the negation of some-present and
// some-absent is the negation of every-present. The empty relation is the
// sharpest instance, because the universal and the existential forms answer
// opposite ways there.
func TestAbsenceDualsAreDualsOfEachOther(t *testing.T) {
	for _, tc := range []struct {
		name   string
		states []validationeval.ValueState
	}{
		{name: "mixed", states: []validationeval.ValueState{validationeval.ValuePresent, validationeval.ValueNull}},
		{name: "all present", states: []validationeval.ValueState{validationeval.ValuePresent, validationeval.ValuePresent}},
		{name: "all null", states: []validationeval.ValueState{validationeval.ValueNull, validationeval.ValueNull}},
		{name: "empty", states: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			somePresent := presenceRows(t, "tei.presence.some-present", tc.states...)
			everyAbsent := presenceRows(t, "tei.presence.every-absent", tc.states...)
			if got := validationeval.TriNot(somePresent); got != everyAbsent {
				t.Fatalf("TriNot(some-present)=%s, every-absent=%s; on a fully read relation they must agree",
					triWord(got), triWord(everyAbsent))
			}

			someAbsent := presenceRows(t, "tei.presence.some-absent", tc.states...)
			everyPresent := presenceRows(t, "tei.presence.every-present", tc.states...)
			if got := validationeval.TriNot(someAbsent); got != everyPresent {
				t.Fatalf("TriNot(some-absent)=%s, every-present=%s; on a fully read relation they must agree",
					triWord(got), triWord(everyPresent))
			}
		})
	}
}
