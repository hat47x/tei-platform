package operationresultdisplay_test

// Review only (not for merge). The real effectcommit.Runner writes the row, the
// commit's answer is lost, and the operation is then looked up.

import (
	"context"
	"errors"
	"testing"

	"tei/internal/command"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
	ord "tei/tools/reference-operation-result-display"
)

type review03Store struct {
	allowed  map[string]bool
	version  uint64
	receipts map[string]effectcommit.Receipt
	lose     string // "after": applied, answer lost; "before": not applied, answer lost
}

func (s *review03Store) Begin(context.Context) (effectcommit.Transaction, error) {
	return &review03Tx{s: s, version: s.version}, nil
}

type review03Tx struct {
	s       *review03Store
	version uint64
	saved   *effectcommit.Receipt
}

func (t *review03Tx) CheckAuthority(_ context.Context, scope effectcommit.Scope, _ legacyauthorization.AuthorityEpochs) (bool, error) {
	return t.s.allowed[scope.Subject], nil
}
func (t *review03Tx) FindReceipt(_ context.Context, id string) (effectcommit.Receipt, bool, error) {
	r, ok := t.s.receipts[id]
	return r, ok, nil
}
func (t *review03Tx) WriteResource(_ context.Context, r effectcommit.Request) (uint64, error) {
	if r.ExpectedVersion != t.version {
		return 0, effectcommit.ErrResourceConflict
	}
	t.version++
	return t.version, nil
}
func (t *review03Tx) SaveReceipt(_ context.Context, r effectcommit.Receipt) error {
	t.saved = &r
	return nil
}
func (t *review03Tx) Commit(context.Context) error {
	if t.saved == nil {
		return nil
	}
	if t.s.lose != "before" {
		t.s.version, t.s.receipts[t.saved.OperationID] = t.version, *t.saved
	}
	if t.s.lose != "" {
		return errors.New("the commit's answer was lost")
	}
	return nil
}
func (t *review03Tx) Rollback() error { return nil }

type review03OtherID struct{ effectcommit.Runner }

func (r review03OtherID) Lookup(context.Context, effectcommit.Request, legacyauthorization.AuthorizationGrant) (effectcommit.Result, error) {
	return effectcommit.Result{Status: effectcommit.StatusReplayed, Receipt: effectcommit.Receipt{OperationID: "op-2"}}, nil
}

