package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/plugin"
)

// runPluginLockStatus runs the command and decodes the envelope.
func runPluginLockStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runPluginLockStatusCommand(argv, &out)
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

func pluginLockStatusReportOf(t *testing.T, envelope cliResultEnvelope) pluginLockStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report pluginLockStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

func pluginLockStatusReference(t *testing.T) (workspace, lock string) {
	t.Helper()
	root := testRepositoryRoot(t)
	return filepath.Join(root, "reference", "workspace"),
		filepath.Join(root, "reference", "workspace", ".tei", "plugin-lock.json")
}

// readPluginLockJSON decodes a lock file as a generic map so a test can mutate
// one recorded value without depending on the lock struct's Go shape.
func readPluginLockJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]any
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	return lock
}

func writePluginLockJSON(t *testing.T, lock map[string]any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plugin-lock.json")
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// firstLockedFingerprint returns the environment entry's first plugin map and
// the fingerprint it records.
func firstLockedFingerprint(t *testing.T, lock map[string]any, environment string) (map[string]any, string) {
	t.Helper()
	environments, ok := lock["environments"].([]any)
	if !ok || len(environments) == 0 {
		// The reference lock lists two environments; a fixture without any is a
		// test bug.
		t.Fatalf("lock has no environments: %+v", lock)
	}
	for _, raw := range environments {
		entry, ok := raw.(map[string]any)
		if !ok || entry["environment"] != environment {
			continue
		}
		plugins, ok := entry["plugins"].([]any)
		if !ok || len(plugins) == 0 {
			t.Fatalf("lock entry for %s has no plugins", environment)
		}
		first, ok := plugins[0].(map[string]any)
		if !ok {
			t.Fatalf("lock plugin is not an object: %+v", plugins[0])
		}
		fingerprint, _ := first["fingerprint"].(string)
		return first, fingerprint
	}
	t.Fatalf("lock has no entry for environment %s", environment)
	return nil, ""
}

// The companion lock in the reference workspace matches the declaration that
// produced it: no difference, and the summaries show what was compared.
func TestPluginLockStatusOfTheReferenceWorkspaceIsCurrent(t *testing.T) {
	workspace, lock := pluginLockStatusReference(t)
	envelope, code := runPluginLockStatus(t,
		"-workspace", workspace,
		"-environment", "development",
		"-plugin-lock", lock)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-lock-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.plugin-lock-status/v0", envelope.SchemaVersion)
	}
	report := pluginLockStatusReportOf(t, envelope)
	if report.Comparison.Status != plugin.LockStatusCurrent {
		t.Fatalf("status=%q, want current (drifts=%+v)", report.Comparison.Status, report.Comparison.Drifts)
	}
	if len(report.Comparison.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none", report.Comparison.Drifts)
	}
	// Eight plugins are locked and selected for development; the counts are
	// read from the fixture, and the test states them so a silent change to the
	// comparison is caught.
	if report.Comparison.Locked.Plugins == nil || *report.Comparison.Locked.Plugins != 8 {
		t.Fatalf("locked summary=%+v, want 8 pinned plugins", report.Comparison.Locked)
	}
	if report.Comparison.Current.Plugins != 8 {
		t.Fatalf("current summary=%+v, want 8 selected plugins", report.Comparison.Current)
	}
	if len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want none", report.Remediation)
	}
	if !strings.Contains(report.Remediation.Note, "no difference") {
		t.Fatalf("note=%q, want the absence of a difference stated", report.Remediation.Note)
	}
	if envelope.Workspace == nil || envelope.Workspace.Manifest.SHA256 == "" {
		t.Fatal("the envelope did not name the workspace identity")
	}
}

// A lock whose recorded fingerprint no longer matches the plugin definition is
// stale, and every difference gets one new-lock candidate.
func TestPluginLockStatusReportsAFingerprintMove(t *testing.T) {
	workspace, lockPath := pluginLockStatusReference(t)
	lock := readPluginLockJSON(t, lockPath)
	first, original := firstLockedFingerprint(t, lock, "development")
	first["fingerprint"] = "0000000000000000000000000000000000000000000000000000000000000000"
	tampered := writePluginLockJSON(t, lock)

	envelope, code := runPluginLockStatus(t,
		"-workspace", workspace,
		"-environment", "development",
		"-plugin-lock", tampered)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := pluginLockStatusReportOf(t, envelope)
	if report.Comparison.Status != plugin.LockStatusStale {
		t.Fatalf("status=%q, want stale", report.Comparison.Status)
	}
	if len(report.Comparison.Drifts) != 1 {
		t.Fatalf("drifts=%+v, want the one changed fingerprint", report.Comparison.Drifts)
	}
	drift := report.Comparison.Drifts[0]
	if drift.Kind != plugin.LockDriftFingerprintMoved {
		t.Fatalf("drift=%+v, want plugin-fingerprint-moved", drift)
	}
	if drift.LockedFingerprint != "0000000000000000000000000000000000000000000000000000000000000000" || drift.CurrentFingerprint == "" || drift.CurrentFingerprint == drift.LockedFingerprint {
		t.Fatalf("drift=%+v, want both fingerprints named", drift)
	}
	if drift.LockedFingerprint == original {
		t.Fatal("the test did not change the recorded fingerprint")
	}
	if len(report.Remediation.Candidates) != 1 || report.Remediation.Candidates[0].Kind != plugin.LockRemediationIssueNewLock {
		t.Fatalf("candidates=%+v, want one new-lock candidate", report.Remediation.Candidates)
	}
}

