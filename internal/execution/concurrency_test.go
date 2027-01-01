package execution_test

import (
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// singletonJournal is a journal that can also list its records, so the
// singleton declaration has a seat to ask.
type singletonJournal struct {
	orgCaseJournal
	records []runlog.Record
}

func (j *singletonJournal) Append(record runlog.Record) error {
	j.records = append(j.records, record)
	return nil
}

func (j *singletonJournal) Records() ([]runlog.Record, error) {
	return append([]runlog.Record(nil), j.records...), nil
}

// TestSingletonRefusesWhileAnotherRunIsInFlight fixes the enforcement the
// declaration was missing: another unfinished run of the same plan blocks a
// second run, and the refusal names both the declaration and the other run.
func TestSingletonRefusesWhileAnotherRunIsInFlight(t *testing.T) {
	other := "organization.case_transfer\x1fCASE-A"
	inFlight := []runlog.Record{
		{RunKey: other, PlanID: "organization.case_transfer", Status: runlog.Running},
	}
	if inFlight := execution.SingletonConflict("organization.case_transfer", "organization.case_transfer\x1fCASE-B", inFlight); len(inFlight) != 1 || inFlight[0] != other {
		t.Fatalf("conflict=%v, want the other run key", inFlight)
	}
}

// TestACompletedRunIsNotAConflict fixes the other side: a finished run does not
// block a new business key, because repeating a finished run needs a different
// key (which is the run key itself).
func TestACompletedRunIsNotAConflict(t *testing.T) {
	finished := []runlog.Record{
		{RunKey: "plan\x1fCASE-A", PlanID: "plan", Status: runlog.Completed},
	}
	if conflict := execution.SingletonConflict("plan", "plan\x1fCASE-B", finished); len(conflict) != 0 {
		t.Fatalf("a completed run was reported as in flight: %v", conflict)
	}
}

// TestTheLatestRecordOfEachRunDecides fixes that the rule reads the newest
// record per run key: a run that failed and was then resumed to completion is
// finished, even though its older record says failed.
func TestTheLatestRecordOfEachRunDecides(t *testing.T) {
	records := []runlog.Record{
		{RunKey: "plan\x1fCASE-A", PlanID: "plan", Status: runlog.Failed},
		{RunKey: "plan\x1fCASE-A", PlanID: "plan", Status: runlog.Completed},
	}
	if conflict := execution.SingletonConflict("plan", "plan\x1fCASE-B", records); len(conflict) != 0 {
		t.Fatalf("a resumed-to-completion run was reported as in flight: %v", conflict)
	}
}

// TestARunPlanWithoutASourceRefusesToStart fixes the fail-closed side: a runner
// that cannot check the declaration refuses instead of starting a run it cannot
// honour.
func TestARunPlanWithoutASourceRefusesToStart(t *testing.T) {
	world := orgCaseReceiptWorld()
	plan := semantic.RunPlan{
		ID:          "organization.case_transfer",
		Operations:  []core.CanonicalID{"organization.case.transfer"},
		Autonomy:    "attended",
		Concurrency: "singleton",
	}
	var ran []core.CanonicalID
	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{"CASE-R1"},
		Journal:   &orgCaseJournal{},
		World:     world,
		Commands:  execution.NewPlanCommands(world, "case_app"),
		Invoker: command.Invoker{
			World:      world,
			Executor:   command.ReferenceExecutor{World: world},
			Authorizer: command.ReferenceAuthorizer{},
			UnitOfWork: &command.MemoryUnitOfWork{},
		},
	})
	if err == nil {
		t.Fatalf("a singleton plan started without a run-record source: results=%+v ran=%v", results, ran)
	}
	if !strings.Contains(err.Error(), "singleton") || !strings.Contains(err.Error(), "no run-record source") {
		t.Fatalf("the refusal does not name the declaration and the gap: %v", err)
	}
}

// TestThePreflightReportsTheSingletonState fixes the reader's side: the answer
// says whether the declaration was checked and free, conflicting, or not checked
// at all. Those are three different facts, and one word cannot carry all three.
func TestThePreflightReportsTheSingletonState(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{
		ID:           "organization",
		Capabilities: []semantic.Capability{{ID: "organization.case.transfer"}},
	}}}
	plan := semantic.RunPlan{
		ID:          "organization.case_transfer",
		Operations:  []core.CanonicalID{"organization.case.transfer"},
		Autonomy:    "attended",
		Concurrency: "singleton",
	}
	runKey := runlog.RunKey(string(plan.ID), []string{"CASE-R1"})

	// Not checked: no source was supplied.
	unchecked, err := execution.PreflightRun(execution.PreflightRequest{
		Plan: plan, KeyValues: []string{"CASE-R1"}, World: world,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unchecked.ConcurrencyReason, "cannot be checked") {
		t.Fatalf("the answer does not say the declaration was not checked: %q", unchecked.ConcurrencyReason)
	}

	// Checked and free.
	free := &singletonJournal{}
	free.records = append(free.records, runlog.Record{RunKey: runKey, PlanID: string(plan.ID), Status: runlog.Running})
	checked, err := execution.PreflightRun(execution.PreflightRequest{
		Plan: plan, KeyValues: []string{"CASE-R1"}, World: world, InFlight: free,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Runnable || !strings.Contains(checked.ConcurrencyReason, "no other run") {
		t.Fatalf("a free singleton run was not reported as runnable and free: runnable=%t reason=%q", checked.Runnable, checked.ConcurrencyReason)
	}

	// Conflicting: another run of the plan is unfinished.
	blocked := &singletonJournal{}
	blocked.records = append(blocked.records,
		runlog.Record{RunKey: "other\x1fCASE-A", PlanID: string(plan.ID), Status: runlog.Running},
		runlog.Record{RunKey: runKey, PlanID: string(plan.ID), Status: runlog.Running},
	)
	conflicted, err := execution.PreflightRun(execution.PreflightRequest{
		Plan: plan, KeyValues: []string{"CASE-R1"}, World: world, InFlight: blocked,
	})
	if err != nil {
		t.Fatal(err)
	}
	if conflicted.Runnable {
		t.Fatalf("a conflicting singleton run was reported runnable: %+v", conflicted.ConcurrencyReason)
	}
	if !strings.Contains(conflicted.ConcurrencyReason, "other run") {
		t.Fatalf("the refusal does not name the other run: %q", conflicted.ConcurrencyReason)
	}
}
