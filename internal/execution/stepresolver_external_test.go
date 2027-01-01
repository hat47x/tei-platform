package execution_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/externalcall"
	"tei/internal/runlog"
)

// The external lookup is connected to the plan runner's existing resolver seam.
// These tests fix the mapping's asymmetry: only "not found" releases the step,
// "error" blocks it, and "observed" is the caller's decision — never read as
// applied by this package.

type fakeExternalLookup struct {
	answer execution.ExternalLookupAnswer
	err    error
	asked  []string
}

func (f *fakeExternalLookup) Lookup(_ context.Context, key string) (execution.ExternalLookupAnswer, error) {
	f.asked = append(f.asked, key)
	return f.answer, f.err
}

func operationKey(operation core.CanonicalID) string { return "attempt-1/" + string(operation) }

func preflightWithExternalLookup(t *testing.T, lookup execution.ExternalLookup,
	keyFor execution.ExternalLookupKeyFor, decide execution.ExternalEffectDecision) execution.Preflight {
	t.Helper()
	resolve := execution.ResolveFromExternalLookup(lookup, keyFor, decide)
	journal := &preflightJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_a"},
	}}}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          recoveryPlan(),
		KeyValues:     []string{"1"},
		Journal:       journal,
		Preconditions: func(core.CanonicalID) string { return "" },
		Resolve:       resolve,
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	return preflight
}

// TestExternalLookupNotFoundReleasesTheStep is the one case that may run again:
// the receiver has no record under the identity that was asked about.
func TestExternalLookupNotFoundReleasesTheStep(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{
		Key: operationKey("sales.order.fulfil_a"), Outcome: externalcall.OutcomeLookupNotFound,
	}}
	preflight := preflightWithExternalLookup(t, lookup, operationKey, nil)
	if preflight.Steps[0].Status != execution.StepReady {
		t.Fatalf("step = %q, want ready", preflight.Steps[0].Status)
	}
	if got := strings.Join(lookup.asked, ","); got != "attempt-1/sales.order.fulfil_a" {
		t.Fatalf("asked = %q", got)
	}
}

// TestExternalLookupErrorBlocksAndIsNotAPermission pins the boundary: an inquiry
// that could not tell blocks the run with the boundary's words. Exit-zero or a
// 403 answer is not a successful lookup.
func TestExternalLookupErrorBlocksAndIsNotAPermission(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{
		Key: operationKey("sales.order.fulfil_a"), Outcome: externalcall.OutcomeLookupError,
		Detail: "the receiver refused the inquiry",
	}}
	preflight := preflightWithExternalLookup(t, lookup, operationKey, nil)
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("step = %q, want blocked", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "could not tell") ||
		!strings.Contains(preflight.Steps[0].Detail, "refused the inquiry") {
		t.Fatalf("detail = %q does not carry the lookup's words", preflight.Steps[0].Detail)
	}
}

// TestObservedWithoutADecisionBlocks pins that an observed answer is not applied
// by default: the projection leaves the business meaning of the answer to the
// owner's undecided question (U15), so the step stays blocked with a reason.
func TestObservedWithoutADecisionBlocks(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{
		Key: operationKey("sales.order.fulfil_a"), Outcome: externalcall.OutcomeLookupObserved,
	}}
	preflight := preflightWithExternalLookup(t, lookup, operationKey, nil)
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("step = %q, want blocked (observed is not applied)", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "undecided") {
		t.Fatalf("detail = %q does not name the undecided decision", preflight.Steps[0].Detail)
	}
}

// TestObservedWithTheCallersDecision is the caller's decision path: when the
// caller states what the observed answer means, the step takes that answer —
// and only the two closed words are accepted.
func TestObservedWithTheCallersDecision(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{
		Key: operationKey("sales.order.fulfil_a"), Outcome: externalcall.OutcomeLookupObserved,
	}}
	decide := func(_ context.Context, _ core.CanonicalID, _ execution.ExternalLookupAnswer) (execution.Resolution, error) {
		return execution.ResolutionApplied, nil
	}
	preflight := preflightWithExternalLookup(t, lookup, operationKey, decide)
	if preflight.Steps[0].Status != execution.StepSettled {
		t.Fatalf("step = %q, want settled", preflight.Steps[0].Status)
	}
}

func TestObservedWithAnUnreadableDecisionIsAnError(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{
		Key: operationKey("sales.order.fulfil_a"), Outcome: externalcall.OutcomeLookupObserved,
	}}
	decide := func(_ context.Context, _ core.CanonicalID, _ execution.ExternalLookupAnswer) (execution.Resolution, error) {
		return execution.Resolution("maybe"), nil
	}
	preflight := preflightWithExternalLookup(t, lookup, operationKey, decide)
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("step = %q, want blocked", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "not one of the two answers") {
		t.Fatalf("detail = %q", preflight.Steps[0].Detail)
	}
}

// TestTheResolverRefusesToAskWithoutAnIdentity pins that a missing identity is
// an error, not "not applied": answering not-applied would release a send on the
// strength of a key that was never recorded.
func TestTheResolverRefusesToAskWithoutAnIdentity(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{Outcome: externalcall.OutcomeLookupNotFound}}
	resolve := execution.ResolveFromExternalLookup(lookup, func(core.CanonicalID) string { return "" }, nil)
	if _, err := resolve(context.Background(), "sales.order.fulfil_a"); err == nil {
		t.Fatal("a missing lookup identity was answered")
	}
	if len(lookup.asked) != 0 {
		t.Fatalf("the lookup was asked about %v", lookup.asked)
	}
}

// TestLookupFailureIsAnError is the seam's own failure: an error from the
// lookup is not classified into either answer.
func TestLookupFailureIsAnError(t *testing.T) {
	lookup := &fakeExternalLookup{err: errors.New("connection refused")}
	resolve := execution.ResolveFromExternalLookup(lookup, operationKey, nil)
	if _, err := resolve(context.Background(), "sales.order.fulfil_a"); err == nil {
		t.Fatal("a failed lookup was answered")
	}
}

// TestUnreadableOutcomeIsRefused keeps the vocabulary closed: a resolver cannot
// treat a typo as a decision.
func TestUnreadableOutcomeIsRefused(t *testing.T) {
	lookup := &fakeExternalLookup{answer: execution.ExternalLookupAnswer{Outcome: "lookup-pending"}}
	resolve := execution.ResolveFromExternalLookup(lookup, operationKey, nil)
	if _, err := resolve(context.Background(), "sales.order.fulfil_a"); err == nil {
		t.Fatal("an unreadable outcome was answered")
	}
}
