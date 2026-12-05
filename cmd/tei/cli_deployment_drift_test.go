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
