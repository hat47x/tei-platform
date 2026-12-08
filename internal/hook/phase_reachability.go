package hook

import (
	"sort"

	"tei/internal/core"
)

// PhaseReach is the answer to "can this Runner actually run the phases a
// declaration names?". It is read-only and reports gaps as answers, not errors.
//
// A phase the Runner cannot run is not a defect in the declaration. The
// declaration states what the Pattern wants; the Runner states what this build
// provides. The two are separate layers, which is why this check is not part of
// `tei validate`: teaching validation to read the composition would make it
// depend on which plugins happen to be installed.
type PhaseReach struct {
	// Declared is every phase the pattern's hooks name, sorted. A pattern with
	// no hooks declares none.
	Declared []string
	// Runnable is the declared phases this Runner has an implementation for.
	Runnable []string
	// Unrunnable is the declared phases this Runner has no implementation for.
	// A Runner missing every phase has the whole declaration here; that is an
	// answer about this composition, not a failure.
	Unrunnable []string
	// Implementation is the number of distinct implementations the Runner
	// configures. Zero means it configured none, so every phase is Unrunnable
	// for want of any implementation rather than for want of the right one.
	Implementation int
}

// PhaseReachOf reports which phases the Runner can run for one pattern.
//
// The pattern is resolved the same way RunSequence resolves it: by application
// and pattern id inside the Runner's World. A pattern with no interaction, or
// one that is not a record pattern, has no phases to reach and reports an empty
// Declared list; it is not an error here, because the caller asked about
// reachability, not about whether the pattern is runnable at all.
//
// An unsupported phase name is reported under Unrunnable. It is already refused
// by `tei validate` and by RunSequence; this check repeats it so a reader of the
// reach report is not told a phase is reachable when the runner would refuse it.
func (r Runner) PhaseReachOf(applicationID, patternID core.CanonicalID) PhaseReach {
	var reach PhaseReach
	declared := map[string]bool{}
	for i := range r.World.Applications {
		if r.World.Applications[i].ID != applicationID {
			continue
		}
		for j := range r.World.Applications[i].Patterns {
			pattern := &r.World.Applications[i].Patterns[j]
			if pattern.ID != patternID || pattern.Interaction == nil {
				continue
			}
			for _, hook := range pattern.Interaction.Hooks {
				declared[hook.Phase] = true
			}
		}
	}
	for phase := range declared {
		reach.Declared = append(reach.Declared, phase)
	}
	sort.Strings(reach.Declared)
	reach.Implementation = len(r.ConfiguredImplementations())
	for _, phase := range reach.Declared {
		// A phase the order does not name is refused by RunSequence, so the
		// reach report must not call it reachable just because an
		// implementation exists for every phase. knownPhase is the same test
		// the runner uses.
		if knownPhase(phase) && reach.Implementation > 0 && r.implementationFor(phase) != nil {
			reach.Runnable = append(reach.Runnable, phase)
			continue
		}
		reach.Unrunnable = append(reach.Unrunnable, phase)
	}
	return reach
}

// Complete reports whether every declared phase has an implementation. A
// declaration with no phases is complete: there is nothing this Runner fails to
// run. Callers that treat an empty declaration as "nothing to check" read this
// rather than len(Unrunnable) == 0 on a nil slice.
func (p PhaseReach) Complete() bool {
	return len(p.Unrunnable) == 0
}
