package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/deploystatus"
)

func runLifecycleStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runLifecycleStatusCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, err, out.String())
	}
	return envelope, code
}

func lifecycleStatusReportOf(t *testing.T, envelope cliResultEnvelope) lifecycleStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report lifecycleStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

func lifecycleDomainOf(t *testing.T, report lifecycleStatusReport, domain string) lifecycleDomain {
	t.Helper()
	for _, candidate := range report.Domains {
		if candidate.Domain == domain {
			return candidate
		}
	}
	t.Fatalf("domain %q is not in the report (domains=%+v)", domain, report.Domains)
	return lifecycleDomain{}
}

// With every domain's inputs supplied, the read runs each domain and rolls the
// statuses up. The deployment domain is stale because the reference run records
// pins other than the current declaration's; the expectation is computed from
// the fixture rather than assumed.
func TestLifecycleStatusRollsUpAllSuppliedDomains(t *testing.T) {
	root := testRepositoryRoot(t)
	workspaceDir := filepath.Join(root, "reference", "workspace")
	runPath := filepath.Join(root, "reference", "order_rollout.durable-run.m0.21.start.json")
	lockPath := filepath.Join(workspaceDir, ".tei", "plugin-lock.json")
	published := t.TempDir()
	if err := runArtifactsCommand(workspaceDir, "order_entry", published, false, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	recorded := recordSourceIndex(t, workspaceDir)

	envelope, code := runLifecycleStatus(t,
		"-workspace", workspaceDir,
		"-environment", "production",
		"-run", runPath,
		"-plugin-lock", lockPath,
		"-application", "order_entry",
		"-published", published,
		"-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.lifecycle-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.lifecycle-status/v0", envelope.SchemaVersion)
	}
	report := lifecycleStatusReportOf(t, envelope)

	// The deployment pins: compute the expectation from the run and the current
	// declaration, so the test judges the report against both inputs.
	currentLock, currentPolicy := currentPinFingerprints(t, workspaceDir, lockPath)
	runLock, runPolicy := referenceRunPins(t, runPath)
	pinsMoved := runLock != currentLock || runPolicy != currentPolicy
	deployment := lifecycleDomainOf(t, report, lifecycleDomainDeployment)
	if pinsMoved {
		if deployment.Status != lifecycleStatusStale {
			t.Fatalf("deployment=%+v, want stale because the run pins moved", deployment)
		}
		if deployment.Drifts == 0 {
			t.Fatalf("deployment=%+v, want the pin differences counted", deployment)
		}
	} else if deployment.Status != lifecycleStatusCurrent {
		t.Fatalf("deployment=%+v, want current", deployment)
	}

	artifactDomain := lifecycleDomainOf(t, report, lifecycleDomainArtifact)
	if artifactDomain.Status != lifecycleStatusCurrent {
		t.Fatalf("artifact=%+v, want current for an unchanged publication", artifactDomain)
	}
	pluginDomain := lifecycleDomainOf(t, report, lifecycleDomainPlugin)
	if pluginDomain.Status != lifecycleStatusCurrent {
		t.Fatalf("plugin=%+v, want current for the reference lock", pluginDomain)
	}
	sourceDomain := lifecycleDomainOf(t, report, lifecycleDomainSource)
	if sourceDomain.Status != lifecycleStatusCurrent {
		t.Fatalf("source=%+v, want current for an unchanged workspace", sourceDomain)
	}

	// The reference workspace declares no environment-owned settings sheet, so
	// that domain did not run and says why.
	if report.Evaluated == nil || len(report.Evaluated) != 4 {
		t.Fatalf("evaluated=%v, want four domains", report.Evaluated)
	}
	foundSettings := false
	for _, notChecked := range report.NotChecked {
		if strings.HasPrefix(notChecked, lifecycleDomainSettings+":") {
			foundSettings = true
		}
	}
	if !foundSettings {
		t.Fatalf("notChecked=%v, want configuration-settings named", report.NotChecked)
	}

	wantStatus := lifecycleStatusCurrent
	for _, domain := range report.Domains {
		if domain.Status != lifecycleStatusCurrent && domain.Status != lifecycleStatusNotChecked {
			wantStatus = lifecycleStatusStale
		}
	}
	if report.Status != wantStatus {
		t.Fatalf("aggregate status=%q, want %q", report.Status, wantStatus)
	}
	if report.Note == "" || len(report.Unchecked) == 0 {
		t.Fatal("the aggregate report did not state what it is and what it did not verify")
	}
}

// Supplying only the workspace evaluates no domain: "not checked" is not
// current, and the missing inputs are named.
func TestLifecycleStatusWithoutObservationsIsNotChecked(t *testing.T) {
	root := testRepositoryRoot(t)
	workspaceDir := filepath.Join(root, "reference", "workspace")
	envelope, code := runLifecycleStatus(t, "-workspace", workspaceDir)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := lifecycleStatusReportOf(t, envelope)
	if report.Status != lifecycleStatusNotChecked {
		t.Fatalf("status=%q, want not-checked", report.Status)
	}
	if len(report.Evaluated) != 0 {
		t.Fatalf("evaluated=%v, want none", report.Evaluated)
	}
	if len(report.NotChecked) != 5 {
		t.Fatalf("notChecked=%v, want every domain named", report.NotChecked)
	}
}

