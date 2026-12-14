package execution

import (
	"context"
	"fmt"

	"tei/internal/command"
	"tei/internal/core"
)

// LifecycleLookup is the lookup a resolver uses to decide whether an earlier
// attempt's effect landed.
//
// It is a narrow seam on purpose. The command lifecycle already answers the
// question for every command it has recorded: `observed` means the outcome is
// known, `dispatched` means it was sent but not watched, and `unknown` means the
// outcome cannot be told. A resolver needs exactly one of those three answers
// per operation, so that is all it asks for.
type LifecycleLookup interface {
	// Attempt returns the recorded attempt for a command identity.
	Attempt(commandID string) (command.Attempt, bool)
}

// CommandIDFor names the command identity an operation ran under.
//
// A run plan names capabilities, while the lifecycle records commands. The
// mapping between them is a caller's business: the run key, the operation
// identity, or anything else that makes one command per operation. This
// function is that mapping, supplied by the caller, so this package does not
// invent one.
type CommandIDFor func(operation core.CanonicalID) string

// ResolveFromLifecycle builds a StepResolver that reads the command lifecycle.
//
// The three lifecycle stages map onto the three answers, and the mapping is the
// point:
//
//   - `observed` with a committed outcome: the effect landed. The step is
//     settled and must not run again.
//   - `observed` with any other outcome: the business refused it or the write
//     did not happen. There is no applied effect to avoid duplicating, so the
//     step may run again in this attempt.
//   - `dispatched` or `unknown`: the outcome cannot be told. The answer is
//     an error, and the run blocks with the resolver's own words (#6962 C4).
//
// A command the lifecycle has never seen is `not-applied`: nothing was sent,
// so there is no effect to duplicate. That is the one case where the resolver
// may let the step run again.
//
// A missing command identity is an error rather than an answer. Without it
// there is nothing to look up, and answering "not applied" would release a
// write on the strength of a name that was never recorded.
func ResolveFromLifecycle(lookup LifecycleLookup, commandIDFor CommandIDFor) StepResolver {
	return func(_ context.Context, operation core.CanonicalID) (Resolution, error) {
		if lookup == nil || commandIDFor == nil {
			return "", fmt.Errorf("no command lifecycle is configured")
		}
		commandID := commandIDFor(operation)
		if commandID == "" {
			return "", fmt.Errorf("operation %s has no command identity to look up", operation)
		}
		attempt, found := lookup.Attempt(commandID)
		if !found {
			// The lifecycle has no record of this command, so nothing was sent
			// under it. There is no effect to duplicate.
			return ResolutionNotApplied, nil
		}
		switch attempt.Stage {
		case command.StageObserved:
			if attempt.Outcome == command.OutcomeCommitted {
				return ResolutionApplied, nil
			}
			// The attempt was observed and its outcome was not a commit: the
			// business refused it or the write did not happen. Either way there
			// is no applied effect to avoid duplicating.
			return ResolutionNotApplied, nil
		case command.StageDispatched, command.StageUnknown:
			// C4: "dispatched but not watched" and "unknown" are both cases the
			// lookup cannot decide. The answer is an error, and the run blocks
			// with the resolver's own words instead of a second word that means
			// the same thing.
			return "", fmt.Errorf("the lifecycle cannot say whether the effect of %s landed", operation)
		default:
			return "", fmt.Errorf("command %s has an unreadable lifecycle stage %q", commandID, attempt.Stage)
		}
	}
}
