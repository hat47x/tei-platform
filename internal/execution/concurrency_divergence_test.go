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

// The characterizations here pin what the plan-runner actually does with
// `concurrency` today. They exist because the design document and the
// implementation disagree (#9028): the document states that the default is
// `singleton`, while no code fills a default and the runner checks nothing when
// the declaration is omitted. Pinning the current behaviour keeps the
// divergence explicit instead of accidental until the owner decides which side
// to change.

// divergenceWorld declares one capability, a command pattern for it, and room
// for a plan of the test's choosing.
func divergenceWorld() ir.World {
	world := orgCaseReceiptWorld()
	return world
}

func divergenceJournal(records ...runlog.Record) *recordsJournal {
	journal := &recordsJournal{}
	journal.records = append(journal.records, records...)
	return journal
}

func divergenceRequest(world ir.World, plan semantic.RunPlan, journal execution.Journal, inFlight execution.RunRecords, key string) execution.PlanRunRequest {
	return execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{key},
		Journal:   journal,
		InFlight:  inFlight,
		World:     world,
		Commands:  execution.NewPlanCommands(world, "case_app"),
		Invoker: command.Invoker{
			World:      world,
			Executor:   command.ReferenceExecutor{World: world},
			Authorizer: command.ReferenceAuthorizer{},
			UnitOfWork: &command.MemoryUnitOfWork{},
		},
	}
}

// TestAnOmittedConcurrencyIsNotChecked fixes the current behaviour of the
// missing default: a plan that declares no concurrency runs even though another
// run of the same plan is unfinished, because nothing is checked. The design
// document promises `singleton` here; this test records what the mechanism
// does, not what it should do (#9028).
func TestAnOmittedConcurrencyIsNotChecked(t *testing.T) {
	world := divergenceWorld()
	plan := semantic.RunPlan{
		ID:         "organization.case_transfer",
		Operations: []core.CanonicalID{"organization.case.transfer"},
		Autonomy:   "attended",
		// Concurrency deliberately omitted: the design says this means
		// singleton, and no code fills that default.
	}
	unfinished := divergenceJournal(runlog.Record{
		RunKey:  runlog.RunKey(string(plan.ID), []string{"CASE-OTHER"}),
		PlanID:  string(plan.ID),
		Attempt: 1,
		Status:  runlog.Running,
	})
	// The runner is given the record source, so it *could* check; it does not,
	// because the plan declares nothing.
	if _, results, err := execution.RunPlanThroughCommands(divergenceRequest(world, plan, unfinished, unfinished, "CASE-NEW")); err != nil {
		t.Fatalf("a plan without a concurrency declaration was refused: %v (results=%+v)", err, results)
	}
	// The answer to a reader says the same thing: not declared, nothing checked.
	if conflict := execution.SingletonConflict(string(plan.ID), runlog.RunKey(string(plan.ID), []string{"CASE-NEW"}), unfinished.records); len(conflict) != 1 {
		t.Fatalf("the rule itself sees the unfinished run (%v), so only the declaration is missing", conflict)
	}
}

// TestASingletonDeclarationSpansThePlan fixes the meaning the implementation
// gave `singleton`: another unfinished run of the same plan conflicts even when
// it uses a different business key. The design document's parenthetical says
// "same business key at a time", which the implementation does not implement
// (#9028).
func TestASingletonDeclarationSpansThePlan(t *testing.T) {
	world := divergenceWorld()
	plan := semantic.RunPlan{
		ID:          "organization.case_transfer",
		Operations:  []core.CanonicalID{"organization.case.transfer"},
		Autonomy:    "attended",
		Concurrency: "singleton",
	}
	other := divergenceJournal(runlog.Record{
		RunKey:  runlog.RunKey(string(plan.ID), []string{"CASE-OTHER"}),
		PlanID:  string(plan.ID),
		Attempt: 1,
		Status:  runlog.Running,
	})
	_, _, err := execution.RunPlanThroughCommands(divergenceRequest(world, plan, other, other, "CASE-NEW"))
	if err == nil {
		t.Fatal("a different business key was allowed although the plan declares one run at a time")
	}
	if !strings.Contains(err.Error(), "singleton") || !strings.Contains(err.Error(), "CASE-OTHER") {
		t.Fatalf("the refusal does not name the declaration and the other run: %v", err)
	}
}

// TestPerKeyIsNotCheckedAcrossKeys fixes the other declared value: `per-key` is
// not checked across runs, and the implementation does not distinguish it from
// an omitted declaration. That is the state #9028 asks the owner to settle,
// together with what `singleton` should mean.
func TestPerKeyIsNotCheckedAcrossKeys(t *testing.T) {
	world := divergenceWorld()
	plan := semantic.RunPlan{
		ID:          "organization.case_transfer",
		Operations:  []core.CanonicalID{"organization.case.transfer"},
		Autonomy:    "attended",
		Concurrency: "per-key",
	}
	other := divergenceJournal(runlog.Record{
		RunKey:  runlog.RunKey(string(plan.ID), []string{"CASE-OTHER"}),
		PlanID:  string(plan.ID),
		Attempt: 1,
		Status:  runlog.Running,
	})
	if _, results, err := execution.RunPlanThroughCommands(divergenceRequest(world, plan, other, other, "CASE-NEW")); err != nil {
		t.Fatalf("per-key refused a different business key: %v (results=%+v)", err, results)
	}
	// And the same key is still governed by the ordinary run rules, not by
	// concurrency: a completed record for that key refuses a repeat.
	same := divergenceJournal(runlog.Record{
		RunKey:  runlog.RunKey(string(plan.ID), []string{"CASE-SAME"}),
		PlanID:  string(plan.ID),
		Attempt: 1,
		Status:  runlog.Completed,
	})
	decision, results, err := execution.RunPlanThroughCommands(divergenceRequest(world, plan, same, same, "CASE-SAME"))
	if err != nil {
		t.Fatalf("a completed run's refusal returned an error: %v", err)
	}
	if decision.Action != runlog.Refuse || len(results) != 0 {
		t.Fatalf("a completed run was not refused by the ordinary rule: action=%q results=%+v", decision.Action, results)
	}
}