// A lock that does not describe the compared environment is a difference, not a
// refusal: the lock is readable and the reader can name the missing entry.
func TestPluginLockStatusReportsALockWithoutTheEnvironment(t *testing.T) {
	workspace, lockPath := pluginLockStatusReference(t)
	lock := readPluginLockJSON(t, lockPath)
	environments, _ := lock["environments"].([]any)
	for _, raw := range environments {
		entry, _ := raw.(map[string]any)
		if entry["environment"] == "development" {
			entry["environment"] = "staging"
		}
	}
	outside := writePluginLockJSON(t, lock)

	envelope, code := runPluginLockStatus(t,
		"-workspace", workspace,
		"-environment", "development",
		"-plugin-lock", outside)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := pluginLockStatusReportOf(t, envelope)
	kinds := map[plugin.LockDriftKind]int{}
	for _, drift := range report.Comparison.Drifts {
		kinds[drift.Kind]++
	}
	if kinds[plugin.LockDriftEnvironmentMissing] != 1 {
		t.Fatalf("drifts=%+v, want one lock-environment-missing", report.Comparison.Drifts)
	}
	if report.Comparison.Locked.Plugins != nil {
		t.Fatalf("locked summary=%+v, want nil when the environment is absent", report.Comparison.Locked)
	}
	outcomes := len(report.Remediation.Candidates) + len(report.Remediation.NotDerived)
	if outcomes != len(report.Comparison.Drifts) {
		t.Fatalf("outcomes=%d drifts=%d, want one outcome per difference", outcomes, len(report.Comparison.Drifts))
	}
}

// An unreadable lock is an input failure with the shared lock code, not a
// comparison against bytes that were never read.
func TestPluginLockStatusRejectsAnUnreadableLock(t *testing.T) {
	workspace, _ := pluginLockStatusReference(t)
	bad := filepath.Join(t.TempDir(), "lock.json")
	if err := os.WriteFile(bad, []byte(`{"formatVersion": 999, "environments": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	envelope, code := runPluginLockStatus(t,
		"-workspace", workspace,
		"-environment", "development",
		"-plugin-lock", bad)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_PLUGIN_LOCK" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_PLUGIN_LOCK", code, envelope)
	}
}

// Missing flags are argument failures; the environment and lock are never
// inferred.
func TestPluginLockStatusRequiresItsFlags(t *testing.T) {
	workspace, lock := pluginLockStatusReference(t)
	envelope, code := runPluginLockStatus(t, "-workspace", workspace, "-plugin-lock", lock)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-environment") {
		t.Fatalf("message=%q does not name the missing environment", envelope.Error.Message)
	}
}

// An environment the workspace does not declare is an unknown environment, not
// a comparison against an empty declaration.
func TestPluginLockStatusRejectsAnUnknownEnvironment(t *testing.T) {
	workspace, lock := pluginLockStatusReference(t)
	envelope, code := runPluginLockStatus(t,
		"-workspace", workspace,
		"-environment", "nope",
		"-plugin-lock", lock)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "UNKNOWN_ENVIRONMENT" {
		t.Fatalf("code=%d envelope=%+v, want UNKNOWN_ENVIRONMENT", code, envelope)
	}
}

// The help lists the command's own flags and what the read cannot establish.
func TestPluginLockStatusHelpNamesItsFlagsAndLimits(t *testing.T) {
	var out bytes.Buffer
	code, err := runPluginLockStatusCommand([]string{"-h"}, &out)
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	help := out.String()
	for _, want := range []string{"-workspace", "-world", "-environment", "-plugin-lock", "host", "writes nothing"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help=%q does not mention %q", help, want)
		}
	}
}

// The discovery catalogue advertises the same schema version and flags the
// command answers with.
func TestPluginLockStatusIsAdvertisedWithItsSignature(t *testing.T) {
	record := catalogRecord(t, "plugin-lock-status")
	if record.SchemaVersion != "tei.cli.plugin-lock-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.plugin-lock-status/v0", record.SchemaVersion)
	}
	if !sameStrings(sortedFlagNames(record.RequiredFlags), []string{"environment", "plugin-lock"}) {
		t.Fatalf("requiredFlags=%v, want environment, plugin-lock", record.RequiredFlags)
	}
	if !sameStrings(sortedFlagNames(record.OptionalFlags), []string{"workspace", "world"}) {
		t.Fatalf("optionalFlags=%v, want workspace, world", record.OptionalFlags)
	}
}
