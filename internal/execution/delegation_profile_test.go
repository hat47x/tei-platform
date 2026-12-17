package execution_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func delegationWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Capabilities: []semantic.Capability{
				{ID: "sales.quote"},
				{
					ID:     "sales.close",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
				},
			},
		}},
	}
}

func delegationPlan(operations ...core.CanonicalID) semantic.RunPlan {
	return semantic.RunPlan{ID: "sales.delegation", Operations: operations}
}

// TestDelegationEligibilitySeparatesWorkThatHasAnEffect fixes the rule the
// whole project states: an admission is not an execution result, so work with a
// declared data effect is not eligible for an environment whose answer is only
// an admission, while work with no effect is.
func TestDelegationEligibilitySeparatesWorkThatHasAnEffect(t *testing.T) {
	world := delegationWorld()
	plan := delegationPlan("sales.quote", "sales.close")

	steps := execution.DelegationStepsForPlan(world, plan)
	if len(steps) != 2 {
		t.Fatalf("steps=%+v, want one per operation", steps)
	}
	byOperation := map[string]execution.DelegationStep{}
	for _, step := range steps {
		byOperation[step.Operation] = step
	}

	quote := byOperation["sales.quote"]
	if !quote.Eligible || quote.Class != "pure-computation" {
		t.Fatalf("a capability with no effect is not delegable: %+v", quote)
	}
	if quote.Reason == "" {
		t.Fatalf("the eligible step carries no reason: %+v", quote)
	}

	closing := byOperation["sales.close"]
	if closing.Eligible {
		t.Fatalf("a capability with a declared effect was reported delegable: %+v", closing)
	}
	if closing.Class != "business-effect" {
		t.Fatalf("class=%q, want business-effect", closing.Class)
	}
	if !strings.Contains(closing.Reason, "admission") {
		t.Fatalf("the ineligible reason does not name why an admission is not enough: %q", closing.Reason)
	}
	if !strings.Contains(closing.Reason, "sales.order") {
		t.Fatalf("the ineligible reason does not name the effect's target: %q", closing.Reason)
	}
}

// TestAnUndeclaredOperationIsNotSilentlyEligible fixes the gap side: a plan
// naming a capability the World does not declare reports that it cannot be
// classified, instead of leaving the operation out or marking it eligible.
func TestAnUndeclaredOperationIsNotSilentlyEligible(t *testing.T) {
	world := delegationWorld()
	plan := delegationPlan("sales.missing")
	steps := execution.DelegationStepsForPlan(world, plan)
	if len(steps) != 1 {
		t.Fatalf("steps=%+v, want the undeclared operation reported", steps)
	}
	if steps[0].Eligible || steps[0].Class != "not-declared" {
		t.Fatalf("an undeclared operation was treated as delegable: %+v", steps[0])
	}
}

// TestARepeatedOperationIsReportedOnce fixes that a plan naming one capability
// twice does not report it twice: the delegation question is about the work,
// not about a step position.
func TestARepeatedOperationIsReportedOnce(t *testing.T) {
	world := delegationWorld()
	plan := delegationPlan("sales.quote", "sales.quote")
	steps := execution.DelegationStepsForPlan(world, plan)
	if len(steps) != 1 {
		t.Fatalf("steps=%+v, want one entry for one capability", steps)
	}
}

// TestThePreflightCarriesTheDelegationMaterial fixes the connection to the
// plan answer: the preflight reports the delegation material, and a request
// without the World reports none rather than an empty eligible list.
func TestThePreflightCarriesTheDelegationMaterial(t *testing.T) {
	world := delegationWorld()
	plan := delegationPlan("sales.quote", "sales.close")
	out, err := execution.PreflightRun(execution.PreflightRequest{Plan: plan, World: world})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Delegation) != 2 {
		t.Fatalf("the preflight carries %d delegation steps: %+v", len(out.Delegation), out.Delegation)
	}

	withoutWorld, err := execution.PreflightRun(execution.PreflightRequest{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}
	if len(withoutWorld.Delegation) != 0 {
		t.Fatalf("a request without the World reported delegation material: %+v", withoutWorld.Delegation)
	}
}
