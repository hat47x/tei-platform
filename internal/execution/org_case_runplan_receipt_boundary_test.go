package execution_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// The characterizations here extend the org-case RunPlan boundary to the
// receipt, delegation and requirement surfaces. They fix what those surfaces do
// NOT prove: a lifecycle receipt records what the boundary answered, not that a
// Provider applied anything, and a delegation eligibility is material for a
// decision, not the decision.

// orgCaseReceiptWorld declares one capability, a command pattern for it, and a
// plan naming it, so a run reaches the boundary and writes a receipt.
func orgCaseReceiptWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID:           "organization",
			Capabilities: []semantic.Capability{{ID: "organization.case.transfer"}},
		}},
		Applications: []application.Application{{
			ID: "case_app",
			Patterns: []application.Pattern{{
				ID:         "case_app.transfer_command",
				Kind:       application.PatternCommand,
				Capability: "organization.case.transfer",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "organization.case.transfer",
				}}},
			}},
		}},
	}
}

// OC-RP-04: a durable lifecycle receipt records that the boundary answered. It
// does not record that a Provider applied an effect, and a "resolved" answer
// from a step function is still the caller's word. The same store answers a
// lookup later, which is exactly why the receipt's meaning must stay this
// narrow.
func TestOrgCaseRunPlanReceiptIsTheBoundarysAnswerNotAProviderEffect(t *testing.T) {
	world := orgCaseReceiptWorld()
	plan := semantic.RunPlan{
		ID:         "organization.case_transfer",
		Operations: []core.CanonicalID{"organization.case.transfer"},
		Autonomy:   "attended",
	}
	runKey := runlog.RunKey(string(plan.ID), []string{"CASE-R1"})
	store := command.NewLifecycle()
	journal := &orgCaseJournal{}
	receipt := execution.LifecycleReceipt{
		Store:      store,
		CommandID:  execution.ReceiptKeys(runKey, 1),
		Owner:      "org-case",
		Generation: 1,
	}
	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{"CASE-R1"},
		Journal:   journal,
		World:     world,
		Receipt:   receipt,
		Commands:  execution.NewPlanCommands(world, "case_app"),
		Invoker: command.Invoker{
			World:      world,
			Executor:   command.ReferenceExecutor{World: world},
			Authorizer: command.ReferenceAuthorizer{},
			UnitOfWork: &command.MemoryUnitOfWork{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "resolved" {
		t.Fatalf("the reference run answered %+v", results)
	}
	attempt, found := store.Attempt(execution.ReceiptKeys(runKey, 1)("organization.case.transfer"))
	if !found {
		t.Fatalf("no receipt was written; lifecycle has %+v", store.Attempts())
	}
	if attempt.Stage != command.StageObserved {
		t.Fatalf("stage=%q, want observed (the boundary answered)", attempt.Stage)
	}
	// The receipt is the boundary's answer. Nothing here proves an external
	// effect, and the journal's completed status does not change that.
	if got := journal.lastStatus(t); got != runlog.Completed {
		t.Fatalf("journal status=%q, want completed", got)
	}
}

// OC-RP-05: a receipt requirement refuses an unattended run whose configured
// environment cannot supply the record, and that refusal is not a Host grant
// check. The runner stops before the step; it does not prove authorization.
func TestOrgCaseRunPlanReceiptRequirementIsNotAHostGrantCheck(t *testing.T) {
	operation := core.CanonicalID("organization.case.transfer")
	world := orgCaseReceiptWorld()
	world.Semantics[0].Capabilities[0].Receipt = semantic.ReceiptRequired
	plan := orgCasePlan(operation)
	// A precondition that passes everything: the only stop left is the
	// requirement, so the refusal cannot be mistaken for a precondition.
	guards := func(core.CanonicalID) string { return "" }

	refused, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          plan,
		World:         world,
		Preconditions: guards,
	})
	if err != nil {
		t.Fatal(err)
	}
	if refused.Runnable || refused.StopAt != string(operation) {
		t.Fatalf("an unsatisfied receipt did not stop the unattended run: runnable=%t stopAt=%q", refused.Runnable, refused.StopAt)
	}
	if !strings.Contains(refused.Steps[0].Detail, "receipt required") {
		t.Fatalf("the stop does not name the declaration: %q", refused.Steps[0].Detail)
	}

	// Supplied: the same plan may run. Authorization is still not checked.
	allowed, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          plan,
		World:         world,
		Preconditions: guards,
		Supplied:      execution.SuppliedRequirements{OperationIdentity: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !allowed.Runnable {
		t.Fatalf("a supplied receipt still refused the run: %+v", allowed.Steps)
	}
}

// OC-RP-06: a delegation eligibility is material, not a decision. A step can
// be eligible and still not run anywhere else; the answer says what may be
// handed over, not where it will go.
func TestOrgCaseRunPlanDelegationEligibilityIsNotADecision(t *testing.T) {
	operation := core.CanonicalID("organization.case.transfer")
	world := ir.World{Semantics: []semantic.Namespace{{
		ID:           "organization",
		Capabilities: []semantic.Capability{{ID: "organization.case.transfer"}},
	}}}
	steps := execution.DelegationStepsForPlan(world, orgCasePlan(operation))
	if len(steps) != 1 {
		t.Fatalf("steps=%+v", steps)
	}
	if !steps[0].Eligible || steps[0].Class != operations.ExecutionClassPureComputation {
		t.Fatalf("a capability with no effect is not classed as pure computation: %+v", steps[0])
	}
	// The step has no remote binding, so no lookup and no endpoint are named:
	// the answer does not choose a destination.
	if steps[0].Lookup != nil || steps[0].Entry != "" {
		t.Fatalf("an eligible step named a destination: %+v", steps[0])
	}
}
