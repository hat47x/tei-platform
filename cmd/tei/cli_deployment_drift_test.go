package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/deployment"
)

// The drift comparison needs two observations: the run's last observation and a
// fresh one. With -current the command reports the differences one by one.
func TestDeploymentStatusReportsDriftAgainstAFreshObservation(t *testing.T) {
	root := t.TempDir()
	// Written by the test from the reference run's recorded state, with the
	// database release moved. The expectation below is therefore decided here.
	currentPath := filepath.Join(root, "current.json")
	currentBody := `{
  "environment": "production",
  "databases": [
    {"database": "master_data", "source": "observed", "dataReadiness": "ready"},
    {"database": "sales_core", "source": "observed", "release": "4.2.0", "dataReadiness": "ready"}
  ]
}`
	if err := os.WriteFile(currentPath, []byte(currentBody), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"),
		"-current", currentPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Drift == nil {
		t.Fatal("no drift report was returned for a named -current")
	}
	// The run recorded sales_core at release 4.0.0; the fresh observation names
	// 4.2.0. A moved release is drift even though both sides name one, because a
	// run that completed against one release is not a completed run of the other.
	found := false
	for _, drift := range report.Drift.Drifts {
		if drift.Database == "sales_core" && drift.Current == "4.2.0" {
			found = true
			if drift.Recorded != "4.0.0" {
				t.Fatalf("recorded=%q, want the run's recorded 4.0.0", drift.Recorded)
			}
			if drift.Kind != "database-release-moved" {
				t.Fatalf("kind=%q, want database-release-moved", drift.Kind)
			}
		}
	}
	if !found {
		t.Fatalf("drifts=%+v, want the sales_core release change", report.Drift.Drifts)
	}
	if report.Drift.Note == "" {
		t.Fatal("the drift report did not state what the comparison cannot establish")
	}
}

// Without -current the command does not compare: comparing the run with itself
// would always report sameness and read as a clean environment.
func TestDeploymentStatusDoesNotInventADriftBaseline(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"))
	if code != 0 {
		t.Fatalf("code=%d: %+v", code, envelope)
	}
	if report := deploymentStatusReportOf(t, envelope); report.Drift != nil {
		t.Fatalf("drift=%+v, want none without -current", report.Drift)
	}
}

// -current compares against what a run recorded, so it requires -run.
func TestDeploymentStatusRequiresARunForTheDriftComparison(t *testing.T) {
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-current", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"))
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-run") {
		t.Fatalf("message=%q does not name the missing flag", envelope.Error.Message)
	}
}

// An unreadable -current is an input error, not a drift report about nothing.
func TestDeploymentStatusRejectsAnUnreadableObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "current.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"),
		"-current", path)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-current") {
		t.Fatalf("message=%q does not name the unreadable input", envelope.Error.Message)
	}
}

