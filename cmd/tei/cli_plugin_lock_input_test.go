package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPluginLockEnvelopeIsAcceptedAsPluginLockInput pins #3183: the file that
// `tei plugin-lock` writes must go straight into -plugin-lock. A pipeline that
// creates a lock and then plans a runtime should not need an external jq or
// python3 step between them.
func TestPluginLockEnvelopeIsAcceptedAsPluginLockInput(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")
	dir := t.TempDir()

	lockBody := discoveryRun(t, binary, "plugin-lock", "-workspace", reference)
	var envelope struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(lockBody, &envelope); err != nil || !envelope.OK || len(envelope.Result) == 0 {
		t.Fatalf("plugin-lock is not one envelope with a result: %v (%s)", err, lockBody)
	}
	// The envelope file, exactly as the CLI wrote it.
	envelopePath := filepath.Join(dir, "lock-envelope.json")
	if err := os.WriteFile(envelopePath, lockBody, 0o644); err != nil {
		t.Fatal(err)
	}
	// The same lock without the envelope, which the CLI already accepted.
	innerPath := filepath.Join(dir, "lock-inner.json")
	if err := os.WriteFile(innerPath, envelope.Result, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"plugin-runtime-plan envelope", []string{"plugin-runtime-plan", "-workspace", reference,
			"-environment", "development", "-plugin-lock", envelopePath}},
		{"plugin-runtime-plan inner", []string{"plugin-runtime-plan", "-workspace", reference,
			"-environment", "development", "-plugin-lock", innerPath}},
		{"plugin-resolve envelope", []string{"plugin-resolve", "-workspace", reference,
			"-environment", "development", "-plugin-lock", envelopePath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := discoveryRun(t, binary, tc.args...)
			// The command's advertised schema must be what it wrote, so a
			// schema change cannot pass unnoticed here (#4032).
			if want := advertisedSchemaVersion(t, tc.args[0]); want != "" {
				if got := discoverySchemaVersion(t, body); got != want {
					t.Fatalf("%q: schemaVersion=%q want %q", tc.args, got, want)
				}
			}
			var response struct {
				OK     bool            `json:"ok"`
				Result json.RawMessage `json:"result"`
				Error  *cliFailure     `json:"error"`
			}
			if err := json.Unmarshal(body, &response); err != nil {
				t.Fatalf("not one envelope: %v (%s)", err, body)
			}
			if !response.OK || response.Error != nil || len(response.Result) == 0 {
				t.Fatalf("lock input was not accepted: %s", body)
			}
		})
	}

	// The two inputs must produce the same fingerprints: unwrapping the
	// envelope must not change what was pinned.
	fingerprint := func(args ...string) string {
		t.Helper()
		body := discoveryRun(t, binary, args...)
		var response struct {
			Result struct {
				PluginLockFingerprint    string `json:"pluginLockFingerprint"`
				RuntimePolicyFingerprint string `json:"runtimePolicyFingerprint"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			t.Fatalf("not one envelope: %v (%s)", err, body)
		}
		if response.Result.PluginLockFingerprint == "" {
			t.Fatalf("no pluginLockFingerprint in %s", body)
		}
		return response.Result.PluginLockFingerprint + "/" + response.Result.RuntimePolicyFingerprint
	}
	fromEnvelope := fingerprint("plugin-runtime-plan", "-workspace", reference,
		"-environment", "development", "-plugin-lock", envelopePath)
	fromInner := fingerprint("plugin-runtime-plan", "-workspace", reference,
		"-environment", "development", "-plugin-lock", innerPath)
	if fromEnvelope != fromInner {
		t.Fatalf("envelope and inner lock give different fingerprints: %q vs %q", fromEnvelope, fromInner)
	}

	// A file that is neither a lock nor an envelope still fails, and the
	// message names the file rather than a JSON offset inside it.
	bogusPath := filepath.Join(dir, "bogus.json")
	if err := os.WriteFile(bogusPath, []byte(`{"notALock": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	body := discoveryRun(t, binary, "plugin-runtime-plan", "-workspace", reference,
		"-environment", "development", "-plugin-lock", bogusPath)
	var response struct {
		OK    bool        `json:"ok"`
		Error *cliFailure `json:"error"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("not one envelope: %v (%s)", err, body)
	}
	if response.OK || response.Error == nil || response.Error.Code != "INVALID_PLUGIN_LOCK" {
		t.Fatalf("a non-lock file was accepted: %s", body)
	}
	if !bytes.Contains([]byte(response.Error.Message), []byte("unsupported plugin lock format")) {
		t.Fatalf("unexpected message for a non-lock file: %q", response.Error.Message)
	}

	// The same unusable lock must take the same exit code and code in both
	// commands that read -plugin-lock (#3184).
	for _, command := range []string{"plugin-runtime-plan", "plugin-resolve"} {
		command := exec.Command(binary, command, "-workspace", reference,
			"-environment", "development", "-plugin-lock", bogusPath)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatalf("run %s: %v", command, err)
		}
		if code != 2 {
			t.Fatalf("%s on an unusable lock: exit=%d want 2 (stdout=%s)", command.Args[0], code, stdout.String())
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("%s: not one envelope: %v (%s)", command.Args[0], err, stdout.String())
		}
		if envelope.Error == nil || envelope.Error.Code != "INVALID_PLUGIN_LOCK" {
			t.Fatalf("%s: code=%+v want INVALID_PLUGIN_LOCK", command.Args[0], envelope.Error)
		}
	}
}

// The same CLI that writes a Runtime-only lock must preserve a supplied
// generation lock or fail before emitting a successful replacement.
func TestPluginLockReissuePreservesGenerationPins(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "workspace")
	var baseline bytes.Buffer
	code, err := resultCommandJSON(&baseline, "plugin-lock", workspace, "", "", "", false, false, 0)
	if code != 0 || err != nil {
		t.Fatalf("initial Runtime lock: %d, %v, %s", code, err, baseline.Bytes())
	}
	var envelope struct {
		SchemaVersion string                     `json:"schemaVersion"`
		OK            bool                       `json:"ok"`
		Result        map[string]json.RawMessage `json:"result"`
		Error         *cliFailure                `json:"error,omitempty"`
	}
	if err := json.Unmarshal(baseline.Bytes(), &envelope); err != nil || !envelope.OK {
		t.Fatalf("initial lock envelope: %v, %s", err, baseline.Bytes())
	}
	envelope.Result["formatVersion"] = json.RawMessage("4")
	envelope.Result["generators"] = json.RawMessage(`[{"id":"sample.positive","version":"1.0.0","sourceDigest":"sha256:0000000000000000000000000000000000000000000000000000000000000001"}]`)
	envelope.Result["generationInputs"] = json.RawMessage(`[{"kind":"target-contract","id":"sample","version":"1","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000002"}]`)
	before, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "previous.json")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	var refreshed bytes.Buffer
	code, err = resultCommandJSON(&refreshed, "plugin-lock", workspace, "", "", path, false, false, 0)
	if code != 0 || err != nil {
		t.Fatalf("reissue: %d, %v, %s", code, err, refreshed.Bytes())
	}
	expectedResult, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	envelope.Result = nil
	if err := json.Unmarshal(refreshed.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	actualResult, err := json.Marshal(envelope.Result)
	if err != nil || !bytes.Equal(expectedResult, actualResult) {
		t.Fatalf("reissue changed the pinned lock: %v\nwant %s\ngot  %s", err, expectedResult, actualResult)
	}

	refreshed.Reset()
	code, err = resultCommandJSON(&refreshed, "plugin-lock", workspace, "", "development", path, false, true, 0)
	envelope.Result = nil
	if decodeErr := json.Unmarshal(refreshed.Bytes(), &envelope); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if code != 2 || err != nil || envelope.OK || envelope.Result != nil ||
		envelope.Error == nil || envelope.Error.Code != resultCodeInvalidPluginLock {
		t.Fatalf("changed environment scope should fail without a replacement: %d, %v, %s", code, err, refreshed.Bytes())
	}
	retained, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(retained, before) {
		t.Fatalf("failed reissue changed its input: %v", err)
	}

	// An unknown top-level field is refused rather than carried into the
	// reissued lock, where no fingerprint would cover it.
	envelope.Result, envelope.Error = map[string]json.RawMessage{}, nil
	if err := json.Unmarshal(before, &envelope); err != nil {
		t.Fatal(err)
	}
	envelope.Result["futureOptional"] = json.RawMessage(`{"extension":["keep",1]}`)
	withUnknown, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	unknownPath := filepath.Join(t.TempDir(), "unknown.json")
	if err := os.WriteFile(unknownPath, withUnknown, 0600); err != nil {
		t.Fatal(err)
	}
	refreshed.Reset()
	code, err = resultCommandJSON(&refreshed, "plugin-lock", workspace, "", "", unknownPath, false, false, 0)
	envelope.Result, envelope.Error = nil, nil
	if decodeErr := json.Unmarshal(refreshed.Bytes(), &envelope); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if code != 2 || err != nil || envelope.OK || envelope.Result != nil ||
		envelope.Error == nil || envelope.Error.Code != resultCodeInvalidPluginLock ||
		!strings.Contains(envelope.Error.Message, `unknown top-level field "futureOptional"`) {
		t.Fatalf("unknown lock field should fail without a replacement: %d, %v, %s", code, err, refreshed.Bytes())
	}
}
