package operationresultdisplay

import (
	"strings"
	"testing"
)

// The fields are the ones in the Host's DeclaredUpdateAnswer and the generated
// operationAnswer. These are synthetic result values at the display boundary;
// no Host or generated app is started by this test.
func TestDeclaredUpdateAnswerMapsAppliedConflictRefusalAndUnknown(t *testing.T) {
	cases := []struct {
		name              string
		status            string
		code              string
		conflict          string
		category          Category
		write             WriteState
		action            ActionKind
		resend            Resend
		lookupUnavailable bool
	}{
		{
			name:     "applied is confirmed",
			status:   "applied",
			category: CategoryConfirmed, write: WriteAppliedConfirmed,
			action: ActionNone, resend: ResendNever,
		},
		{
			name:   "row version conflict is a known conflict",
			status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "row-version",
			category: CategoryKnownConflict, write: WriteNotAppliedConfirmed,
			action: ActionRereadTargetThenNewOperation, resend: ResendAfterReread,
		},
		{
			name:   "expected state conflict is a known conflict",
			status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "expected-state",
			category: CategoryKnownConflict, write: WriteNotAppliedConfirmed,
			action: ActionRereadTargetThenNewOperation, resend: ResendAfterReread,
		},
		{
			name:   "missing target is a known conflict",
			status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "missing",
			category: CategoryKnownConflict, write: WriteNotAppliedConfirmed,
			action: ActionRereadTargetThenNewOperation, resend: ResendAfterReread,
		},
		{
			name:   "an existing conflict code alone is a known conflict",
			status: "rejected", code: "COMMAND_RESOURCE_CONFLICT",
			category: CategoryKnownConflict, write: WriteNotAppliedConfirmed,
			action: ActionRereadTargetThenNewOperation, resend: ResendAfterReread,
		},
		{
			name:   "unresolved transition guard is an unapplied refusal",
			status: "rejected", code: "TRANSITION_GUARD_UNRESOLVED",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "fixed transition target is an unapplied refusal",
			status: "rejected", code: "TRANSITION_TARGET_FIXED",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "out of scope is an unapplied refusal",
			status: "rejected", code: "TARGET_OUT_OF_SCOPE",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "host refused before invocation is an unapplied refusal",
			status: "rejected", code: "HOST_REFUSED",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "missing Host configuration is an unapplied refusal",
			status: "rejected", code: "HOST_NOT_CONFIGURED",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "a stale Workspace revision is a refusal, not a row conflict",
			status: "rejected", code: "STALE_WORKSPACE_REVISION", conflict: "workspace-revision",
			category: CategoryKnownRejection, write: WriteNotAppliedConfirmed,
			action: ActionCheckInput, resend: ResendNever,
		},
		{
			name:   "a rejected execution failure does not establish no write",
			status: "rejected", code: "COMMAND_EXECUTION_FAILED",
			category: CategoryFailed, write: WriteNotEstablished,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a rejected timeout does not establish no write",
			status: "rejected", code: "TIMEOUT",
			category: CategoryFailed, write: WriteNotEstablished,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "an execution failure wins over a conflict value",
			status: "rejected", code: "COMMAND_EXECUTION_FAILED", conflict: "row-version",
			category: CategoryFailed, write: WriteNotEstablished,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a rejected effect-unknown code is unknown",
			status: "rejected", code: "COMMAND_EFFECT_UNKNOWN",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a rejected partial success is unknown",
			status: "rejected", code: "COMMAND_PARTIAL_SUCCESS",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a rejected record failure is unknown",
			status: "rejected", code: "COMMAND_RECORD_FAILED",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a rejected provider partial is unknown",
			status: "rejected", code: "PROVIDER_PARTIAL",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "an effect-unknown code wins over a conflict value",
			status: "rejected", code: "COMMAND_EFFECT_UNKNOWN", conflict: "expected-state",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "an effect-unknown command is unknown",
			status: "unknown", code: "COMMAND_EFFECT_UNKNOWN",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
		{
			name:   "a lost generated response is unknown",
			status: "unknown", code: "HOST_OUTCOME_UNKNOWN",
			category: CategoryOutcomeUnknown, write: WriteUnknown,
			action: ActionLookupUnavailable, resend: ResendNever, lookupUnavailable: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view, err := Classify(DeclaredUpdateAnswerEvidence(tc.status, tc.code, tc.conflict, ReadOutcome{}))
			if err != nil {
				t.Fatal(err)
			}
			if view.Category != tc.category || view.Write != tc.write ||
				view.Action != tc.action || view.Resend != tc.resend ||
				view.ResendAllowed || view.LookupUnavailable != tc.lookupUnavailable {
				t.Fatalf("view=%+v, want category=%s write=%s action=%s resend=%s lookupUnavailable=%t",
					view, tc.category, tc.write, tc.action, tc.resend, tc.lookupUnavailable)
			}
			if tc.lookupUnavailable && !strings.Contains(view.NextAction, "この操作が書いた証拠にはなりません") {
				t.Fatalf("next action=%q, want a reread not treated as proof of this write", view.NextAction)
			}
		})
	}
}

