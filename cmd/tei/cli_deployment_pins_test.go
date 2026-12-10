package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/deploystatus"
)

// referencePinInputs names the reference Workspace, its lock and its run: the
// same three inputs the deployment commands use.
func referencePinInputs(t *testing.T) (workspace, lock, runPath string) {
	t.Helper()
	root := testRepositoryRoot(t)
	return filepath.Join(root, "reference", "workspace"),
		filepath.Join(root, "reference", "workspace", ".tei", "plugin-lock.json"),
		filepath.Join(root, "reference", "order_rollout.durable-run.m0.21.start.json")
}

// currentPinFingerprints resolves the current declaration's fingerprints through
// the same helper the deployment commands use, so the test's expectation is not
// copied from the command's output.
func currentPinFingerprints(t *testing.T, workspace, lock string) (string, string) {
	t.Helper()
	world, err := loadWorld("", workspace)
	if err != nil {
		t.Fatal(err)
	}
	lockFingerprint, policyFingerprint, err := runtimeFingerprintsForEnvironment(world, lock, core.MustCanonicalID("production"))
	if err != nil {
		t.Fatal(err)
	}
	return lockFingerprint, policyFingerprint
}

// referenceRunPins reads the run's recorded pins from the fixture.
func referenceRunPins(t *testing.T, runPath string) (string, string) {
	t.Helper()
	raw, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatal(err)
	}
	var run struct {
		PluginLockFingerprint    string `json:"pluginLockFingerprint"`
		RuntimePolicyFingerprint string `json:"runtimePolicyFingerprint"`
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	return run.PluginLockFingerprint, run.RuntimePolicyFingerprint
}

// writeRunWithPins copies the reference run, replacing its pins with the values
// under test.
func writeRunWithPins(t *testing.T, runPath, lockFingerprint, policyFingerprint string) string {
	t.Helper()
	raw, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatal(err)
	}
	var run map[string]any
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	run["pluginLockFingerprint"] = lockFingerprint
	run["runtimePolicyFingerprint"] = policyFingerprint
	encoded, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "run.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The declaration's current pins are compared with the run's recorded ones. The
// expected differences are computed here from the fixture and the current
// declaration, so a mismatch report is judged against both inputs.
func TestDeploymentStatusComparesRunPinsWithTheCurrentLock(t *testing.T) {
	workspace, lock, runPath := referencePinInputs(t)
	currentLock, currentPolicy := currentPinFingerprints(t, workspace, lock)
	runLock, runPolicy := referenceRunPins(t, runPath)
	if runLock == currentLock && runPolicy == currentPolicy {
		t.Skip("the reference run already records the current declaration's pins; the drift fixture would have no difference")
	}

	envelope, code := runDeploymentStatus(t,
		"-workspace", workspace,
		"-environment", "production",
		"-run", runPath,
		"-plugin-lock", lock)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Status == nil || report.Status.Pins == nil {
		t.Fatal("the run's pins were not compared")
	}
	pins := report.Status.Pins
	if !pins.Checked || !pins.RunPinned {
		t.Fatalf("pins=%+v, want a checked comparison of a pinned run", pins)
	}
	if pins.CurrentPluginLock != currentLock || pins.CurrentRuntimePolicy != currentPolicy {
		t.Fatalf("pins=%+v, want the current declaration's fingerprints", pins)
	}
	expected := map[deploystatus.PinDriftKind]bool{}
	if runLock != currentLock {
		expected[deploystatus.PinDriftPluginLockMoved] = true
	}
	if runPolicy != currentPolicy {
		expected[deploystatus.PinDriftRuntimePolicyMoved] = true
	}
	actual := map[deploystatus.PinDriftKind]bool{}
	for _, drift := range pins.Drifts {
		actual[drift.Kind] = true
	}
	for kind := range expected {
		if !actual[kind] {
			t.Fatalf("drifts=%+v, want %s", pins.Drifts, kind)
		}
	}
	if len(actual) != len(expected) {
		t.Fatalf("drifts=%+v, want exactly the computed differences %v", pins.Drifts, expected)
	}
	if report.Status.Step != deploystatus.StepStartNewRun {
		t.Fatalf("step=%q, want start-new-run: the pinned run cannot be continued", report.Status.Step)
	}
	if report.PinRemediation == nil {
		t.Fatal("no pin remediation was returned")
	}
	if len(report.PinRemediation.Candidates) != len(pins.Drifts) {
		t.Fatalf("candidates=%d drifts=%d, want one candidate per difference",
			len(report.PinRemediation.Candidates), len(pins.Drifts))
	}
	for _, candidate := range report.PinRemediation.Candidates {
		if candidate.Kind != deploystatus.PinRemediationStartNewRun {
			t.Fatalf("candidate=%+v, want start-new-deployment-run", candidate)
		}
	}
}

