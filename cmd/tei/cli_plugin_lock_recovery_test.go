package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/plugin"
)

// TestPluginLockRecoveryIssuesANewLockAndBecomesCurrent proves that the failure
// recovery the status command reports actually HOLDS, rather than only detecting.
//
// The existing TestPluginLockStatusReportsAFingerprintMove stops at detection: it
// tampers the lock and asserts the drift and the remediation candidate. That
// leaves the important half unproven — whether following the candidate really
// restores a current state. This test walks the whole chain:
//
//	baseline current → tamper the lock → status reports stale
//	(plugin-fingerprint-moved) with one issue-new-plugin-lock candidate → issue a
//	new lock into the workspace's own .tei/plugin-lock.json → status reports
//	current with no drifts
//
// The Expected is independent of the implementation: each step's outcome is read
// from the real binary's envelope, and the last step is the only one that changes
// if recovery is broken.
func TestPluginLockRecoveryIssuesANewLockAndBecomesCurrent(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := testRepositoryRoot(t)
	reference := filepath.Join(root, "reference", "workspace")

	// The recovery writes the new lock into <workspace>/.tei/plugin-lock.json, so
	// the workspace must be a copy: the shipped one is a fixture every other test
	// reads.
	workspace := filepath.Join(t.TempDir(), "workspace")
	copyTreeForDestination(t, reference, workspace)
	lockPath := filepath.Join(workspace, ".tei", "plugin-lock.json")

	tamperedFingerprint := "0000000000000000000000000000000000000000000000000000000000000000"

	// writeLock persists a decoded lock document, so a step can rewrite it.
	writeLock := func(lock map[string]any) {
		t.Helper()
		raw, err := json.MarshalIndent(lock, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lockPath, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Baseline: the shipped lock is current, so the recovery starts from a
	// clean state rather than from whatever drift the fixture happens to have.
	baseline, code := runPluginLockStatus(t,
		"-workspace", workspace, "-environment", "development", "-plugin-lock", lockPath)
	if code != 0 || !baseline.OK {
		t.Fatalf("baseline: code=%d envelope=%+v", code, baseline)
	}
	if report := pluginLockStatusReportOf(t, baseline); report.Comparison.Status != plugin.LockStatusCurrent {
		t.Fatalf("baseline status=%q, want current", report.Comparison.Status)
	}

	// 2. Break it: record a fingerprint that is not the one the declaration has.
	lock := readPluginLockJSON(t, lockPath)
	first, _ := firstLockedFingerprint(t, lock, "development")
	first["fingerprint"] = tamperedFingerprint
	writeLock(lock)

	// 3. Detection: the status names the drift and offers exactly the recovery this
	// test then performs.
	stale, code := runPluginLockStatus(t,
		"-workspace", workspace, "-environment", "development", "-plugin-lock", lockPath)
	if code != 0 || !stale.OK {
		t.Fatalf("stale: code=%d envelope=%+v", code, stale)
	}
	staleReport := pluginLockStatusReportOf(t, stale)
	if staleReport.Comparison.Status != plugin.LockStatusStale {
		t.Fatalf("status=%q, want stale", staleReport.Comparison.Status)
	}
	if len(staleReport.Comparison.Drifts) != 1 ||
		staleReport.Comparison.Drifts[0].Kind != plugin.LockDriftFingerprintMoved {
		t.Fatalf("drifts=%+v, want exactly one plugin-fingerprint-moved", staleReport.Comparison.Drifts)
	}
	if len(staleReport.Remediation.Candidates) != 1 ||
		staleReport.Remediation.Candidates[0].Kind != plugin.LockRemediationIssueNewLock {
		t.Fatalf("candidates=%+v, want exactly one issue-new-plugin-lock",
			staleReport.Remediation.Candidates)
	}

	// 4. Recovery: issue the new lock the candidate names. The command refuses any
	// -out that is not this workspace's own lock path, which is what keeps a
	// recovery from writing somewhere the caller did not intend.
	var recoveredOut, recoveredErr bytes.Buffer
	recoveredCmd := exec.Command(binary, "plugin-lock", "-workspace", workspace, "-out", lockPath)
	recoveredCmd.Stdout, recoveredCmd.Stderr = &recoveredOut, &recoveredErr
	if err := recoveredCmd.Run(); err != nil {
		t.Fatalf("issue new lock: %v (stderr=%q)", err, recoveredErr.String())
	}
	var recovered cliResultEnvelope
	if err := json.Unmarshal(recoveredOut.Bytes(), &recovered); err != nil {
		t.Fatalf("issue new lock: not JSON: %v (%s)", err, recoveredOut.String())
	}
	if !recovered.OK {
		t.Fatalf("issue new lock: envelope=%+v (stderr=%q)", recovered, recoveredErr.String())
	}
	var newLock struct {
		Environments []struct {
			Environment string `json:"environment"`
			Plugins     []struct {
				ID string `json:"id"`
			} `json:"plugins"`
		} `json:"environments"`
	}
	if err := reMarshal(recovered.Result, &newLock); err != nil {
		t.Fatal(err)
	}
	if len(newLock.Environments) == 0 || len(newLock.Environments[0].Plugins) == 0 {
		t.Fatalf("the new lock pins nothing, so it cannot restore a current state: %+v", newLock)
	}

	// 5. Verification: the recovery actually holds. This is the step a
	// detection-only test never reaches.
	current, code := runPluginLockStatus(t,
		"-workspace", workspace, "-environment", "development", "-plugin-lock", lockPath)
	if code != 0 || !current.OK {
		t.Fatalf("after recovery: code=%d envelope=%+v", code, current)
	}
	currentReport := pluginLockStatusReportOf(t, current)
	if currentReport.Comparison.Status != plugin.LockStatusCurrent {
		t.Fatalf("status=%q, want current after issuing the new lock", currentReport.Comparison.Status)
	}
	if len(currentReport.Comparison.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none after the new lock", currentReport.Comparison.Drifts)
	}
	if len(currentReport.Remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none once current", currentReport.Remediation.Candidates)
	}

	// The new lock must have replaced the tampered fingerprint, not merely
	// recorded another drift beside it.
	if onDisk, _ := firstLockedFingerprint(t, readPluginLockJSON(t, lockPath), "development"); onDisk["fingerprint"] == tamperedFingerprint {
		t.Fatal("the tampered fingerprint is still recorded, so the lock was not reissued")
	}
}
