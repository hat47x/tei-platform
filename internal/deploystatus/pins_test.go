package deploystatus_test

import (
	"strings"
	"testing"

	deploymentdurable "tei/internal/deployment/durable"
	"tei/internal/deploystatus"
)

// pinnedRun is the ready fixture with the implementation-set pins a phase-5 run
// records.
func pinnedRun(t *testing.T) deploymentdurable.Run {
	t.Helper()
	run := readyRun(t, mustID(t, "production"))
	run.PluginLockFingerprint = "lock-a"
	run.RuntimePolicyFingerprint = "policy-a"
	return run
}

// The same pins on both sides are no difference; a matching pin is not a right
// to resume.
func TestMatchingPinsAreNoDrift(t *testing.T) {
	run := pinnedRun(t)
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-a",
		RuntimePolicyFingerprint: "policy-a",
	})
	if !report.Checked || !report.RunPinned {
		t.Fatalf("report=%+v, want a checked pinned comparison", report)
	}
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none", report.Drifts)
	}
	if report.RunPluginLockFingerprint != "lock-a" || report.CurrentPluginLock != "lock-a" {
		t.Fatalf("report=%+v, want both lock fingerprints named", report)
	}
	remediation := deploystatus.SuggestPinRemediation(report, run)
	if len(remediation.Candidates) != 0 || len(remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want none", remediation)
	}
	if !strings.Contains(remediation.Note, "same pins") {
		t.Fatalf("note=%q, want the matching pins stated", remediation.Note)
	}
}

// A moved plugin lock is a difference with both fingerprints named, and the one
// candidate is to start a new run.
func TestAMovedPluginLockIsADrift(t *testing.T) {
	run := pinnedRun(t)
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-b",
		RuntimePolicyFingerprint: "policy-a",
	})
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != deploystatus.PinDriftPluginLockMoved {
		t.Fatalf("drifts=%+v, want one plugin-lock-pin-moved", report.Drifts)
	}
	if report.Drifts[0].Recorded != "lock-a" || report.Drifts[0].Current != "lock-b" {
		t.Fatalf("drift=%+v, want both fingerprints named", report.Drifts[0])
	}
	remediation := deploystatus.SuggestPinRemediation(report, run)
	if len(remediation.Candidates) != 1 || remediation.Candidates[0].Kind != deploystatus.PinRemediationStartNewRun {
		t.Fatalf("candidates=%+v, want one start-new-run candidate", remediation.Candidates)
	}
	if len(remediation.Candidates[0].Caveats) == 0 {
		t.Fatal("the candidate did not state what starting a new run does not establish")
	}
}

// The runtime policy can move independently of the plugin lock.
func TestAMovedRuntimePolicyIsADrift(t *testing.T) {
	run := pinnedRun(t)
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-a",
		RuntimePolicyFingerprint: "policy-b",
	})
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != deploystatus.PinDriftRuntimePolicyMoved {
		t.Fatalf("drifts=%+v, want one runtime-policy-pin-moved", report.Drifts)
	}
}

// An observation that was not made is not a match.
func TestAnUncheckedObservationIsNotAMatch(t *testing.T) {
	run := pinnedRun(t)
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{})
	if report.Checked {
		t.Fatal("the report claims a comparison that was not made")
	}
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none: not comparing is not a mismatch", report.Drifts)
	}
	if !strings.Contains(report.Note, "not a match") {
		t.Fatalf("note=%q, want the unchecked state stated", report.Note)
	}
	found := false
	for _, unchecked := range report.Unchecked {
		if strings.Contains(unchecked, "no plugin lock was supplied") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%v, want the missing current side named", report.Unchecked)
	}
	remediation := deploystatus.SuggestPinRemediation(report, run)
	if len(remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none from an unchecked comparison", remediation.Candidates)
	}
}

// A run that records no pin cannot be continued under the current declaration;
// the difference is named rather than read as "pinned to nothing".
func TestAnUnpinnedRunIsNamed(t *testing.T) {
	run := readyRun(t, mustID(t, "production"))
	run.FormatVersion = 3
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-a",
		RuntimePolicyFingerprint: "policy-a",
	})
	if report.RunPinned {
		t.Fatal("an unpinned run was reported as pinned")
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != deploystatus.PinDriftRunUnpinned {
		t.Fatalf("drifts=%+v, want one run-has-no-pins", report.Drifts)
	}
	remediation := deploystatus.SuggestPinRemediation(report, run)
	if len(remediation.Candidates) != 1 {
		t.Fatalf("candidates=%+v, want one new-run candidate", remediation.Candidates)
	}
}

