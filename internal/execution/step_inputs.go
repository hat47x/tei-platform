package execution

import (
	"sort"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// declaredInputs returns the values whose names the capability declares.
//
// A plan has one value map for every step, so a name another step declares
// would otherwise be handed to a boundary that ignores it. Keeping only the
// declared names is what lets the run say "this step read this value" instead
// of leaving the reader to assume it.
//
// A capability that declares no inputs carries none: an empty map is not "no
// values were supplied", it is "this step reads none of them".
func declaredInputs(world ir.World, capability *semantic.Capability, values map[string]string) map[string]string {
	if capability == nil || len(values) == 0 {
		return nil
	}
	declared := make(map[string]string, len(capability.Inputs))
	for _, input := range capability.Inputs {
		if value, ok := values[string(input.Name)]; ok {
			declared[string(input.Name)] = value
		}
	}
	// The precondition namespace is part of the Command input map, not a
	// capability parameter. A step gets, unchanged, the names its own effect
	// compares: a create, or an update of another Data, would refuse the rest
	// after the steps before it have already saved.
	for name, value := range values {
		if command.EffectReadsCheckInput(world, capability.Effect, name) {
			declared[name] = value
		}
	}
	if len(declared) == 0 {
		return nil
	}
	return declared
}

// InputsNotReadByStep returns, for one capability, the supplied names it does
// not declare. It is the reader's side of declaredInputs: the run carries
// only what a step declares, so an answer that names the rest tells a caller
// which values their step will not use.
//
// An empty answer means every supplied name is declared, not that every declared
// input was given a value.
func InputsNotReadByStep(world ir.World, capability *semantic.Capability, values map[string]string) []string {
	if capability == nil || len(values) == 0 {
		return nil
	}
	declared := map[string]bool{}
	for _, input := range capability.Inputs {
		declared[string(input.Name)] = true
	}
	var notRead []string
	for name := range values {
		if !declared[name] && !command.EffectReadsCheckInput(world, capability.Effect, name) {
			notRead = append(notRead, name)
		}
	}
	sort.Strings(notRead)
	return notRead
}

// declaredCapabilityPointer returns the declaration of one capability, for a
// caller that needs the declaration itself rather than a copy.
func declaredCapabilityPointer(world ir.World, id core.CanonicalID) (*semantic.Capability, bool) {
	for i := range world.Semantics {
		for j := range world.Semantics[i].Capabilities {
			if world.Semantics[i].Capabilities[j].ID == id {
				return &world.Semantics[i].Capabilities[j], true
			}
		}
	}
	return nil, false
}
