package execution

import (
	"sort"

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
		for _, name := range expectedInputNamesForOperation(world, operation) {
			declared[name] = true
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
		for _, name := range expectedInputNamesForOperation(world, operation) {
			names[name] = true
		}
	}
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// expectedInputNamesForOperation returns the expected-state binding names the
// Application patterns declare for one capability. Those names belong to the
// pattern's command, not to the capability, and the command boundary reads
// them as preconditions, so the input validation and the preflight report must
// count them too. Scanning every Application is conservative: a name declared
// for the same capability in another Application is accepted here and is
// still checked against the selected pattern when the plan actually runs.
func expectedInputNamesForOperation(world ir.World, operation core.CanonicalID) []string {
	names := map[string]bool{}
	for _, app := range world.Applications {
		for _, pattern := range app.Patterns {
			if pattern.Interaction == nil {
				continue
			}
			for _, command := range pattern.Interaction.Commands {
				if command.Capability != operation {
					continue
				}
				for _, binding := range command.Inputs {
					if binding.Expected {
						names[binding.Name] = true
					}
				}
			}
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
