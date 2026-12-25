package operationresultdisplay_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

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

// TestDSH071255BoundaryProbe is an intentionally failing control for the
// still-unmeasured lookup-response boundaries. It does not change production
// code. Once the producer/caller boundary refuses a lookup denial, a lookup
// conflict, or a receipt for another operation ID, the corresponding failure
// error must disappear without offering a resend. The actual HTTP empty-JSON
// control already passes through #9401's TRANSPORT_ERROR unknown display.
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
