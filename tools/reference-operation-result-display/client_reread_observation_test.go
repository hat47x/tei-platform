package operationresultdisplay

import "testing"

// A client re-read is an observation beside the operation's write result, not
// a second write result. The confirmed write stays applied-confirmed in every
// case, and no view makes the same operation eligible for an automatic resend.
func TestClientRereadObservationChangesDisplayWithoutChangingTheConfirmedWrite(t *testing.T) {
	write := fixtureOutcome(t, "confirmed.json")
	views := map[string]View{
		"not attempted": mustClassify(t, Evidence{Outcome: write}),
		"failed": mustClassify(t, Evidence{
			Outcome: write,
			Reread:  ReadOutcome{Attempted: true, Failed: true},
		}),
		"succeeded": mustClassify(t, Evidence{
			Outcome: write,
			Reread:  ReadOutcome{Attempted: true, Failed: false},
		}),
	}
	for name, view := range views {
		if view.Write != WriteAppliedConfirmed {
			t.Fatalf("%s: write=%q, want the confirmed write unchanged", name, view.Write)
		}
		if view.ResendAllowed || view.Resend != ResendNever {
			t.Fatalf("%s: resend=%q allowed=%t, want no resend", name, view.Resend, view.ResendAllowed)
		}
	}

	notAttempted := views["not attempted"]
	failed := views["failed"]
	succeeded := views["succeeded"]

	if notAttempted.Category != CategoryConfirmed || notAttempted.Action != ActionNone ||
		notAttempted.RereadRequired || notAttempted.RereadFailed {
		t.Fatalf("confirmed before any read: %+v", notAttempted)
	}
	if succeeded != notAttempted {
		t.Fatalf("a successful read left the confirmed display changed:\n success=%+v\n   none=%+v", succeeded, notAttempted)
	}
	if failed.Category != CategoryConfirmedRereadFailed || failed.Action != ActionRereadList ||
		!failed.RereadRequired || !failed.RereadFailed {
		t.Fatalf("confirmed with a failed client read: %+v", failed)
	}
	if failed.Display == succeeded.Display || failed.NextAction == succeeded.NextAction {
		t.Fatalf("a failed client read did not change the confirmed display: %+v", failed)
	}
}

// An unknown write result is not promoted by either a successful or a failed
// client read. The read failure is recorded as a separate display fact, and
// an unknown result with no usable lookup entry still forbids resend.
func TestClientRereadDoesNotPromoteUnknownOrAllowResend(t *testing.T) {
	write := fixtureOutcome(t, "outcome-unknown.json")
	reads := map[string]struct {
		read         ReadOutcome
		rereadFailed bool
	}{
		"not attempted": {read: ReadOutcome{}},
		"failed":        {read: ReadOutcome{Attempted: true, Failed: true}, rereadFailed: true},
		"succeeded":     {read: ReadOutcome{Attempted: true, Failed: false}},
	}
	for name, tc := range reads {
		view := mustClassify(t, Evidence{Outcome: write, Reread: tc.read})
		if view.Category != CategoryOutcomeUnknown || view.Write != WriteUnknown ||
			view.RereadFailed != tc.rereadFailed {
			t.Fatalf("%s: %+v, want outcome-unknown unchanged and rereadFailed=%t", name, view, tc.rereadFailed)
		}
		if view.ResendAllowed || view.Resend != ResendNever || !view.LookupUnavailable {
			t.Fatalf("%s: resend=%q allowed=%t lookupUnavailable=%t, want no resend and lookup unavailable", name, view.Resend, view.ResendAllowed, view.LookupUnavailable)
		}
	}
}
