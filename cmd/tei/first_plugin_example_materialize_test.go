package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
)

// examples/first-plugin/README.md states, as measured values, the digest and
// length of the package its own build-intent and build-catalog produce, and the
// two derived fingerprints. A reader takes those numbers as checkable claims, so
// they have to stay true: this runs the same two inputs through the same command
// and compares what comes back.
//
// The expectations are written in the README from a real run, not from a guess;
// this test is what keeps the README honest after the projection changes.
func TestTheFirstPluginExampleMaterializesTheValuesItsReadmeStates(t *testing.T) {
	binary := sharedCLIBinary(t)

	example := filepath.Join("..", "..", "examples", "first-plugin")
	intent := filepath.Join(example, "build-intent.json")
	catalog := filepath.Join(example, "build-catalog.json")
	out := filepath.Join(t.TempDir(), "tei-memo-store-package.json")

	cmd := exec.Command(binary, "plugin-package-materialize",
		"-build-intent", intent, "-build-catalog", catalog, "-out", out)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("materialize exit=%d stderr=%q stdout=%q", exit.ExitCode(), stderr.String(), stdout.String())
		}
		t.Fatalf("materialize: %v", err)
	}

	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BytesDigest           string `json:"bytesDigest"`
			BytesLength           int    `json:"bytesLength"`
			PlanFingerprint       string `json:"planFingerprint"`
			DefinitionFingerprint string `json:"definitionFingerprint"`
			// verified sits inside result.verification: it is the report of the
			// independent re-read of the bytes that went to disk.
			Verification struct {
				Verified bool `json:"verified"`
			} `json:"verification"`
			Written bool `json:"written"`
		} `json:"result"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	if !envelope.OK || !envelope.Result.Written || !envelope.Result.Verification.Verified {
		t.Fatalf("the example did not materialize and verify: ok=%v written=%v verified=%v\n%s",
			envelope.OK, envelope.Result.Written, envelope.Result.Verification.Verified, stdout.String())
	}

	// The README's measured values.
	const (
		wantDigest     = "sha256:a9e1d5ec5e91185ec65dd9a7243c7cdd9dbcc868b0005b7ea4d8de357a7ddb53"
		wantLength     = 452
		wantPlan       = "b3fe4d6b385e1aeee52db7af4e9c74dc6e4c982cf84914bed98e42edc1b9ba91"
		wantDefinition = "4dd64a6e4f2c16967c93df1d82f2480a0d6e66403f61f40b8a970da52fe2d303"
	)
	if envelope.Result.BytesDigest != wantDigest {
		t.Errorf("the README states bytesDigest %s; the run produced %s", wantDigest, envelope.Result.BytesDigest)
	}
	if envelope.Result.BytesLength != wantLength {
		t.Errorf("the README states bytesLength %d; the run produced %d", wantLength, envelope.Result.BytesLength)
	}
	if envelope.Result.PlanFingerprint != wantPlan {
		t.Errorf("the README states planFingerprint %s; the run produced %s", wantPlan, envelope.Result.PlanFingerprint)
	}
	if envelope.Result.DefinitionFingerprint != wantDefinition {
		t.Errorf("the README states definitionFingerprint %s; the run produced %s",
			wantDefinition, envelope.Result.DefinitionFingerprint)
	}
}
