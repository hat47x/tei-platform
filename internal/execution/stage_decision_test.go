package execution_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
)

// One decision, two callers. C2 of #6962 asks that the order of the three
// questions — recorded as finished? needs a lookup? a stop condition? — is
// stated once and both the runner and the preflight ask it the same way.
// These tests read the *same* journal and resolver state through both callers
// and require the answers to agree.

func TestBothCallersAgreeOnARecordedFinishedStep(t *testing.T) {
	fixture := mustStageFixture(t, stageScenario{
		previousSteps: []string{"sales.order.fulfil_a"},
	})
	// The runner's answer: the step is not run again.
	_, results, err := execution.RunPlanBound(context.Background(), fixture.plan, fixture.keys,
		fixture.journal, countingStep(&fixture.runs), nil, nil, runlog.Binding{})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 || results[0].Status != "settled" {
		t.Fatalf("runner first result=%+v, want settled without running", results[0])
	}
	if fixture.runs != 2 {
		t.Fatalf("the step function ran %d times; the recorded step must not run again, the two after it must", fixture.runs)
	}

	// The preflight's answer for the same journal: the same step is settled.
	fixture.journal = fixture.freshJournal()
	preflight := mustPreflight(fixture, nil)
	if found := preflightStep(preflight, "sales.order.fulfil_a"); found == nil || found.Status != execution.StepSettled {
		t.Fatalf("preflight first step=%+v, want settled", found)
	}
}

func TestBothCallersAgreeAnUnresolvedEffectStopsWithoutAResolver(t *testing.T) {
	fixture := mustStageFixture(t, stageScenario{
		previousSteps:  []string{"sales.order.fulfil_a"},
		unresolvedNext: "sales.order.fulfil_b",
	})
	// The runner stops before the second step and records the run blocked.
	_, results, err := execution.RunPlanBound(context.Background(), fixture.plan, fixture.keys,
		fixture.journal, countingStep(&fixture.runs), nil, nil, runlog.Binding{})
	if err != nil {
		t.Fatal(err)
	}
	last := results[len(results)-1]
	if last.Status != "blocked" || last.Operation != "sales.order.fulfil_b" {
		t.Fatalf("runner last result=%+v, want blocked at fulfil_b", last)
	}
	if last.Detail != "the earlier attempt ended without saying whether its effect was applied" &&
		!strings.Contains(last.Detail, "without telling whether") {
		t.Fatalf("runner detail=%q, want the standing unresolved-effect reason", last.Detail)
	}

	// The preflight stops at the same operation for the same reason.
	fixture.journal = fixture.freshJournal()
	preflight := mustPreflight(fixture, nil)
	found := preflightStep(preflight, "sales.order.fulfil_b")
	if found == nil || found.Status != execution.StepBlocked {
		t.Fatalf("preflight second step=%+v, want blocked", found)
	}
	if !strings.Contains(found.Detail, "without telling whether") {
		t.Fatalf("preflight detail=%q, want the standing unresolved-effect reason", found.Detail)
	}
}

func TestBothCallersAgreeAnUnmetPreconditionBlocksAnUnattendedRun(t *testing.T) {
	fixture := mustStageFixture(t, stageScenario{
		unattended:          true,
		preconditionRefuses: true,
	})
	// The runner records the first operation blocked.
	_, results, err := execution.RunPlanBound(context.Background(), fixture.plan, fixture.keys,
		fixture.journal, countingStep(&fixture.runs), fixture.preconditions, nil, runlog.Binding{})
	if err != nil {
		t.Fatal(err)
	}
	last := results[len(results)-1]
	if last.Status != "blocked" {
		t.Fatalf("runner last result=%+v, want blocked", last)
	}
	if fixture.runs != 0 {
		t.Fatalf("the step function ran %d times; an unmet precondition must stop before it", fixture.runs)
	}

	// The preflight answers the same way for the same declarations.
	fixture.journal = fixture.freshJournal()
	preflight := mustPreflight(fixture, nil)
	found := preflightStep(preflight, "sales.order.fulfil_a")
	if found == nil || found.Status != execution.StepBlocked {
		t.Fatalf("preflight first step=%+v, want blocked", found)
	}
}

func TestBothCallersAgreeAResolvedEffectIsSettledAndTheNextStepRuns(t *testing.T) {
	fixture := mustStageFixture(t, stageScenario{
		previousSteps:  []string{"sales.order.fulfil_a"},
		unresolvedNext: "sales.order.fulfil_b",
	})
	// The resolver answers "applied" once. The runner records the second step
	// as finished (the effect landed) without running it, and continues to the
	// third step.
	_, results, err := execution.RunPlanBound(context.Background(), fixture.plan, fixture.keys,
		fixture.journal, countingStep(&fixture.runs), nil, answeringResolver(execution.ResolutionApplied), runlog.Binding{})
	if err != nil {
		t.Fatal(err)
	}
	second := results[len(results)-2]
	third := results[len(results)-1]
	if second.Status != "settled" {
		t.Fatalf("resolved step=%+v, want settled", second)
	}
	if third.Status != "resolved" || third.Operation != "sales.order.fulfil_c" {
		t.Fatalf("the run did not continue past the resolved step: %+v", third)
	}
	if fixture.runs != 1 {
		t.Fatalf("the step function ran %d times, want 1 (only the third step)", fixture.runs)
	}

	// The preflight, asked the same question with the same resolver, answers
	// settled for the second step and ready for the third.
	fixture.journal = fixture.freshJournal()
	preflight := mustPreflight(fixture, answeringResolver(execution.ResolutionApplied))
	secondPreflight := preflightStep(preflight, "sales.order.fulfil_b")
	if secondPreflight == nil || secondPreflight.Status != execution.StepSettled {
		t.Fatalf("preflight second step=%+v, want settled", secondPreflight)
	}
	thirdPreflight := preflightStep(preflight, "sales.order.fulfil_c")
	if thirdPreflight == nil || thirdPreflight.Status != execution.StepReady {
		t.Fatalf("preflight third step=%+v, want ready", thirdPreflight)
	}
}

// TestAResolverThatCannotDecideReturnsAnErrorAndBlocks is C4's vocabulary
// change: "unknown" is not a word a resolver may answer. A resolver that
// cannot decide returns an error, and the run blocks with the resolver's own
// words in the detail. The run never reads the absence of an answer as
// "not applied".
func TestAResolverThatCannotDecideReturnsAnErrorAndBlocks(t *testing.T) {
	fixture := mustStageFixture(t, stageScenario{
		previousSteps:  []string{"sales.order.fulfil_a"},
		unresolvedNext: "sales.order.fulfil_b",
	})
	resolver := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		// The lookup cannot decide: it returns an error instead of a word.
		return "", errors.New("the receipt lookup could not reach the payment system")
	}
	_, results, err := execution.RunPlanBound(context.Background(), fixture.plan, fixture.keys,
		fixture.journal, countingStep(&fixture.runs), nil, resolver, runlog.Binding{})
	if err != nil {
		t.Fatalf("a resolver error is a block, not a run failure: %v", err)
	}
	last := results[len(results)-1]
	if last.Status != "blocked" {
		t.Fatalf("last result=%+v, want blocked", last)
	}
	if !strings.Contains(last.Detail, "could not reach the payment system") {
		t.Fatalf("the detail does not carry the resolver's own words: %q", last.Detail)
	}
	if fixture.runs != 0 {
		t.Fatalf("the step function ran %d times; a blocked step must not run", fixture.runs)
	}
}
