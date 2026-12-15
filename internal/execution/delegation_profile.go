package execution

import (
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
)

// DelegationStepsForPlan derives the delegation material of a plan from the
// operation contract's projections, so the planner does not restate a second
// eligibility rule. A capability the World does not declare is reported as a
// step that cannot be delegated, naming that reason: silence would read as
// "eligible".
//
// A request without the World answers nothing. "Not read" is not "nothing may
// be delegated".
func DelegationStepsForPlan(world ir.World, plan semantic.RunPlan) []DelegationStep {
	if len(plan.Operations) == 0 {
		return nil
	}
	hasSemantics := false
	for i := range world.Semantics {
		if len(world.Semantics[i].Capabilities) > 0 {
			hasSemantics = true
			break
		}
	}
	if !hasSemantics {
		return nil
	}
	var out []DelegationStep
	seen := map[core.CanonicalID]bool{}
	for _, operation := range plan.Operations {
		if seen[operation] {
			continue
		}
		seen[operation] = true
		profile, ok := operations.ExecutionProfileForCapability(world, operation)
		if !ok {
			out = append(out, DelegationStep{
				Operation: string(operation),
				Class:     "not-declared",
				Eligible:  false,
				Reason:    "no capability with this id is declared, so its work cannot be classified or delegated",
			})
			continue
		}
		out = append(out, DelegationStep{
			Operation: string(operation),
			Class:     profile.Class,
			Eligible:  profile.Eligible,
			Reason:    profile.EligibilityReason,
			Entry:     profile.Delegation.Entry,
			Lookup:    lookupFor(profile.Delegation.Entry),
		})
	}
	return out
}
