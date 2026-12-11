package execution_test

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// The fixture for the both-callers tests (C2, #6962): a three-operation plan
// and a journal whose first attempt finished the first operation. The second
// operation is recorded unresolved — it needs a lookup before it may run —
// and the third is untouched, so the run continues to it once the lookup
// answers. Both callers read the same journal and resolver state, and their
// answers must agree.

func mustStageFixture(t *testing.T, scenario stageScenario) stageFixture {
	t.Helper()
	plan := semantic.RunPlan{
		ID:         "sales.fulfil",
		Operations: []core.CanonicalID{"sales.order.fulfil_a", "sales.order.fulfil_b", "sales.order.fulfil_c"},
		Resume:     "checkpoint",
	}
	if scenario.unattended {
		plan.Autonomy = "unattended"
	}
	unresolved := append([]string(nil), scenario.unresolved...)
	if scenario.unresolvedNext != "" && !contains(unresolved, scenario.unresolvedNext) {
		unresolved = append(unresolved, scenario.unresolvedNext)
	}
	journal := &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Steps:      append([]string(nil), scenario.previousSteps...),
		Unresolved: unresolved,
	}}}
	preconditions := execution.PreconditionFunc(nil)
	if scenario.preconditionRefuses {
		preconditions = func(_ core.CanonicalID) string {
			return "the period refuses this operation"
		}
	}
	return stageFixture{
		plan:          plan,
		keys:          []string{"1"},
		journal:       journal,
		preconditions: preconditions,
	}
}

type stageScenario struct {
	previousSteps       []string
	unresolved          []string
	unresolvedNext      string
	unattended          bool
	preconditionRefuses bool
}

type stageFixture struct {
	plan          semantic.RunPlan
	keys          []string
	journal       *runJournal
	preconditions execution.PreconditionFunc
	runs          int
}

// freshJournal returns a journal with the same recorded attempt, but as a new
// object: the runner writes into the journal it is given, and the preflight
// must read the state the run started from, not the state the run left.
func (f stageFixture) freshJournal() *runJournal {
	record := f.journal.records[0]
	return &runJournal{records: []runlog.Record{record}}
}

func countingStep(runs *int) func(context.Context, core.CanonicalID) execution.StepResult {
	return func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		*runs++
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
}

func answeringResolver(answer execution.Resolution) execution.StepResolver {
	return func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return answer, nil
	}
}

func mustPreflight(fixture stageFixture, resolve execution.StepResolver) execution.Preflight {
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          fixture.plan,
		KeyValues:     fixture.keys,
		Journal:       fixture.journal,
		Preconditions: fixture.preconditions,
		Resolve:       resolve,
	})
	if err != nil {
		panic(err)
	}
	return out
}

func preflightStep(preflight execution.Preflight, operation string) *execution.PreflightStep {
	for i := range preflight.Steps {
		if preflight.Steps[i].Operation == operation {
			return &preflight.Steps[i]
		}
	}
	return nil
}