func TestReview03GLookupWithItsContext(t *testing.T) {
	ctx := context.Background()
	grantOf := func(subject string) legacyauthorization.AuthorizationGrant {
		return legacyauthorization.AuthorizationGrant{SubjectID: subject, Action: "execute", Resource: "order/1",
			Epochs: &legacyauthorization.AuthorityEpochs{Source: "src", SubjectLink: 1, Membership: 1, Policy: 1}}
	}
	type world struct {
		store  *review03Store
		caller submit.Caller
		grant  legacyauthorization.AuthorizationGrant
		intent submit.Intent
	}
	for _, c := range []struct {
		name, lose string
		change     func(*world)
		want       ord.WriteState
		reread     bool
	}{
		{name: "same request", lose: "after", want: ord.WriteAppliedConfirmed},
		{name: "authority revoked", lose: "after", change: func(w *world) { w.store.allowed["a"] = false }},
		{name: "authority revoked and the reread failed", lose: "after", change: func(w *world) { w.store.allowed["a"] = false }, reread: true},
		{name: "looked up by another permitted subject", lose: "after", change: func(w *world) { w.grant = grantOf("b") }},
		{name: "looked up with the version read again", lose: "after", change: func(w *world) { w.intent.ExpectedVersion = w.store.version }},
		{name: "the intent check refuses", lose: "after", change: func(w *world) {
			w.caller.Spec.ValidateIntent = func(submit.Intent) error { return errors.New("refused") }
		}},
		{name: "no grant for the lookup", lose: "after", change: func(w *world) {
			w.caller.Grants = func(context.Context) (legacyauthorization.AuthorizationGrant, error) {
				return legacyauthorization.AuthorizationGrant{}, errors.New("directory down")
			}
		}},
		{name: "a runner answers with another operation", lose: "after", change: func(w *world) {
			w.caller.Runner = review03OtherID{w.caller.Runner.(effectcommit.Runner)}
		}},
		{name: "nothing was written", lose: "before", want: ord.WriteNotEstablished},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := &review03Store{allowed: map[string]bool{"a": true, "b": true}, version: 1, receipts: map[string]effectcommit.Receipt{}, lose: c.lose}
			w := &world{store: store, grant: grantOf("a"), intent: submit.Intent{OperationID: "op-1", ExpectedVersion: 1, Payload: []byte(`{"q":1}`)}}
			w.caller = submit.Caller{Runner: effectcommit.Runner{Provider: store}, Spec: submit.Spec{Application: "app", Capability: "cap"},
				Grants: func(context.Context) (legacyauthorization.AuthorizationGrant, error) { return w.grant, nil }}
			sent, err := w.caller.Execute(ctx, w.grant, w.intent)
			if err != nil || sent.Disposition != submit.Uncertain {
				t.Fatalf("the write's answer was not lost: %+v %v", sent, err)
			}
			applied := store.version == 2
			if applied != (c.lose == "after") {
				t.Fatalf("applied=%v", applied)
			}
			store.lose = ""
			if c.change != nil {
				c.change(w)
			}
			ev := ord.Evidence{OperationID: "op-1", LookupAvailable: true, FromLookup: true, Reread: ord.ReadOutcome{Attempted: c.reread, Failed: c.reread}}
			grant, err := w.caller.Grant(ctx)
			var out submit.Outcome
			if err == nil {
				out, err = w.caller.Lookup(ctx, grant, w.intent)
				ev.Outcome = &out
			}
			ev.Error = err
			view, cerr := ord.Classify(ev)
			if cerr != nil {
				t.Fatal(cerr)
			}
			t.Logf("RESULT lookup/%s: applied=%v | outcome=%+v err=%v | display=%s write=%s action=%s resend=%s allowed=%v", c.name, applied, out, err, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
			if c.want != "" && view.Write != c.want {
				t.Errorf("write=%s, want %s", view.Write, c.want)
			}
			if c.want == "" && (view.Write == ord.WriteNotAppliedConfirmed || view.Write == ord.WriteAppliedConfirmed) {
				t.Errorf("the lookup settled nothing, but the display says %s", view.Write)
			}
			if view.ResendAllowed {
				t.Error("a resend is allowed")
			}
		})
	}
}

// A lookup entrance can fail with a typed error of its own. Whatever it says, it
// is about the lookup: it neither proves the first attempt wrote nothing nor
// permits sending the write again.
func TestReview03GTypedLookupErrors(t *testing.T) {
	for _, code := range []string{"COMMAND_UNAUTHORIZED", "COMMAND_BUSINESS_DENIED", "COMMAND_RESOURCE_CONFLICT", "COMMAND_TRANSACTION_BEGIN_FAILED", "TIMEOUT"} {
		for _, withOutcome := range []bool{true, false} {
			name := code + "/error only"
			ev := ord.Evidence{OperationID: "op-1", LookupAvailable: true, FromLookup: true, Error: &command.ExecutionError{Code: code, Message: "lookup"}}
			if withOutcome {
				name = code + "/with a failed outcome"
				ev.Outcome = &submit.Outcome{Disposition: submit.Failed, OperationID: "op-1"}
			}
			t.Run(name, func(t *testing.T) {
				view, err := ord.Classify(ev)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("RESULT typed/%s: display=%s write=%s action=%s resend=%s allowed=%v", name, view.Category, view.Write, view.Action, view.Resend, view.ResendAllowed)
				if view.Write == ord.WriteNotAppliedConfirmed || view.Write == ord.WriteAppliedConfirmed {
					t.Errorf("the display says %s", view.Write)
				}
				if view.ResendAllowed {
					t.Error("a resend is allowed")
				}
			})
		}
	}
}

// The same refusals before a first Execute still mean that nothing was written.
func TestReview03GExecuteRefusalStaysKnown(t *testing.T) {
	for _, err := range []error{submit.ErrIntentRejected, submit.ErrInvalidIntent, submit.ErrGrantUnavailable} {
		view, cerr := ord.Classify(ord.Evidence{OperationID: "op-1", Error: err})
		if cerr != nil || view.Write != ord.WriteNotAppliedConfirmed {
			t.Errorf("%v: write=%s err=%v", err, view.Write, cerr)
		}
	}
}
