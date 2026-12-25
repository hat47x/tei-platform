package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// TestAnOmittedStrategyIsItsOwnWord fixes the projection of an omitted
// declaration: the runner behaves a definite way when a plan says nothing, so
// the contract states that word and its effect instead of leaving the field
// blank and letting a reader guess.
func TestAnOmittedStrategyIsItsOwnWord(t *testing.T) {
	world := executionContractWorld()
	// The same plan, with the three strategy declarations removed.
	world.Semantics[0].RunPlans[0] = semantic.RunPlan{
		ID:         "sales.customer.close",
		Operations: []core.CanonicalID{"sales.customer.register", "sales.customer.rename"},
		Key:        []core.CanonicalID{"sales.customer.customer_id"},
		Outputs:    []core.CanonicalID{"sales.customer"},
	}
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatal(err)
	}
	if contract.Execution == nil || len(contract.Execution.Plans) != 1 {
		t.Fatalf("no execution face for the planned operation: %+v", contract.Execution)
	}
	plan := contract.Execution.Plans[0]

	if plan.Resume != "not-declared" {
		t.Fatalf("resume=%q, want not-declared", plan.Resume)
	}
	if !strings.Contains(plan.ResumeReason, "does not resume") {
		t.Fatalf("the resume reason does not name the behaviour: %q", plan.ResumeReason)
	}
	if plan.Concurrency != "not-declared" {
		t.Fatalf("concurrency=%q, want not-declared", plan.Concurrency)
	}
	if !strings.Contains(plan.ConcurrencyReason, "checks nothing across runs") {
		t.Fatalf("the concurrency reason does not name the behaviour: %q", plan.ConcurrencyReason)
	}
	if plan.Autonomy != "not-declared" {
		t.Fatalf("autonomy=%q, want not-declared", plan.Autonomy)
	}
	if !strings.Contains(plan.AutonomyReason, "attended") {
		t.Fatalf("the autonomy reason does not name the behaviour: %q", plan.AutonomyReason)
	}
}

// TestADeclaredStrategyCarriesWhatTheRunnerDoes fixes the declared side: the
// value is the declaration, and the reason names the mechanism the runner
// applies to it.
func TestADeclaredStrategyCarriesWhatTheRunnerDoes(t *testing.T) {
	contract, err := BuildOperationContract(executionContractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatal(err)
	}
	plan := contract.Execution.Plans[0]
	if plan.Resume != "checkpoint" || plan.Concurrency != "singleton" || plan.Autonomy != "attended" {
		t.Fatalf("the declared values were rewritten: resume=%q concurrency=%q autonomy=%q",
			plan.Resume, plan.Concurrency, plan.Autonomy)
	}
	if !strings.Contains(plan.ResumeReason, "finished steps") {
		t.Fatalf("resume reason=%q", plan.ResumeReason)
	}
	if !strings.Contains(plan.ConcurrencyReason, "another run of the same plan") {
		t.Fatalf("concurrency reason=%q", plan.ConcurrencyReason)
	}
	if !strings.Contains(plan.AutonomyReason, "does not stop the run") {
		t.Fatalf("autonomy reason=%q", plan.AutonomyReason)
	}
}