// A client reread is a separate observation. The write result stays what the
// POST answer established; only the display of the reread changes.
func TestDeclaredUpdateAnswerKeepsRereadFailureSeparate(t *testing.T) {
	confirmed, err := Classify(DeclaredUpdateAnswerEvidence("applied", "", "", ReadOutcome{Attempted: true, Failed: true}))
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Category != CategoryConfirmedRereadFailed ||
		confirmed.Write != WriteAppliedConfirmed ||
		!confirmed.RereadRequired || !confirmed.RereadFailed ||
		confirmed.Action != ActionRereadList ||
		confirmed.Resend != ResendNever || confirmed.ResendAllowed {
		t.Fatalf("applied + failed reread=%+v, want confirmed-reread-failed with no resend", confirmed)
	}

	for _, read := range []ReadOutcome{
		{Attempted: false, Failed: false},
		{Attempted: true, Failed: false},
	} {
		view, err := Classify(DeclaredUpdateAnswerEvidence("applied", "", "", read))
		if err != nil {
			t.Fatal(err)
		}
		if view.Category != CategoryConfirmed || view.Write != WriteAppliedConfirmed ||
			view.RereadRequired || view.RereadFailed ||
			view.Resend != ResendNever || view.ResendAllowed {
			t.Fatalf("applied + read %+v=%+v, want confirmed write unchanged", read, view)
		}
	}

	unknownFailed, err := Classify(DeclaredUpdateAnswerEvidence("unknown", "HOST_OUTCOME_UNKNOWN", "", ReadOutcome{Attempted: true, Failed: true}))
	if err != nil {
		t.Fatal(err)
	}
	if unknownFailed.Category != CategoryOutcomeUnknown || unknownFailed.Write != WriteUnknown ||
		!unknownFailed.RereadFailed || !unknownFailed.LookupUnavailable ||
		unknownFailed.Resend != ResendNever || unknownFailed.ResendAllowed {
		t.Fatalf("unknown + failed reread=%+v, want unknown unchanged and no resend", unknownFailed)
	}
	unknownRead, err := Classify(DeclaredUpdateAnswerEvidence("unknown", "HOST_OUTCOME_UNKNOWN", "", ReadOutcome{Attempted: true, Failed: false}))
	if err != nil {
		t.Fatal(err)
	}
	if unknownRead.Category != CategoryOutcomeUnknown || unknownRead.Write != WriteUnknown ||
		unknownRead.RereadFailed || unknownRead.Resend != ResendNever || unknownRead.ResendAllowed {
		t.Fatalf("unknown + successful reread=%+v, want unknown unchanged and no resend", unknownRead)
	}
}

// Unknown statuses and contradictory applied answers must not become a
// confirmed write or offer a resend.
func TestDeclaredUpdateAnswerAdapterFailsSafeOnUnrecognizedAnswers(t *testing.T) {
	for _, tc := range []struct{ status, code, conflict string }{
		{"", "", ""},
		{"something-new", "", ""},
		{"rejected", "", ""},
		{"applied", "COMMAND_EFFECT_UNKNOWN", ""},
		{"applied", "", "row-version"},
	} {
		view, err := Classify(DeclaredUpdateAnswerEvidence(tc.status, tc.code, tc.conflict, ReadOutcome{}))
		if err != nil {
			t.Fatal(err)
		}
		if view.Write == WriteAppliedConfirmed || view.ResendAllowed || view.Resend != ResendNever {
			t.Fatalf("answer status=%q code=%q conflict=%q became %+v", tc.status, tc.code, tc.conflict, view)
		}
		if (tc.status == "" || tc.status == "something-new") &&
			(view.Category != CategoryOutcomeUnknown || view.Write != WriteUnknown) {
			t.Fatalf("unrecognized status=%q became %+v, want unknown", tc.status, view)
		}
	}
}