// An identical observation is no drift, and the report still says what it
// compared.
func TestDeploymentStatusReportsNoDriftForAnIdenticalObservation(t *testing.T) {
	root := t.TempDir()
	// Read the run's own recorded state and write it back unchanged: the two
	// sides must agree.
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"))
	if err != nil {
		t.Fatal(err)
	}
	var run struct {
		LastObserved deployment.Snapshot `json:"lastObserved"`
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	currentPath := filepath.Join(root, "same.json")
	encoded, err := json.MarshalIndent(run.LastObserved, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(currentPath, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"),
		"-current", currentPath)
	if code != 0 {
		t.Fatalf("code=%d: %+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Drift == nil {
		t.Fatal("no drift report was returned")
	}
	if len(report.Drift.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none for an identical observation", report.Drift.Drifts)
	}
	if len(report.Drift.Compared) == 0 {
		t.Fatal("the report did not name what it compared")
	}
}

// The same read that reports drift also derives remediation candidates from the
// run's declared command actions. The reference run records sales_core at 4.0.0
// but declares releases 4.1.0 and 4.2.0, so the moved release gets no candidate
// and the reason names what the run does declare.
func TestDeploymentStatusReportsUnderivedDriftForTheReferenceRun(t *testing.T) {
	root := t.TempDir()
	currentPath := filepath.Join(root, "current.json")
	currentBody := `{
  "environment": "production",
  "activeApplications": [
    {"application": "order_entry", "version": "3.7.0"}
  ],
  "databases": [
    {"database": "master_data", "source": "observed", "dataReadiness": "ready"},
    {"database": "sales_core", "source": "observed", "release": "4.2.0", "dataReadiness": "ready"}
  ]
}`
	if err := os.WriteFile(currentPath, []byte(currentBody), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"),
		"-current", currentPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Remediation == nil {
		t.Fatal("no remediation report was returned for a named -current")
	}
	if len(report.Remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none: the run declares no action for the release it recorded", report.Remediation.Candidates)
	}
	underived := report.Remediation.NotDerived
	if len(underived) != 1 {
		t.Fatalf("notDerived=%+v, want the moved sales_core release", underived)
	}
	if underived[0].Subject != "sales_core" || underived[0].DriftKind != "database-release-moved" {
		t.Fatalf("underived=%+v, want the sales_core release difference", underived[0])
	}
	// The reason is decided by the test: the run declares 4.1.0 and 4.2.0, and it
	// recorded 4.0.0, so re-applying the recorded release is not declared.
	for _, want := range []string{"4.1.0", "4.2.0", "4.0.0"} {
		if !strings.Contains(underived[0].Reason, want) {
			t.Fatalf("reason=%q, want %q named", underived[0].Reason, want)
		}
	}
	if report.Remediation.Note == "" {
		t.Fatal("the remediation report did not state what it is and is not")
	}
	if len(report.Remediation.Unchecked) == 0 {
		t.Fatal("the remediation report did not name what it did not verify")
	}
}

// A drift whose recorded value matches a declared command yields a candidate that
// names that action. The run and observation are written by the test; the
// expectation of the action id and value is decided here.
func TestDeploymentStatusDerivesACandidateFromTheRunActions(t *testing.T) {
	root := t.TempDir()
	runBody := `{
  "runId": "candidate-cli-run",
  "solutionId": "order_rollout",
  "solutionVersion": "2026.8.27",
  "environment": "production",
  "status": "ready",
  "lastObserved": {
    "environment": "production",
    "applicationRuntime": [
      {"application": "order_entry", "version": "1.0.0", "lifecycle": "serving", "trafficBasisPoints": 10000, "acceptingWork": false}
    ]
  },
  "actions": [
    {"id": "order_app/traffic-10000", "step": "order_app", "kind": "traffic-shift", "mode": "command",
     "application": "order_entry", "version": "1.0.0", "trafficBasisPoints": 10000,
     "idempotencyKey": "tei:deploy:production:abcdef:order_app/traffic-10000", "status": "completed"}
  ]
}`
	runPath := filepath.Join(root, "run.json")
	if err := os.WriteFile(runPath, []byte(runBody), 0o600); err != nil {
		t.Fatal(err)
	}
	currentPath := filepath.Join(root, "current.json")
	currentBody := `{
  "environment": "production",
  "applicationRuntime": [
    {"application": "order_entry", "version": "1.0.0", "lifecycle": "serving", "trafficBasisPoints": 5000, "acceptingWork": false}
  ]
}`
	if err := os.WriteFile(currentPath, []byte(currentBody), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", runPath,
		"-current", currentPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Drift == nil || report.Remediation == nil {
		t.Fatal("a named -current returned no drift or no remediation report")
	}
	if len(report.Remediation.Candidates) != 1 {
		t.Fatalf("candidates=%+v, want the declared traffic-shift command", report.Remediation.Candidates)
	}
	candidate := report.Remediation.Candidates[0]
	if candidate.DriftKind != "traffic-moved" || candidate.ActionID != "order_app/traffic-10000" ||
		candidate.Action != "traffic-shift" || candidate.RecordedValue != "10000" {
		t.Fatalf("candidate=%+v, want the declared 10000 basis points command", candidate)
	}
	if candidate.IdempotencyKey != "tei:deploy:production:abcdef:order_app/traffic-10000" {
		t.Fatalf("idempotency key=%q, want the run action's key", candidate.IdempotencyKey)
	}
	if len(candidate.Caveats) == 0 {
		t.Fatal("the candidate did not state what applying it does not establish")
	}
}

// An observation that names another environment is not compared, and the reason
// says the declaration it does not describe was not repaired.
func TestDeploymentStatusStopsWhenTheObservationNamesAnotherEnvironment(t *testing.T) {
	root := t.TempDir()
	currentPath := filepath.Join(root, "current.json")
	currentBody := `{"environment": "staging" }`
	if err := os.WriteFile(currentPath, []byte(currentBody), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runDeploymentStatus(t,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "production",
		"-run", filepath.Join("..", "..", "reference", "order_rollout.durable-run.m0.21.start.json"),
		"-current", currentPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := deploymentStatusReportOf(t, envelope)
	if report.Drift == nil || len(report.Drift.Drifts) != 1 || report.Drift.Drifts[0].Kind != "environment-mismatch" {
		t.Fatalf("drift=%+v, want exactly the environment mismatch", report.Drift)
	}
	if len(report.Drift.Compared) != 0 {
		t.Fatalf("compared=%v, want no facet comparison", report.Drift.Compared)
	}
	if report.Remediation == nil || len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 1 {
		t.Fatalf("remediation=%+v, want one underived mismatch and no candidate", report.Remediation)
	}
}
