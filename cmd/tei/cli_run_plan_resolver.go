package main

import (
	"fmt"
	"strings"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
)

// runPlanResolver builds the resolver the preflight uses to answer what a
// lookup of an unresolved operation would conclude. The state file is named by
// -lifecycle and read the way Load captured it; a file changed on disk after
// Load cannot change what the lookup answers.
//
// Without -lifecycle the resolver is nil, and the preflight keeps the older
// behaviour: such operations stay blocked and the answer says a lookup is
// needed. The lookup reads, never writes, so the preflight's own authority
// limits stay true.
//
// The command identity is the operation itself: a plan names capabilities, and
// the lifecycle records one command per capability the plan runs. A caller
// that records commands under another name sees every lookup fail, which is
// the visible signal that the two sides do not agree — not a silent "not
// applied".
func runPlanResolver(lifecyclePath string) execution.StepResolver {
	if strings.TrimSpace(lifecyclePath) == "" {
		return nil
	}
	store, err := command.OpenDurableLifecycle(lifecyclePath)
	if err != nil {
		// A state file that cannot be read is a real problem, but the answer
		// belongs in the preflight's report, where the operation it affects is
		// named. Returning a resolver that always fails keeps that shape: every
		// unresolved operation is reported blocked, with this cause in its
		// detail.
		return execution.ResolveFromLifecycle(
			failingLifecycleLookup{reason: fmt.Sprintf("-lifecycle %s: %v", lifecyclePath, err)},
			func(core.CanonicalID) string { return "cmd" })
	}
	return execution.ResolveFromLifecycle(store, func(operation core.CanonicalID) string {
		return string(operation)
	})
}

// failingLifecycleLookup is a LifecycleLookup that cannot read anything. It
// exists so a broken state file becomes a reported lookup failure instead of a
// silent "not applied".
type failingLifecycleLookup struct {
	reason string
}

func (f failingLifecycleLookup) Attempt(string) (command.Attempt, bool) {
	return command.Attempt{}, false
}