// A run that records exactly the current declaration's pins has no pin
// difference, and the read does not propose a new run.
func TestDeploymentStatusMatchesPinsWhenTheRunRecordsTheCurrentFingerprints(t *testing.T) {
	workspace, lock, runPath := referencePinInputs(t)
	currentLock, currentPolicy := currentPinFingerprints(t, workspace, lock)
	matchingRun := writeRunWithPins(t, runPath, currentLock, currentPolicy)

	envelope, code := runDeploymentStatus(t,
		"-workspace", workspace,
		"-environment", "production",
		"-run", matchingRun,
		"-plugin-lock", lock)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Status == nil || report.Status.Pins == nil {
		t.Fatal("the run's pins were not compared")
	}
	if !report.Status.Pins.Checked || len(report.Status.Pins.Drifts) != 0 {
		t.Fatalf("pins=%+v, want a checked comparison with no difference", report.Status.Pins)
	}
	if report.Status.Step != deploystatus.StepDispatch {
		t.Fatalf("step=%q, want dispatch-ready-commands", report.Status.Step)
	}
	if report.PinRemediation == nil || len(report.PinRemediation.Candidates) != 0 {
		t.Fatalf("pinRemediation=%+v, want no candidate", report.PinRemediation)
	}
	if !strings.Contains(report.PinRemediation.Note, "same pins") {
		t.Fatalf("note=%q, want the matching pins stated", report.PinRemediation.Note)
	}
}

// Without the current lock the read says the pins were not compared instead of
// inventing a comparison.
func TestDeploymentStatusDoesNotInventAPinComparison(t *testing.T) {
	workspace, _, runPath := referencePinInputs(t)
	envelope, code := runDeploymentStatus(t,
		"-workspace", workspace,
		"-environment", "production",
		"-run", runPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Status == nil || report.Status.Pins == nil {
		t.Fatal("the status did not report on the pin comparison")
	}
	if report.Status.Pins.Checked {
		t.Fatal("the status claims a pin comparison that was not made")
	}
	found := false
	for _, unchecked := range report.Status.Unchecked {
		if strings.Contains(unchecked, "pinned implementation set") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%v, want the un-compared pins named", report.Status.Unchecked)
	}
	if report.PinRemediation != nil {
		t.Fatal("a pin remediation was returned without a comparison")
	}
}

// -plugin-lock needs a run to compare with; there is no pinned side otherwise.
func TestDeploymentStatusRequiresARunForThePinComparison(t *testing.T) {
	workspace, lock, _ := referencePinInputs(t)
	envelope, code := runDeploymentStatus(t,
		"-workspace", workspace,
		"-environment", "production",
		"-plugin-lock", lock)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-plugin-lock") {
		t.Fatalf("message=%q does not name the flag", envelope.Error.Message)
	}
}

// A lock that cannot be used is an input failure with the shared lock code, not
// a pin mismatch.
func TestDeploymentStatusRejectsAnUnusablePinLock(t *testing.T) {
	workspace, _, runPath := referencePinInputs(t)
	bad := filepath.Join(t.TempDir(), "lock.json")
	if err := os.WriteFile(bad, []byte(`{"formatVersion": 999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", workspace,
		"-environment", "production",
		"-run", runPath,
		"-plugin-lock", bad)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_PLUGIN_LOCK" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_PLUGIN_LOCK", code, envelope)
	}
}
