package operationresultdisplay_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/command"
	"tei/internal/failure"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
	ia "tei/reference/interface-adapter"
	ord "tei/tools/reference-operation-result-display"
)

// dsh071255Failure gives the reference adapter's Failure the Error method the
// unified failure.Failure contract requires. This is test-only glue: the
// adapter's Failure has all the other methods but not Error.
type dsh071255Failure struct{ *ia.Failure }

func (e dsh071255Failure) Error() string { return e.Failure.Code + ": " + e.Failure.Message }

var _ failure.Failure = dsh071255Failure{}

type dsh071255Runner struct {
	exec, look effectcommit.Result
	err        error
}

// The #9422 producer fix is not the end of the display boundary. These three
// residuals remain after it: a directly supplied pre-execution sentinel still
// outranks a failed lookup outcome, NotRecorded still advertises EffectKnown,
// and Execute still accepts a receipt carrying a different operation ID.
// Expectations below require an inconclusive write state and no resend.
func TestDSH071520ResidualAfter9422(t *testing.T) {
	ctx := context.Background()
	in := submit.Intent{OperationID: "op-original", Payload: []byte("{}")}

	t.Run("direct ErrIntentRejected plus failed lookup outcome", func(t *testing.T) {
		r := &dsh071255Runner{}
		g := dsh071255Grant()
		c := submit.Caller{
			Runner: r,
			Grants: func(context.Context) (legacyauthorization.AuthorizationGrant, error) { return g, nil },
			Spec:   submit.Spec{Application: "app", Capability: "cap.res", ValidateIntent: func(submit.Intent) error { return errors.New("intent refused") }},
		}
		out, err := c.Lookup(ctx, g, in)
		if err == nil {
			t.Fatal("the invalid lookup intent did not return its validate error")
		}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out, Error: err, OperationID: in.OperationID, FromLookup: true})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("direct ErrIntentRejected lookup outcome=%+v err=%v display=%s write=%s action=%s resend=%s allowed=%t", out, err, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		if (view.Write != ord.WriteUnknown && view.Write != ord.WriteNotEstablished) || view.ResendAllowed {
			t.Errorf("a lookup rejected before the runner was shown as write state %s (resendAllowed=%t); previous attempt remains inconclusive", view.Write, view.ResendAllowed)
		}
	})

	t.Run("direct ErrGrantUnavailable plus failed lookup outcome", func(t *testing.T) {
		out := submit.Outcome{Disposition: submit.Failed, OperationID: in.OperationID}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out, Error: submit.ErrGrantUnavailable, OperationID: in.OperationID, FromLookup: true})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("direct ErrGrantUnavailable lookup display=%s write=%s action=%s resend=%s allowed=%t", view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		if (view.Write != ord.WriteUnknown && view.Write != ord.WriteNotEstablished) || view.ResendAllowed {
			t.Errorf("a lookup blocked by a grant error was shown as write state %s (resendAllowed=%t); previous attempt remains inconclusive", view.Write, view.ResendAllowed)
		}
	})

	t.Run("NotRecorded EffectKnown must not claim effect known", func(t *testing.T) {
		found := false
		for _, meaning := range submit.DispositionMeanings {
			if meaning.Disposition == submit.NotRecorded {
				found = true
				t.Logf("NotRecorded disposition meaning: %+v", meaning)
				if meaning.EffectKnown {
					t.Errorf("NotRecorded has EffectKnown=true; a missing receipt in this database does not establish what happened to the effect")
				}
			}
		}
		if !found {
			t.Fatal("NotRecorded is missing from DispositionMeanings")
		}
		notRecorded := submit.Outcome{Disposition: submit.NotRecorded, OperationID: in.OperationID}
		view, err := ord.Classify(ord.Evidence{Outcome: &notRecorded, OperationID: in.OperationID})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("NotRecorded display=%s write=%s action=%s resend=%s allowed=%t", view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		if view.Write != ord.WriteNotEstablished || view.ResendAllowed {
			t.Errorf("NotRecorded display=%s/%s (resendAllowed=%t); want not-established and no resend", view.Category, view.Write, view.ResendAllowed)
		}
	})

	t.Run("Execute accepts another operation's receipt", func(t *testing.T) {
		r := &dsh071255Runner{exec: effectcommit.Result{Status: effectcommit.StatusCommitted, Receipt: effectcommit.Receipt{OperationID: "op-other"}}}
		out, err := dsh071255Caller(r).Execute(ctx, dsh071255Grant(), in)
		if err != nil {
			t.Fatal(err)
		}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out, OperationID: in.OperationID})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("Execute wrong ID outcome=%+v display=%s write=%s action=%s resend=%s allowed=%t", out, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		if view.Write == ord.WriteAppliedConfirmed || view.Write == ord.WriteNotAppliedConfirmed {
			t.Errorf("an Execute answer for operation %q was displayed as a confirmed write for %q: %+v", out.OperationID, in.OperationID, view)
		}
		if view.ResendAllowed {
			t.Errorf("wrong-ID Execute display allowed a resend")
		}
	})
}

