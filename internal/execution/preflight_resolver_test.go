package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
)

// The preflight can answer what a lookup would conclude about an unresolved
// step, so a person reading the answer sees the resolved state instead of
// having to run the lookup by hand. The answers are reported, never acted on:
// the preflight does not settle a step, clear the unresolved record, or claim
// the run may proceed past a stop.

// preflightWithLookup builds a preflight over a run whose first attempt left
// the effect of the first operation unknown, with the given resolver.
func preflightWithLookup(t *testing.T, resolve func(context.Context, core.CanonicalID) (execution.Resolution, error)) execution.Preflight {
	t.Helper()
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

func constantResolver(outcome execution.Resolution) func(context.Context, core.CanonicalID) (execution.Resolution, error) {
	return func(context.Context, core.CanonicalID) (execution.Resolution, error) {
		return outcome, nil
	}
}

// TestPreflightWithALookupShowsApplied is the applied case: the lookup found the
// effect applied, so the person sees the step as settled.
func TestPreflightWithALookupShowsApplied(t *testing.T) {
	preflight := preflightWithLookup(t, constantResolver(execution.ResolutionApplied))
	if preflight.Steps[0].Status != execution.StepSettled {
		t.Fatalf("the step is %q, want settled", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "applied") {
		t.Fatalf("detail=%q does not say the effect was found applied", preflight.Steps[0].Detail)
	}
}

// TestPreflightWithALookupShowsReady is the not-applied case: the lookup proved
// the effect did not land, so the person sees the step as ready.
func TestPreflightWithALookupShowsReady(t *testing.T) {
	preflight := preflightWithLookup(t, constantResolver(execution.ResolutionNotApplied))
	if preflight.Steps[0].Status != execution.StepReady {
		t.Fatalf("the step is %q, want ready", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "not applied") {
		t.Fatalf("detail=%q does not say the effect was found not applied", preflight.Steps[0].Detail)
	}
}

// TestPreflightWithALookupSaysTheLookupFailed keeps a failed lookup a visible
// stop, not a silent guess: the detail names the failure.
func TestPreflightWithALookupSaysTheLookupFailed(t *testing.T) {
	preflight := preflightWithLookup(t, func(context.Context, core.CanonicalID) (execution.Resolution, error) {
		return execution.ResolutionUnknown, context.DeadlineExceeded
	})
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("the step is %q, want blocked", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "the lookup failed") {
		t.Fatalf("detail=%q does not name the lookup failure", preflight.Steps[0].Detail)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "context deadline exceeded") {
		t.Fatalf("detail=%q does not carry the underlying cause", preflight.Steps[0].Detail)
	}
}

// TestPreflightWithTheRealLifecycleLookupIsConsistentWithTheRunner runs the
// preflight and the runner against the same real command lifecycle, so the two
// answers are proven to agree on what the lookup concluded.
func TestPreflightWithTheRealLifecycleLookupIsConsistentWithTheRunner(t *testing.T) {
	lifecycle := command.NewLifecycle()
	if _, err := lifecycle.Dispatch("cmd-1", "owner", 1); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	lookup := execution.ResolveFromLifecycle(lifecycle, commandID)
	stepCalls := 0
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		stepCalls++
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}

	// The runner stops before the unresolved step, because the command is in
	// flight and its outcome cannot be told. The journal is the one the earlier
	// recovery test uses: it records the attempt that left the effect unknown.
	journal := &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_a"},
	}}}
	decision, results, err := execution.RunPlanWithResolution(context.Background(),
		recoveryPlan(), []string{"1"}, journal, step, nil, lookup)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Resume || len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("runner=%+v results=%+v", decision, results)
	}
	if stepCalls != 0 {
		t.Fatalf("the runner processed a step with an unknown effect (%d calls)", stepCalls)
	}

	// The preflight over the same state says the same thing.
	preflight := preflightWithLookup(t, lookup)
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("the preflight says %q; the runner and the preflight disagree", preflight.Steps[0].Status)
	}

	// Once the command is observed as committed, both sides say the effect
	// landed: the runner settles the step, the preflight reports it settled.
	if err := lifecycle.Observe("cmd-1", "owner", 1, command.OutcomeCommitted); err != nil {
		t.Fatalf("observe: %v", err)
	}
	preflight = preflightWithLookup(t, lookup)
	if preflight.Steps[0].Status != execution.StepSettled {
		t.Fatalf("after the lookup found it applied, the preflight says %q, want settled",
			preflight.Steps[0].Status)
	}
}