// A supplied domain with a finding makes the aggregate stale while the other
// domains stay not-checked.
func TestLifecycleStatusReportsOnlyTheSuppliedDomain(t *testing.T) {
	workspaceDir := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{})
	envelope, code := runLifecycleStatus(t, "-workspace", workspaceDir, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := lifecycleStatusReportOf(t, envelope)
	if report.Status != lifecycleStatusStale {
		t.Fatalf("status=%q, want stale", report.Status)
	}
	settings := lifecycleDomainOf(t, report, lifecycleDomainSettings)
	if settings.Status != lifecycleStatusStale || settings.Drifts == 0 || settings.Candidates == 0 {
		t.Fatalf("settings=%+v, want a stale domain with findings and candidates", settings)
	}
	if len(report.Evaluated) != 1 {
		t.Fatalf("evaluated=%v, want only configuration-settings", report.Evaluated)
	}
}

// -fail-on-stale turns a stale roll-up into exit code 3 while keeping the read
// successful.
func TestLifecycleStatusFailOnStaleUsesExitCodeThree(t *testing.T) {
	workspaceDir := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{})
	envelope, code := runLifecycleStatus(t, "-workspace", workspaceDir, "-values", values, "-fail-on-stale")
	if code != 3 {
		t.Fatalf("code=%d, want 3", code)
	}
	if !envelope.OK {
		t.Fatalf("envelope=%+v, want a successful read with a non-current status", envelope)
	}
	if report := lifecycleStatusReportOf(t, envelope); report.Status == lifecycleStatusCurrent {
		t.Fatalf("status=%q, want non-current", report.Status)
	}
}

// Individual input problems keep their domain's code and do not become a
// rolled-up status about nothing.
func TestLifecycleStatusRejectsInconsistentInputs(t *testing.T) {
	root := testRepositoryRoot(t)
	workspaceDir := filepath.Join(root, "reference", "workspace")
	lockPath := filepath.Join(workspaceDir, ".tei", "plugin-lock.json")
	cases := []struct {
		name string
		argv []string
		code string
	}{
		{"no-workspace", []string{"-environment", "production"}, "INVALID_ARGUMENT"},
		{"current-without-run", []string{"-workspace", workspaceDir, "-environment", "production", "-current", filepath.Join(root, "reference", "order_rollout.durable-run.m0.21.start.json")}, "INVALID_ARGUMENT"},
		{"lock-without-environment", []string{"-workspace", workspaceDir, "-plugin-lock", lockPath}, "INVALID_ARGUMENT"},
		{"unusable-lock", []string{"-workspace", workspaceDir, "-environment", "production", "-plugin-lock", writeBadLock(t)}, "INVALID_PLUGIN_LOCK"},
		{"bad-values", []string{"-workspace", workspaceDir, "-values", writeBadValues(t)}, "INVALID_ARGUMENT"},
	}
	for _, testCase := range cases {
		envelope, code := runLifecycleStatus(t, testCase.argv...)
		if code != 2 || envelope.Error == nil || envelope.Error.Code != testCase.code {
			t.Fatalf("%s: code=%d envelope=%+v, want 2/%s", testCase.name, code, envelope, testCase.code)
		}
	}
}

func writeBadLock(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lock.json")
	if err := os.WriteFile(path, []byte(`{"formatVersion": 999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeBadValues(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "values.json")
	if err := os.WriteFile(path, []byte(`[1,2]`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The help lists the aggregate grammar and what the read cannot establish.
func TestLifecycleStatusHelpNamesItsFlagsAndLimits(t *testing.T) {
	var out bytes.Buffer
	code, err := runLifecycleStatusCommand([]string{"-h"}, &out)
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	help := out.String()
	for _, want := range []string{"-workspace", "-environment", "-plugin-lock", "-recorded", "-fail-on-stale", "notChecked"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help=%q does not mention %q", help, want)
		}
	}
}

// The discovery catalogue advertises the same schema version and flags the
// command answers with.
func TestLifecycleStatusIsAdvertisedWithItsSignature(t *testing.T) {
	record := catalogRecord(t, "lifecycle-status")
	if record.SchemaVersion != "tei.cli.lifecycle-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.lifecycle-status/v0", record.SchemaVersion)
	}
	if !sameStrings(sortedFlagNames(record.RequiredFlags), []string{"workspace"}) {
		t.Fatalf("requiredFlags=%v, want workspace", record.RequiredFlags)
	}
	wantOptional := []string{"application", "current", "environment", "fail-on-stale", "plugin-lock", "published", "recorded", "run", "secret-delivery", "values"}
	if !sameStrings(sortedFlagNames(record.OptionalFlags), wantOptional) {
		t.Fatalf("optionalFlags=%v, want %v", record.OptionalFlags, wantOptional)
	}
}

var _ = deploystatus.StepStartNewRun