// Ten lookup failures of the same typed-error vocabulary as the write
// boundary. An inquiry error is about the inquiry, not about the earlier
// write: none may say confirmed applied or confirmed not applied, and none may
// offer a resend, whether or not a failed lookup Outcome accompanies it.
func TestDSH071711LookupTypedErrorsNeverSettle(t *testing.T) {
	for _, code := range []string{"COMMAND_UNAUTHORIZED", "COMMAND_BUSINESS_DENIED", "COMMAND_RESOURCE_CONFLICT", "COMMAND_TRANSACTION_BEGIN_FAILED", "TIMEOUT"} {
		for _, withOutcome := range []bool{false, true} {
			name := code + "/error only"
			ev := ord.Evidence{OperationID: "op-1", LookupAvailable: true, FromLookup: true,
				Error: &command.ExecutionError{Code: code, Message: "lookup"}}
			if withOutcome {
				name = code + "/with failed outcome"
				ev.Outcome = &submit.Outcome{Disposition: submit.Failed, OperationID: "op-1"}
			}
			t.Run(name, func(t *testing.T) {
				view, err := ord.Classify(ev)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("typed lookup error %s: display=%s write=%s action=%s resend=%s allowed=%t", name, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
				if view.Write == ord.WriteAppliedConfirmed || view.Write == ord.WriteNotAppliedConfirmed {
					t.Errorf("a typed lookup error settled the earlier attempt: %s/%s", view.Category, view.Write)
				}
				if view.ResendAllowed || view.Resend == ord.ResendNow || view.Action == ord.ActionRetryOperation {
					t.Errorf("a typed lookup error offered a resend: action=%s resend=%s allowed=%t", view.Action, view.Resend, view.ResendAllowed)
				}
			})
		}
	}
}

// FromLookup is false for the ordinary write boundary. Its three pre-execution
// refusals must keep their existing known-rejection signal.
func TestDSH071711ExecutePreRefusalUnchanged(t *testing.T) {
	for _, err := range []error{submit.ErrIntentRejected, submit.ErrInvalidIntent, submit.ErrGrantUnavailable} {
		t.Run(err.Error(), func(t *testing.T) {
			view, cerr := ord.Classify(ord.Evidence{OperationID: "op-1", Error: err})
			if cerr != nil {
				t.Fatal(cerr)
			}
			if view.Write != ord.WriteNotAppliedConfirmed {
				t.Errorf("ordinary execution refuse displayed write=%s, want not-applied-confirmed", view.Write)
			}
		})
	}
}

func (r *dsh071255Runner) Execute(context.Context, effectcommit.Request, legacyauthorization.AuthorizationGrant) (effectcommit.Result, error) {
	return r.exec, r.err
}
func (r *dsh071255Runner) Lookup(context.Context, effectcommit.Request, legacyauthorization.AuthorizationGrant) (effectcommit.Result, error) {
	return r.look, r.err
}

func dsh071255Grant() legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: "subj", Action: "execute", Resource: "cap.res",
		Epochs: &legacyauthorization.AuthorityEpochs{Source: "src", SubjectLink: 1, Membership: 1, Policy: 1},
	}
}

