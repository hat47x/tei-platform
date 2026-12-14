package statemachine

import "testing"

// Declared machine (hand-computed walk source):
//
//	states: draft, submitted, approved
//	events: submit, approve, reject
//	transitions:
//	  submit  draft→submitted
//	  approve submitted→approved
//	  reject  submitted→draft
//	initial: draft
func testMachine() Machine {
	return Machine{
		States: []string{"draft", "submitted", "approved"},
		Events: []string{"submit", "approve", "reject"},
		Transitions: []Transition{
			{Event: "submit", From: "draft", To: "submitted"},
			{Event: "approve", From: "submitted", To: "approved"},
			{Event: "reject", From: "submitted", To: "draft"},
		},
		Initial: "draft",
	}
}

// Hand-computed: submit(draft→submitted), approve(submitted→approved).
func TestTheDeclaredWalkIsAccepted(t *testing.T) {
	walk := WalkEvents(testMachine(), []string{"submit", "approve"})
	if walk.Refused != 0 {
		t.Fatalf("refused = %d, want 0; refusals = %+v", walk.Refused, walk.Refusals)
	}
	if walk.Accepted != 2 {
		t.Fatalf("accepted = %d, want 2", walk.Accepted)
	}
	if walk.Final != "approved" {
		t.Fatalf("final = %q, want approved", walk.Final)
	}
	if len(walk.Steps) != 2 {
		t.Fatalf("steps = %d, want 2", len(walk.Steps))
	}
	if walk.Steps[0].From != "draft" || walk.Steps[0].To != "submitted" {
		t.Fatalf("step 0 = %q→%q, want draft→submitted", walk.Steps[0].From, walk.Steps[0].To)
	}
	if walk.Steps[1].From != "submitted" || walk.Steps[1].To != "approved" {
		t.Fatalf("step 1 = %q→%q, want submitted→approved", walk.Steps[1].From, walk.Steps[1].To)
	}
}

// Hand-computed: approve is not declared in draft, so it is refused without
// moving the state; the later submit still works from draft.
func TestUndeclaredTransitionDoesNotMoveTheState(t *testing.T) {
	walk := WalkEvents(testMachine(), []string{"approve", "submit"})
	if walk.Refused != 1 {
		t.Fatalf("refused = %d, want 1", walk.Refused)
	}
	if walk.Refusals[0].Index != 0 {
		t.Fatalf("refusal index = %d, want 0", walk.Refusals[0].Index)
	}
	if walk.Refusals[0].Code != RefusalUndeclaredTransition {
		t.Fatalf("code = %q, want %q", walk.Refusals[0].Code, RefusalUndeclaredTransition)
	}
	if walk.Final != "submitted" {
		t.Fatalf("final = %q, want submitted (the refused event did not move the state)", walk.Final)
	}
	if walk.Accepted != 1 {
		t.Fatalf("accepted = %d, want 1", walk.Accepted)
	}
}

// Hand-computed: "cancel" is not a declared event at all.
func TestUnknownEventIsRefusedNotRouted(t *testing.T) {
	walk := WalkEvents(testMachine(), []string{"cancel"})
	if walk.Refused != 1 {
		t.Fatalf("refused = %d, want 1", walk.Refused)
	}
	if walk.Refusals[0].Code != RefusalUnknownEvent {
		t.Fatalf("code = %q, want %q", walk.Refusals[0].Code, RefusalUnknownEvent)
	}
	if walk.Final != "draft" {
		t.Fatalf("final = %q, want draft (the walk did not move)", walk.Final)
	}
}

// Hand-computed: reject returns to draft; submit again works. A loop closes.
func TestARejectLoopReturnsToDraft(t *testing.T) {
	walk := WalkEvents(testMachine(), []string{"submit", "reject", "submit"})
	if walk.Refused != 0 {
		t.Fatalf("refused = %d, want 0", walk.Refused)
	}
	if walk.Final != "submitted" {
		t.Fatalf("final = %q, want submitted", walk.Final)
	}
	if walk.Accepted != 3 {
		t.Fatalf("accepted = %d, want 3", walk.Accepted)
	}
}

// A walk with mixed refusals reports each with its own position, so the
// caller sees every problem in one pass.
func TestMixedRefusalsReportEachPosition(t *testing.T) {
	walk := WalkEvents(testMachine(), []string{"approve", "cancel", "submit"})
	if walk.Refused != 2 {
		t.Fatalf("refused = %d, want 2", walk.Refused)
	}
	if walk.Refusals[0].Index != 0 || walk.Refusals[1].Index != 1 {
		t.Fatalf("refusal indices = %d, %d; want 0, 1", walk.Refusals[0].Index, walk.Refusals[1].Index)
	}
	if walk.Refusals[0].Code != RefusalUndeclaredTransition || walk.Refusals[1].Code != RefusalUnknownEvent {
		t.Fatalf("codes = %q, %q", walk.Refusals[0].Code, walk.Refusals[1].Code)
	}
	if walk.Accepted != 1 || walk.Final != "submitted" {
		t.Fatalf("accepted = %d final = %q, want 1 and submitted", walk.Accepted, walk.Final)
	}
}
