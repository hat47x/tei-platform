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

// The characterizations here extend the org-case RunPlan boundary to the
// declared concurrency: what enforcing `singleton` does prove, and what it
// cannot. One journal's records are not a distributed lock, and a run that
// cannot read the records refuses rather than pretending the declaration held.

// recordsJournal is a journal that can also list its records, so the singleton
// rule has a seat to ask.
type recordsJournal struct {
	records []runlog.Record
}

func (j *recordsJournal) Append(record runlog.Record) error {
	j.records = append(j.records, record)
	return nil
}

func (j *recordsJournal) Last(runKey string) (runlog.Record, bool, error) {
	for i := len(j.records) - 1; i >= 0; i-- {
		if j.records[i].RunKey == runKey {
			return j.records[i], true, nil
		}
	}
	return runlog.Record{}, false, nil
}

func (j *recordsJournal) Records() ([]runlog.Record, error) {
	return append([]runlog.Record(nil), j.records...), nil
}

func orgCaseSingletonWorld() ir.World {
	return orgCaseReceiptWorld()
}

func orgCaseSingletonPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:          "organization.case_transfer",
		Operations:  []core.CanonicalID{"organization.case.transfer"},
		Autonomy:    "attended",
		Concurrency: "singleton",
	}
}

func orgCaseSingletonRequest(world ir.World, journal execution.Journal, inFlight execution.RunRecords, key string) execution.PlanRunRequest {
	return execution.PlanRunRequest{
		Plan:      orgCaseSingletonPlan(),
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

// OC-RP-07: `singleton` is enforced against the records one journal holds. It
// is not a distributed lock: a second process with its own journal is not
// blocked, and nothing here claims the two runs are mutually exclusive.
func TestOrgCaseRunPlanSingletonIsOneJournalsViewNotADistributedLock(t *testing.T) {
	world := orgCaseSingletonWorld()

	// Process A recorded an unfinished run of the plan in its own journal.
	a := &recordsJournal{}
	a.records = append(a.records, runlog.Record{
		RunKey:  runlog.RunKey("organization.case_transfer", []string{"CASE-A"}),
		PlanID:  "organization.case_transfer",
		Attempt: 1,
		Status:  runlog.Running,
	})

	// Process B has its own journal, so it sees no conflict and starts. That is
	// the boundary this enforcement has, not a defect in the rule: a lock
	// across hosts is a deployment property this package does not provide.
	b := &recordsJournal{}
	if _, results, err := execution.RunPlanThroughCommands(orgCaseSingletonRequest(world, b, b, "CASE-B")); err != nil {
		t.Fatalf("a run with its own empty journal was refused: %v (results=%+v)", err, results)
	}

	// In one journal, the same unfinished run does block a second key.
	if _, _, err := execution.RunPlanThroughCommands(orgCaseSingletonRequest(world, a, a, "CASE-B")); err == nil {
		t.Fatal("an unfinished run in the same journal did not block a second key")
	} else if !strings.Contains(err.Error(), "singleton") {
		t.Fatalf("the refusal does not name the declaration: %v", err)
	}
}

// OC-RP-08: a run whose journal cannot list its records refuses to start, and
// the preflight says the declaration was not checked instead of answering that
// one run at a time holds. "Cannot check" is not "checked and free".
func TestOrgCaseRunPlanCannotCheckSingletonIsNotFree(t *testing.T) {
	world := orgCaseSingletonWorld()
	// orgCaseJournal keeps last-record answers only; it has no Records(), so
	// the singleton question cannot be answered.
	journal := &orgCaseJournal{}
	if _, _, err := execution.RunPlanThroughCommands(orgCaseSingletonRequest(world, journal, nil, "CASE-S1")); err == nil {
		t.Fatal("a run started although the declared concurrency could not be checked")
	} else if !strings.Contains(err.Error(), "no run-record source was supplied") {
		t.Fatalf("the refusal does not name the missing source: %v", err)
	}

	// The preflight answers the rest and names this one as unverified.
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      orgCaseSingletonPlan(),
		KeyValues: []string{"CASE-S1"},
		World:     world,
		Journal:   journal,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preflight.ConcurrencyReason, "cannot be checked") {
		t.Fatalf("the answer does not say the declaration was not checked: %q", preflight.ConcurrencyReason)
	}
	if preflight.Action != string(runlog.Start) && preflight.Action != string(runlog.Resume) {
		t.Fatalf("the answer changed its decision although only the concurrency was unchecked: action=%q", preflight.Action)
	}
}

// OC-RP-09: a finished run is not a concurrency conflict, and its same key is
// refused by the ordinary completed-run rule instead, so the two refusals are
// not confused.
func TestOrgCaseRunPlanCompletedRunIsNotASingletonConflict(t *testing.T) {
	world := orgCaseSingletonWorld()
	journal := &recordsJournal{}
	journal.records = append(journal.records, runlog.Record{
		RunKey:  runlog.RunKey("organization.case_transfer", []string{"CASE-DONE"}),
		PlanID:  "organization.case_transfer",
		Attempt: 1,
		Status:  runlog.Completed,
	})
	if conflict := execution.SingletonConflict("organization.case_transfer",
		runlog.RunKey("organization.case_transfer", []string{"CASE-NEXT"}), journal.records); len(conflict) != 0 {
		t.Fatalf("a completed run was counted as a singleton conflict: %v", conflict)
	}
	// The same key is refused by the completed-run rule, not by concurrency.
	decision, results, err := execution.RunPlanThroughCommands(orgCaseSingletonRequest(world, journal, journal, "CASE-DONE"))
	if err != nil {
		t.Fatalf("the ordinary refusal returned an error instead of a decision: %v", err)
	}
	if decision.Action != runlog.Refuse || len(results) != 0 {
		t.Fatalf("a completed run was not refused: action=%q results=%+v", decision.Action, results)
	}
}