func dsh071255Caller(r submit.Runner) submit.Caller {
	g := dsh071255Grant()
	return submit.Caller{
		Runner: r, Grants: func(context.Context) (legacyauthorization.AuthorizationGrant, error) { return g, nil },
		Spec: submit.Spec{Application: "app", Capability: "cap.res"},
	}
}

// TestDSH071255BoundaryProbe rechecks the controls from the earlier probe after
// #9422's C11 producer fix. Lookup denial, conflict, and another operation ID
// must stay inconclusive without offering a resend. The actual HTTP empty-JSON
// control still passes through #9401's TRANSPORT_ERROR unknown display.
func TestDSH071255BoundaryProbe(t *testing.T) {
	ctx := context.Background()
	in := submit.Intent{OperationID: "op-original", Payload: []byte("{}")}

	t.Run("HTTP empty JSON after send", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
		}))
		defer server.Close()
		result, err := (ia.HTTPAdapter{URL: server.URL, Token: "token", CSRF: "csrf"}).Execute(ctx, ia.Request{
			Application: "app", Capability: "cap.res", Revision: "rev-1",
		})
		if err != nil || result.Failure == nil {
			t.Fatalf("adapter result=%+v err=%v", result, err)
		}
		if result.Failure.Code != "TRANSPORT_ERROR" || !result.Failure.HasEffectUnknown() {
			t.Fatalf("empty 200 from the adapter was not answer-lost: %+v", result.Failure)
		}
		t.Logf("HTTP empty JSON result=%+v err=%v", result, err)
		view, cerr := ord.Classify(ord.Evidence{Error: dsh071255Failure{result.Failure}, OperationID: in.OperationID})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("HTTP empty JSON display=%s write=%s action=%s resend=%s allowed=%t lookupRequired=%t lookupAvailable=%t lookupUnavailable=%t", view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed, view.LookupRequired, view.LookupAvailable, view.LookupUnavailable)
		// The no-entry model must not recommend a lookup it cannot offer.
		if view.Action != ord.ActionLookupUnavailable || view.LookupAvailable || !view.LookupUnavailable || view.ResendAllowed {
			t.Fatalf("display with no usable lookup entry = %+v", view)
		}
	})

	t.Run("lookup denied after unknown", func(t *testing.T) {
		r := &dsh071255Runner{look: effectcommit.Result{Status: effectcommit.StatusDenied}}
		out, err := dsh071255Caller(r).Lookup(ctx, dsh071255Grant(), in)
		if err != nil {
			t.Fatal(err)
		}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("lookup denied outcome=%+v display=%s write=%s action=%s resend=%s allowed=%t", out, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		// After an unknown send, a lookup refusal because current authority is
		// gone says nothing about the earlier write. It must not become a clean
		// rejection or claim that nothing was applied.
		if (view.Write != ord.WriteUnknown && view.Write != ord.WriteNotEstablished) || view.ResendAllowed {
			t.Errorf("lookup denied after unknown became %s/%s (resendAllowed=%t); want an inconclusive write state (unknown or not-established) and no resend", view.Category, view.Write, view.ResendAllowed)
		}
	})

	t.Run("lookup conflict after unknown", func(t *testing.T) {
		r := &dsh071255Runner{look: effectcommit.Result{Status: effectcommit.StatusConflict}}
		out, err := dsh071255Caller(r).Lookup(ctx, dsh071255Grant(), in)
		if err != nil {
			t.Fatal(err)
		}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("lookup conflict outcome=%+v display=%s write=%s action=%s resend=%s allowed=%t", out, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		// A receipt for a different request under the same operation ID does not
		// establish that this attempt wrote nothing. The prior unknown remains.
		if (view.Write != ord.WriteUnknown && view.Write != ord.WriteNotEstablished) || view.ResendAllowed {
			t.Errorf("lookup conflict after unknown became %s/%s (resendAllowed=%t); want an inconclusive write state (unknown or not-established) and no resend", view.Category, view.Write, view.ResendAllowed)
		}
	})

	t.Run("lookup replayed for another operation ID", func(t *testing.T) {
		r := &dsh071255Runner{look: effectcommit.Result{Status: effectcommit.StatusReplayed, Receipt: effectcommit.Receipt{OperationID: "op-other"}}}
		out, err := dsh071255Caller(r).Lookup(ctx, dsh071255Grant(), in)
		if err != nil {
			t.Fatal(err)
		}
		view, cerr := ord.Classify(ord.Evidence{Outcome: &out})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("lookup wrong ID outcome=%+v display=%s write=%s action=%s resend=%s allowed=%t", out, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
		if out.OperationID != in.OperationID {
			t.Errorf("Caller.Lookup adopted receipt operation ID %q for requested %q", out.OperationID, in.OperationID)
		}
		if view.Write == ord.WriteAppliedConfirmed || view.Write == ord.WriteNotAppliedConfirmed {
			t.Errorf("lookup for operation %q was displayed as a confirmed write for %q: %+v", out.OperationID, in.OperationID, view)
		}

		unknownOutcome := submit.Outcome{Disposition: submit.Uncertain, OperationID: in.OperationID}
		unknown, cerr := ord.Classify(ord.Evidence{Outcome: &unknownOutcome, LookupAvailable: true})
		if cerr != nil {
			t.Fatal(cerr)
		}
		screen := ord.NewScreen("A", "D")
		if !screen.Select("A") || !screen.BeginOperation(in.OperationID, "A") || !screen.ReceiveResult(in.OperationID, unknown) {
			t.Fatal("could not start the original operation")
		}
		if !screen.BeginLookup(in.OperationID, "A") {
			t.Fatal("the original operation could not begin lookup")
		}
		if !screen.ReceiveLookupResult(in.OperationID, view) {
			t.Errorf("Screen refused the already failed lookup answer for its own operation %q", in.OperationID)
		}
		if screen.Result == nil || screen.Result.Write == ord.WriteAppliedConfirmed || screen.Result.Write == ord.WriteNotAppliedConfirmed {
			t.Errorf("wrong-ID lookup answer left a confirmed result: %+v", screen.Result)
		}
		if screen.CanResend(in.OperationID) {
			t.Error("wrong-ID lookup result allowed a resend")
		}

		// A stale answer for A must not overwrite D's view. This is the already
		// measured selection rule recombined with the wrong-ID view; keep that
		// safe independent of the category bug above.
		stale := ord.NewScreen("A", "D")
		if !stale.Select("A") || !stale.BeginOperation(in.OperationID, "A") || !stale.ReceiveResult(in.OperationID, unknown) {
			t.Fatal("could not start stale-selection control")
		}
		if !stale.BeginLookup(in.OperationID, "A") || !stale.Select("D") {
			t.Fatal("could not move selection after lookup start")
		}
		if stale.ReceiveLookupResult(in.OperationID, view) || stale.Result != nil || stale.SelectedKey != "D" {
			t.Errorf("stale lookup overwrote the newer selection: key=%q result=%+v", stale.SelectedKey, stale.Result)
		}
		if stale.CanResend(in.OperationID) {
			t.Error("stale wrong-ID lookup result allowed a resend")
		}
	})

	t.Run("lookup denied plus reread failed", func(t *testing.T) {
		r := &dsh071255Runner{look: effectcommit.Result{Status: effectcommit.StatusDenied}}
		out, err := dsh071255Caller(r).Lookup(ctx, dsh071255Grant(), in)
		if err != nil {
			t.Fatal(err)
		}
		view, cerr := ord.Classify(ord.Evidence{
			Outcome: &out,
			Reread:  ord.ReadOutcome{Attempted: true, Failed: true},
		})
		if cerr != nil {
			t.Fatal(cerr)
		}
		t.Logf("lookup denied+reread-failed display=%s write=%s action=%s resend=%s allowed=%t rereadFailed=%t", view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed, view.RereadFailed)
		if (view.Write != ord.WriteUnknown && view.Write != ord.WriteNotEstablished) || view.ResendAllowed {
			t.Errorf("denied lookup plus failed reread became %s/%s (resendAllowed=%t); reread failure must not promote the unknown result", view.Category, view.Write, view.ResendAllowed)
		}
	})
}
