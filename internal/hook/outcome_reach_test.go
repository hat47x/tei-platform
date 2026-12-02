package hook

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"tei/internal/core"
)

// testNamer is an implementation that reports whatever names it is given, so a
// test can state exactly which vocabulary names this configuration can reach.
type testNamer struct {
	names []string
}

func (n testNamer) Run(context.Context, Invocation) error { return nil }

func (n testNamer) DeclarableOutcomes() []string { return n.names }

// pointerNamer is a comparable implementation, so a runner can tell that the same
// value used for two phases is one implementation.
type pointerNamer struct {
	names []string
}

func (n *pointerNamer) Run(context.Context, Invocation) error { return nil }

func (n *pointerNamer) DeclarableOutcomes() []string { return n.names }

// silentImplementation stands for an implementation that does not say which
// outcomes it can name. It must count as "did not answer", not as "names none".
type silentImplementation struct{}

func (silentImplementation) Run(context.Context, Invocation) error { return nil }

// The reach answer separates the vocabulary into the names this configuration
// can actually report and the names it cannot. The second list is an answer, not
// a failure: the vocabulary is an upper bound on names a hook may report.
func TestVocabularyReachOfSeparatesReachableFromUnreachable(t *testing.T) {
	reach, err := VocabularyReachOf(testNamer{names: []string{OutcomeUnmet, OutcomeValueRejected}})
	if err != nil {
		t.Fatalf("reach returned an error for a vocabulary subset: %v", err)
	}
	if want := []string{OutcomeUnmet, OutcomeValueRejected}; !equalStrings(reach.Reachable, want) {
		t.Fatalf("reachable=%v, want %v", reach.Reachable, want)
	}
	wantUnreachable := []string{"not-found", "already-exists", "rule-rejected", "undeclared"}
	if !equalStrings(reach.Unreachable, wantUnreachable) {
		t.Fatalf("unreachable=%v, want %v", reach.Unreachable, wantUnreachable)
	}
	if reach.Namers != 1 || reach.Silent != 0 {
		t.Fatalf("namers=%d silent=%d, want 1 and 0", reach.Namers, reach.Silent)
	}
}

// Every vocabulary name reported means nothing is unreachable. An empty
// Unreachable list is allowed; it is not a pass condition anywhere.
func TestVocabularyReachOfReportsEveryNameWhenAllAreNamed(t *testing.T) {
	reach, err := VocabularyReachOf(testNamer{names: append([]string(nil), NotSatisfiedOutcomes...)})
	if err != nil {
		t.Fatalf("reach returned an error: %v", err)
	}
	if len(reach.Unreachable) != 0 {
		t.Fatalf("unreachable=%v, want none", reach.Unreachable)
	}
	if !equalStrings(reach.Reachable, NotSatisfiedOutcomes) {
		t.Fatalf("reachable=%v, want the whole vocabulary", reach.Reachable)
	}
}

// The whole point of this inspection: adding a name to the vocabulary without an
// implementation that reports it must be visible. Before this check existed the
// vocabulary could grow while nothing could ever report the new name.
func TestVocabularyReachOfExposesANameAddedWithoutAnImplementation(t *testing.T) {
	original := append([]string(nil), NotSatisfiedOutcomes...)
	t.Cleanup(func() { NotSatisfiedOutcomes = original })

	NotSatisfiedOutcomes = append(append([]string(nil), original...), "never-reported")
	reach, err := VocabularyReachOf(testNamer{names: []string{OutcomeUnmet}})
	if err != nil {
		t.Fatalf("an unreachable name was reported as an error: %v", err)
	}
	if !contains(reach.Unreachable, "never-reported") {
		t.Fatalf("unreachable=%v, want it to name never-reported", reach.Unreachable)
	}
}

// An implementation that names a name the vocabulary does not hold is a
// configuration error, and it is caught before execution instead of at run time
// as HOOK_OUTCOME_UNDECLARED.
func TestVocabularyReachOfRefusesANameOutsideTheVocabulary(t *testing.T) {
	_, err := VocabularyReachOf(testNamer{names: []string{"valueRejected"}})
	if err == nil {
		t.Fatal("a name outside the vocabulary was accepted")
	}
	var hookErr *Error
	if !errors.As(err, &hookErr) || hookErr.Code != "HOOK_OUTCOME_UNDECLARED" {
		t.Fatalf("error=%v, want HOOK_OUTCOME_UNDECLARED", err)
	}
	if !strings.Contains(err.Error(), "valueRejected") {
		t.Fatalf("error=%v, want it to name the offending outcome", err)
	}
}

// An implementation that does not answer is counted as silent. It must not drag
// its names into Unreachable as if it had said it cannot report them.
func TestVocabularyReachOfCountsSilentImplementations(t *testing.T) {
	reach, err := VocabularyReachOf(silentImplementation{}, testNamer{names: []string{OutcomeUnmet}})
	if err != nil {
		t.Fatalf("reach returned an error: %v", err)
	}
	if reach.Silent != 1 || reach.Namers != 1 {
		t.Fatalf("namers=%d silent=%d, want 1 and 1", reach.Namers, reach.Silent)
	}
	if !contains(reach.Reachable, OutcomeUnmet) {
		t.Fatalf("reachable=%v, want it to hold %s", reach.Reachable, OutcomeUnmet)
	}
}