// A pin mismatch turns a would-be dispatch or resume into "start a new run",
// because the deployment commands refuse to continue the pinned run.
func TestAPinMismatchReplacesContinuationSteps(t *testing.T) {
	env := configuredEnvironment(t)
	mismatch := deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-b",
		RuntimePolicyFingerprint: "policy-a",
	}

	dispatch := deploystatus.ReadWithPins(env, pinnedRun(t), mismatch)
	if dispatch.Step != deploystatus.StepStartNewRun {
		t.Fatalf("ready run: step=%q, want start-new-run (findings=%+v)", dispatch.Step, dispatch.Findings)
	}
	if dispatch.Pins == nil || len(dispatch.Pins.Drifts) != 1 {
		t.Fatalf("pins=%+v, want the plugin-lock drift", dispatch.Pins)
	}
	found := false
	for _, finding := range dispatch.Findings {
		if finding.Kind == deploystatus.FindingRunPinMismatch {
			found = true
		}
	}
	if !found {
		t.Fatalf("findings=%+v, want run-pin-mismatch", dispatch.Findings)
	}

	paused := pinnedRun(t)
	paused.Status = deploymentdurable.RunPaused
	paused.ReadyActions = nil
	status := deploystatus.ReadWithPins(env, paused, mismatch)
	if status.Step != deploystatus.StepStartNewRun {
		t.Fatalf("paused run: step=%q, want start-new-run", status.Step)
	}
}

// Recovery steps are not overridden: a recovery run may explicitly bind another
// implementation set, so the decision is the recovery decision, not a new run.
func TestAPinMismatchKeepsRecoverySteps(t *testing.T) {
	env := configuredEnvironment(t)
	run := pinnedRun(t)
	run.Status = deploymentdurable.RunNeedsRecovery
	run.ReadyActions = nil
	status := deploystatus.ReadWithPins(env, run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-b",
		RuntimePolicyFingerprint: "policy-a",
	})
	if status.Step != deploystatus.StepDecideRecovery {
		t.Fatalf("step=%q, want decide-recovery", status.Step)
	}
}

// A terminal run keeps its terminal step: there is nothing to continue.
func TestAPinMismatchOnATerminalRunKeepsNone(t *testing.T) {
	env := configuredEnvironment(t)
	run := pinnedRun(t)
	run.Status = deploymentdurable.RunSucceeded
	run.ReadyActions = nil
	status := deploystatus.ReadWithPins(env, run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-b",
		RuntimePolicyFingerprint: "policy-a",
	})
	if status.Step != deploystatus.StepNone {
		t.Fatalf("step=%q, want none", status.Step)
	}
}

// Without a current lock the read adds what it did not compare and changes no
// step.
func TestAnUncheckedPinReadAddsUncheckedAndChangesNoStep(t *testing.T) {
	env := configuredEnvironment(t)
	status := deploystatus.ReadWithPins(env, pinnedRun(t), deploystatus.PinObservation{})
	if status.Step != deploystatus.StepDispatch {
		t.Fatalf("step=%q, want dispatch-ready-commands", status.Step)
	}
	found := false
	for _, unchecked := range status.Unchecked {
		if strings.Contains(unchecked, "pinned implementation set") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%v, want the un-compared pins named", status.Unchecked)
	}
}

// Every drift receives exactly one remediation outcome.
func TestEveryPinDriftHasOneRemediationOutcome(t *testing.T) {
	run := pinnedRun(t)
	report := deploystatus.ComparePins(run, deploystatus.PinObservation{
		Checked:                  true,
		PluginLockFingerprint:    "lock-b",
		RuntimePolicyFingerprint: "policy-b",
	})
	if len(report.Drifts) != 2 {
		t.Fatalf("drifts=%+v, want the lock and policy movements", report.Drifts)
	}
	remediation := deploystatus.SuggestPinRemediation(report, run)
	if len(remediation.Candidates)+len(remediation.NotDerived) != len(report.Drifts) {
		t.Fatalf("candidates=%d notDerived=%d drifts=%d, want one outcome per drift",
			len(remediation.Candidates), len(remediation.NotDerived), len(report.Drifts))
	}
	outcomes := map[string]int{}
	for _, candidate := range remediation.Candidates {
		outcomes[string(candidate.DriftKind)]++
	}
	for _, underived := range remediation.NotDerived {
		outcomes[string(underived.DriftKind)]++
	}
	for _, drift := range report.Drifts {
		if outcomes[string(drift.Kind)] != 1 {
			t.Fatalf("drift %q has %d outcomes, want exactly one", drift.Kind, outcomes[string(drift.Kind)])
		}
	}
}

// The pin vocabulary is closed.
func TestThePinVocabularyIsClosed(t *testing.T) {
	driftKinds := []deploystatus.PinDriftKind{
		deploystatus.PinDriftPluginLockMoved,
		deploystatus.PinDriftRuntimePolicyMoved,
		deploystatus.PinDriftRunUnpinned,
	}
	seen := map[deploystatus.PinDriftKind]bool{}
	for _, kind := range driftKinds {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate pin drift kind %q", kind)
		}
		seen[kind] = true
	}
	remediationKinds := []deploystatus.PinRemediationKind{deploystatus.PinRemediationStartNewRun}
	seenRemediation := map[deploystatus.PinRemediationKind]bool{}
	for _, kind := range remediationKinds {
		if kind == "" || seenRemediation[kind] {
			t.Fatalf("invalid or duplicate pin remediation kind %q", kind)
		}
		seenRemediation[kind] = true
	}
}
