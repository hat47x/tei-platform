package execution

import (
	"sort"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// UndeclaredOperationInputs names the input values a plan's capabilities do not
// declare, in sorted order.
//
// One value map serves every step of a plan, so a name counts as declared when
// any capability the plan names declares it. A name that none declares is
// dropped downstream without a word: the command boundary only reads the inputs
// its capability declares, so the caller's value would silently not be used.
// This function is what lets a caller refuse that before running, instead of
// reporting a step as ready and then ignoring what it was given.
//
// A precondition name counts when some step's effect compares it.
//
// An empty answer means every supplied name is declared by some step, not that
// every step declares each name.
func UndeclaredOperationInputs(world ir.World, plan semantic.RunPlan, values map[string]string) []string {
	if len(values) == 0 {
		return nil
	}
	declared := map[string]bool{}
	for _, operation := range plan.Operations {
		capability, ok := declaredCapability(world, operation)
		if !ok {
			continue
		}
		for _, input := range capability.Inputs {
			declared[string(input.Name)] = true
		}
		for name := range values {
			if command.EffectReadsCheckInput(world, capability.Effect, name) {
				declared[name] = true
			}
		}
	}
	var undeclared []string
	for name := range values {
		if !declared[name] {
			undeclared = append(undeclared, name)
		}
	}
	sort.Strings(undeclared)
	return undeclared
}

// ConflictingReadValues refuses read values that some step of the plan would
// refuse whatever the database holds. The step would refuse them itself, but
// only after the steps before it have saved.
func ConflictingReadValues(world ir.World, plan semantic.RunPlan, values map[string]string) error {
	for _, operation := range plan.Operations {
		if capability, ok := declaredCapability(world, operation); ok {
			if err := command.CheckInputConflict(world, &capability, values); err != nil {
				return err
			}
		}
	}
	return nil
}

// DeclaredInputNames lists the input names the plan's capabilities declare, in
// sorted order, so a message can name what the caller could have supplied.
func DeclaredInputNames(world ir.World, plan semantic.RunPlan) []string {
	names := map[string]bool{}
	for _, operation := range plan.Operations {
		capability, ok := declaredCapability(world, operation)
		if !ok {
			continue
		}
		for _, input := range capability.Inputs {
			names[string(input.Name)] = true
		}
	}
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// declaredCapability finds a capability by id. It returns the declaration itself,
// not a projection, because the caller asks what a capability *declares*.
func declaredCapability(world ir.World, id core.CanonicalID) (semantic.Capability, bool) {
	for i := range world.Semantics {
		for j := range world.Semantics[i].Capabilities {
			if world.Semantics[i].Capabilities[j].ID == id {
				return world.Semantics[i].Capabilities[j], true
			}
		}
	}
	return semantic.Capability{}, false
}