// When nobody answers, Unreachable means "nobody said", not "nobody can". The
// two readings must stay distinguishable so a check does not fail a
// configuration that simply has not been annotated yet.
func TestVocabularyReachOfWithoutNamersReportsEverythingUnanswered(t *testing.T) {
	reach, err := VocabularyReachOf(silentImplementation{})
	if err != nil {
		t.Fatalf("reach returned an error: %v", err)
	}
	if reach.Namers != 0 || reach.Silent != 1 {
		t.Fatalf("namers=%d silent=%d, want 0 and 1", reach.Namers, reach.Silent)
	}
	if !equalStrings(reach.Unreachable, NotSatisfiedOutcomes) {
		t.Fatalf("unreachable=%v, want the whole vocabulary", reach.Unreachable)
	}
}

// The reference rule names only two outcomes. This pins that fact so a change
// that widens what the reference reports must also update the vocabulary
// view deliberately, rather than by accident.
func TestReferenceRuleDeclaresTheOutcomesItActuallyNames(t *testing.T) {
	rule := ReferenceRule{
		Required: []core.CanonicalID{"sales.order.status"},
		Positive: []core.CanonicalID{"sales.order.quantity"},
	}
	declared := rule.DeclarableOutcomes()
	sort.Strings(declared)
	want := []string{OutcomeUnmet, OutcomeValueRejected}
	sort.Strings(want)
	if !equalStrings(declared, want) {
		t.Fatalf("declared=%v, want %v", declared, want)
	}
	// Every declared name must be in the vocabulary, or execution would refuse it.
	for _, name := range declared {
		if !vocabularyHolds(name) {
			t.Fatalf("%s is not in NotSatisfiedOutcomes", name)
		}
	}
}

// A runner collects the implementations it actually configures, per phase and
// overall. A comparable implementation used for both is counted once.
func TestRunnerConfiguredImplementationsDeduplicates(t *testing.T) {
	shared := &pointerNamer{names: []string{OutcomeUnmet}}
	runner := Runner{
		Implementation: shared,
		ByPhase: map[string]Implementation{
			"before-read":  shared,
			"after-create": &pointerNamer{names: []string{OutcomeValueRejected}},
		},
	}
	implementations := runner.ConfiguredImplementations()
	if len(implementations) != 2 {
		t.Fatalf("implementations=%d, want 2 distinct", len(implementations))
	}
	reach, err := runner.VocabularyReachOfRunner()
	if err != nil {
		t.Fatalf("reach returned an error: %v", err)
	}
	if !equalStrings(reach.Reachable, []string{OutcomeUnmet, OutcomeValueRejected}) {
		t.Fatalf("reachable=%v, want both reported names", reach.Reachable)
	}
}

// An implementation that holds a slice cannot be compared, so the same value used
// twice is not detected as one. That must not panic, and it must not change which
// names are reachable: the names form a set.
func TestRunnerConfiguredImplementationsToleratesUncomparableValues(t *testing.T) {
	shared := testNamer{names: []string{OutcomeUnmet}}
	runner := Runner{
		Implementation: shared,
		ByPhase:        map[string]Implementation{"before-read": shared},
	}
	implementations := runner.ConfiguredImplementations()
	if len(implementations) != 2 {
		t.Fatalf("implementations=%d, want both appearances kept", len(implementations))
	}
	reach, err := runner.VocabularyReachOfRunner()
	if err != nil {
		t.Fatalf("reach returned an error: %v", err)
	}
	if !equalStrings(reach.Reachable, []string{OutcomeUnmet}) {
		t.Fatalf("reachable=%v, want %s once", reach.Reachable, OutcomeUnmet)
	}
	if reach.Namers != 2 {
		t.Fatalf("namers=%d, want 2 appearances", reach.Namers)
	}
}

// The reachable set is pinned here, not because unreachable names are a failure,
// but because the set changing must be deliberate. When an implementation starts
// naming a further outcome, this test fails until the new pair is recorded: that
// is the moment to check that the vocabulary and the implementation grew
// together instead of one of them drifting.
//
// This is the check that runs in CI. `VocabularyReachOf` itself reports the two
// lists and never fails; the pinning lives here, where the change is reviewed.
func TestVocabularyReachPinsTheCurrentPairing(t *testing.T) {
	// The implementations this repository actually ships, as a reader of the
	// package would find them. A new implementation that names outcomes belongs
	// in this list.
	reach, err := VocabularyReachOf(ReferenceRule{})
	if err != nil {
		t.Fatalf("the shipped implementations declare a name outside the vocabulary: %v", err)
	}
	if want := []string{OutcomeUnmet, OutcomeValueRejected}; !equalStrings(reach.Reachable, want) {
		t.Fatalf("reachable=%v, want %v.\nIf an implementation began naming a further outcome, add it here and confirm the vocabulary grew on purpose.",
			reach.Reachable, want)
	}
	wantUnreachable := []string{"not-found", "already-exists", "rule-rejected", "undeclared"}
	if !equalStrings(reach.Unreachable, wantUnreachable) {
		t.Fatalf("unreachable=%v, want %v.\nIf a name was removed from the vocabulary or gained an implementation, record it here.",
			reach.Unreachable, wantUnreachable)
	}
}

// A phase implementation the runner would refuse at run time (an unsupported
// phase) is not silently ignored by the reach check either: only PhaseOrder keys
// are collected, so an unlisted phase contributes nothing.
func TestRunnerReachIgnoresAPhaseOutsideTheOrder(t *testing.T) {
	runner := Runner{
		ByPhase: map[string]Implementation{
			"before-read": testNamer{names: []string{OutcomeUnmet}},
			"never-runs":  testNamer{names: []string{"invented"}},
		},
	}
	if _, err := runner.VocabularyReachOfRunner(); err != nil {
		t.Fatalf("an unlisted phase leaked an undeclared name into the check: %v", err)
	}
}

func vocabularyHolds(name string) bool {
	for _, declared := range NotSatisfiedOutcomes {
		if declared == name {
			return true
		}
	}
	return false
}

func contains(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
