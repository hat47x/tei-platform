package execution_test

import (
	"context"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
)

// lifecycleLookup is a LifecycleLookup over a fixed set of attempts.
type lifecycleLookup map[string]command.Attempt

func (l lifecycleLookup) Attempt(commandID string) (command.Attempt, bool) {
	attempt, found := l[commandID]
	return attempt, found
}

// commandID maps every operation to one command identity, so a test can say
// which command the lookup should answer about.
func commandID(_ core.CanonicalID) string { return "cmd-1" }

// TestTheLifecycleSaysTheEffectLanded is the applied case: the command was
// observed and committed, so the step must not run again.
func TestTheLifecycleSaysTheEffectLanded(t *testing.T) {
	lookup := lifecycleLookup{"cmd-1": {
		CommandID:  "cmd-1",
		Owner:      "owner",
		Generation: 1,
		Stage:      command.StageObserved,
		Outcome:    command.OutcomeCommitted,
	}}
	resolver := execution.ResolveFromLifecycle(lookup, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionApplied {
		t.Fatalf("outcome=%q; a committed command means the effect landed", outcome)
	}
}

// TestTheLifecycleSaysTheEffectWasRefused is the not-applied case: the command
// was observed but its outcome was not a commit.
func TestTheLifecycleSaysTheEffectWasRefused(t *testing.T) {
	lookup := lifecycleLookup{"cmd-1": {
		CommandID:  "cmd-1",
		Owner:      "owner",
		Generation: 1,
		Stage:      command.StageObserved,
		Outcome:    command.OutcomeRejected,
	}}
	resolver := execution.ResolveFromLifecycle(lookup, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionNotApplied {
		t.Fatalf("outcome=%q; a refused command left no applied effect", outcome)
	}
}

// TestAnInFlightCommandIsUnknown is the case that must not unlock a write: the
// command was sent but nobody watched what happened.
func TestAnInFlightCommandIsUnknown(t *testing.T) {
	lookup := lifecycleLookup{"cmd-1": {
		CommandID:  "cmd-1",
		Owner:      "owner",
		Generation: 1,
		Stage:      command.StageDispatched,
	}}
	resolver := execution.ResolveFromLifecycle(lookup, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionUnknown {
		t.Fatalf("outcome=%q; an in-flight command is neither applied nor not applied", outcome)
	}
}

// TestAnUnknownCommandIsUnknown is the lifecycle's own "cannot tell" stage.
func TestAnUnknownCommandIsUnknown(t *testing.T) {
	lookup := lifecycleLookup{"cmd-1": {
		CommandID:  "cmd-1",
		Owner:      "owner",
		Generation: 2,
		Stage:      command.StageUnknown,
	}}
	resolver := execution.ResolveFromLifecycle(lookup, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionUnknown {
		t.Fatalf("outcome=%q; an unknown outcome cannot be released", outcome)
	}
}

// TestACommandTheLifecycleNeverSawIsNotApplied is the one case that may let a
// step run again: nothing was sent under that command, so there is no effect to
// duplicate.
func TestACommandTheLifecycleNeverSawIsNotApplied(t *testing.T) {
	resolver := execution.ResolveFromLifecycle(lifecycleLookup{}, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionNotApplied {
		t.Fatalf("outcome=%q; a command that was never sent has no effect to duplicate", outcome)
	}
}

// TestAMissingCommandIdentityIsAnError keeps a missing name from releasing a
// write: with nothing to look up, the answer must not be "not applied".
func TestAMissingCommandIdentityIsAnError(t *testing.T) {
	lookup := lifecycleLookup{"cmd-1": {CommandID: "cmd-1", Stage: command.StageObserved, Outcome: command.OutcomeCommitted}}
	resolver := execution.ResolveFromLifecycle(lookup, func(core.CanonicalID) string { return "" })
	outcome, err := resolver(context.Background(), "sales.close")
	if err == nil {
		t.Fatalf("a missing command identity was accepted: outcome=%q", outcome)
	}
	if outcome != execution.ResolutionUnknown {
		t.Fatalf("outcome=%q; an error must not read as an answer", outcome)
	}
}

// TestTheResolverNeedsALifecycle makes the missing configuration an error
// rather than a silent "not applied".
func TestTheResolverNeedsALifecycle(t *testing.T) {
	resolver := execution.ResolveFromLifecycle(nil, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err == nil {
		t.Fatalf("a resolver without a lifecycle was accepted: outcome=%q", outcome)
	}
}

// TestTheResolverRunsTheRealLifecycle closes the loop against the real type, so
// the seam is proven against the implementation it will be used with.
func TestTheResolverRunsTheRealLifecycle(t *testing.T) {
	lifecycle := command.NewLifecycle()
	if _, err := lifecycle.Dispatch("cmd-1", "owner", 1); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	resolver := execution.ResolveFromLifecycle(lifecycle, commandID)
	outcome, err := resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionUnknown {
		t.Fatalf("outcome=%q; a dispatched command is in flight", outcome)
	}
	if err := lifecycle.Observe("cmd-1", "owner", 1, command.OutcomeCommitted); err != nil {
		t.Fatalf("observe: %v", err)
	}
	outcome, err = resolver(context.Background(), "sales.close")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if outcome != execution.ResolutionApplied {
		t.Fatalf("outcome=%q; an observed commit means the effect landed", outcome)
	}
}
