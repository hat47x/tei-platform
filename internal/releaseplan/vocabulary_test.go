package releaseplan

import "testing"

// The lists are quoted by validation diagnostics (#4094).
func TestReleaseplanVocabularyListsMatchValid(t *testing.T) {
	phases := []Phase{PhaseExpand, PhasePopulate, PhaseTransition, PhaseRollout, PhaseContract, PhaseVerify, PhaseOther}
	if len(phases) != len(Phases) {
		t.Fatalf("Phases has %d entries but %d are declared", len(Phases), len(phases))
	}
	for _, v := range Phases {
		if !v.Valid() {
			t.Errorf("Phases lists %q but Valid() rejects it", v)
		}
	}
	for _, bad := range []Phase{"", "Expand", "drain"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted phase %q", bad)
		}
	}

	strategies := []RolloutStrategy{RolloutDirect, RolloutCanary, RolloutBlueGreen, RolloutGradual}
	if len(strategies) != len(RolloutStrategies) {
		t.Fatalf("RolloutStrategies has %d entries but %d are declared", len(RolloutStrategies), len(strategies))
	}
	for _, v := range RolloutStrategies {
		if !v.Valid() {
			t.Errorf("RolloutStrategies lists %q but Valid() rejects it", v)
		}
	}
	// The empty strategy means "not declared" and is accepted, but it must not be
	// listed: a diagnostic should not tell an author to write an empty value.
	if !RolloutStrategy("").Valid() {
		t.Error("the empty rollout strategy must stay valid")
	}
	for _, v := range RolloutStrategies {
		if v == "" {
			t.Error("the empty rollout strategy must not appear in RolloutStrategies")
		}
	}
	for _, bad := range []RolloutStrategy{"Canary", "wave"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted rollout strategy %q", bad)
		}
	}

	steps := []StepKind{StepDatabaseRelease, StepApplicationRelease, StepApplicationRetire, StepDatabaseGate}
	if len(steps) != len(StepKinds) {
		t.Fatalf("StepKinds has %d entries but %d are declared", len(StepKinds), len(steps))
	}
	for _, v := range StepKinds {
		if !v.Valid() {
			t.Errorf("StepKinds lists %q but Valid() rejects it", v)
		}
	}
	for _, bad := range []StepKind{"", "Database-Release", "gate"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted step kind %q", bad)
		}
	}
}

// A change classification is a phase name, so it is quoted the same way a
// phase is. The mapping is pinned here rather than derived, so a change to one
// side without the other fails.
func TestChangeClassificationsMapToReleasePhases(t *testing.T) {
	classes := []ChangeClassification{ChangeClassExpand, ChangeClassPopulate, ChangeClassContract, ChangeClassUndetermined}
	if len(classes) != len(ChangeClassifications) {
		t.Fatalf("ChangeClassifications has %d entries but %d are declared", len(ChangeClassifications), len(classes))
	}
	want := map[ChangeClassification]Phase{
		ChangeClassExpand:       PhaseExpand,
		ChangeClassPopulate:     PhasePopulate,
		ChangeClassContract:     PhaseContract,
		ChangeClassUndetermined: PhaseOther,
	}
	for _, c := range ChangeClassifications {
		if !c.Valid() {
			t.Errorf("ChangeClassifications lists %q but Valid() rejects it", c)
		}
		phase, ok := want[c]
		if !ok {
			t.Fatalf("classification %q has no expected phase in this test", c)
		}
		if got := c.Phase(); got != phase {
			t.Errorf("%q.Phase()=%q, want %q", c, got, phase)
		}
		if !phase.Valid() {
			t.Errorf("%q.Phase() returned %q, which is not a release phase", c, phase)
		}
		// An undetermined change must not be filed under a phase an operator
		// would read as "safe to apply now".
		if c == ChangeClassUndetermined && phase != PhaseOther {
			t.Errorf("undetermined change mapped to %q instead of a neutral phase", phase)
		}
	}
	for _, bad := range []ChangeClassification{"", "Expand", "backfill", "transition"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted change classification %q", bad)
		}
		if got := bad.Phase(); got != PhaseOther {
			t.Errorf("invalid classification %q mapped to %q; it must stay neutral", bad, got)
		}
	}
}
