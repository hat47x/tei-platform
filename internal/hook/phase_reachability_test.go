package hook

import (
	"context"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// phaseReachWorld is one record pattern whose hooks name the given phases.
func phaseReachWorld(phases ...string) (ir.World, core.CanonicalID, core.CanonicalID) {
	hooks := make([]application.Hook, 0, len(phases))
	for _, phase := range phases {
		hooks = append(hooks, application.Hook{Phase: phase})
	}
	return sequenceWorld(hooks...), "order_entry", "order_entry.order_record"
}

// reachImplementation answers every phase, so a Runner configured with it can
// run whatever the declaration names.
type reachImplementation struct{}

func (reachImplementation) Run(context.Context, Invocation) error { return nil }

// A declared phase the Runner has an implementation for is Runnable. This is the
// case the check must not report as a gap, or every configured Runner would look
// broken.
func TestPhaseReachOfReportsConfiguredPhasesAsRunnable(t *testing.T) {
	world, app, pattern := phaseReachWorld("before-update", "after-update")
	runner := Runner{World: world, Implementation: reachImplementation{}}
	reach := runner.PhaseReachOf(app, pattern)
	if !reach.Complete() {
		t.Fatalf("unrunnable=%v, want none", reach.Unrunnable)
	}
	if len(reach.Runnable) != 2 || len(reach.Declared) != 2 {
		t.Fatalf("declared=%v runnable=%v", reach.Declared, reach.Runnable)
	}
	if reach.Implementation != 1 {
		t.Fatalf("implementation=%d, want 1", reach.Implementation)
	}
}

// A declared phase with no implementation is Unrunnable. It is an answer about
// this Runner, not an error about the declaration.
func TestPhaseReachOfReportsAMissingImplementation(t *testing.T) {
	world, app, pattern := phaseReachWorld("before-update", "after-update")
	runner := Runner{World: world}
	reach := runner.PhaseReachOf(app, pattern)
	if reach.Complete() {
		t.Fatal("a Runner with no implementation reported complete")
	}
	if len(reach.Unrunnable) != 2 {
		t.Fatalf("unrunnable=%v, want both phases", reach.Unrunnable)
	}
	if reach.Implementation != 0 {
		t.Fatalf("implementation=%d, want 0", reach.Implementation)
	}
}

// A phase the PhaseOrder does not name is refused at run time, so the reach
// report must not call it reachable just because an implementation exists.
func TestPhaseReachOfKeepsAnUnsupportedPhaseUnrunnable(t *testing.T) {
	world, app, pattern := phaseReachWorld("before-update", "before-teatime")
	runner := Runner{World: world, Implementation: reachImplementation{}}
	reach := runner.PhaseReachOf(app, pattern)
	if reach.Complete() {
		t.Fatal("an unsupported phase was reported reachable")
	}
	if len(reach.Unrunnable) != 1 || reach.Unrunnable[0] != "before-teatime" {
		t.Fatalf("unrunnable=%v, want before-teatime", reach.Unrunnable)
	}
}

// ByPhase gives one phase its own implementation. A phase named there is
// reachable even when the Runner has no implementation for the others.
func TestPhaseReachOfReadsPerPhaseImplementations(t *testing.T) {
	world, app, pattern := phaseReachWorld("before-update", "after-update")
	runner := Runner{
		World:   world,
		ByPhase: map[string]Implementation{"before-update": reachImplementation{}},
	}
	reach := runner.PhaseReachOf(app, pattern)
	if len(reach.Runnable) != 1 || reach.Runnable[0] != "before-update" {
		t.Fatalf("runnable=%v, want before-update only", reach.Runnable)
	}
	if len(reach.Unrunnable) != 1 || reach.Unrunnable[0] != "after-update" {
		t.Fatalf("unrunnable=%v, want after-update", reach.Unrunnable)
	}
	if reach.Implementation != 1 {
		t.Fatalf("implementation=%d, want 1 distinct", reach.Implementation)
	}
}

// A pattern that declares no hook has nothing to reach. An empty declaration is
// complete: the Runner does not fail to run a phase nobody asked for.
func TestPhaseReachOfTreatsNoDeclarationAsComplete(t *testing.T) {
	world, app, pattern := phaseReachWorld()
	runner := Runner{World: world}
	reach := runner.PhaseReachOf(app, pattern)
	if !reach.Complete() {
		t.Fatalf("unrunnable=%v, want none", reach.Unrunnable)
	}
	if len(reach.Declared) != 0 {
		t.Fatalf("declared=%v, want none", reach.Declared)
	}
}

// An unknown pattern reports nothing and is not an error. The caller asked about
// reachability of a pattern that is not there; RunSequence is what reports that.
func TestPhaseReachOfAnUnknownPatternIsEmpty(t *testing.T) {
	world, app, _ := phaseReachWorld("before-update")
	runner := Runner{World: world, Implementation: reachImplementation{}}
	reach := runner.PhaseReachOf(app, "order_entry.no_such_pattern")
	if len(reach.Declared) != 0 || !reach.Complete() {
		t.Fatalf("reach=%+v, want an empty complete answer", reach)
	}
}

// The declared list is sorted so two reads of the same World explain themselves
// the same way.
func TestPhaseReachOfSortsTheDeclaredPhases(t *testing.T) {
	world, app, pattern := phaseReachWorld("before-update", "after-create", "before-read")
	runner := Runner{World: world, Implementation: reachImplementation{}}
	reach := runner.PhaseReachOf(app, pattern)
	want := []string{"after-create", "before-read", "before-update"}
	if len(reach.Declared) != len(want) {
		t.Fatalf("declared=%v, want %v", reach.Declared, want)
	}
	for i := range want {
		if reach.Declared[i] != want[i] {
			t.Fatalf("declared=%v, want %v", reach.Declared, want)
		}
	}
}
