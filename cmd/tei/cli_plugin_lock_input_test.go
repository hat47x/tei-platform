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

// The CLI that writes a Runtime-only lock returns a supplied lock unchanged
// when its Runtime pins still hold. It reads no Generator Source or generation
// input, so a lock with generation pins fails before emitting a replacement
// instead of re-emitting pins nobody verified.
func TestPluginLockReissueRefusesUnverifiedGenerationPins(t *testing.T) {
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
	decode := func(raw []byte) {
		t.Helper()
		envelope.SchemaVersion, envelope.OK, envelope.Result, envelope.Error = "", false, nil, nil
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("not one envelope: %v (%s)", err, raw)
		}
	}
	write := func(name string, value any) (string, []byte) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path, raw
	}
	reissue := func(path, environment string, environmentSpecified bool) (int, []byte) {
		t.Helper()
		var out bytes.Buffer
		code, err := resultCommandJSON(&out, "plugin-lock", workspace, "", environment, path, false, environmentSpecified, 0)
		if err != nil {
			t.Fatalf("reissue: %v", err)
		}
		return code, out.Bytes()
	}
	refused := func(name string, code int, body []byte, path string, before []byte, want string) {
		t.Helper()
		decode(body)
		if code != 2 || envelope.OK || envelope.Result != nil || envelope.Error == nil ||
			envelope.Error.Code != resultCodeInvalidPluginLock || !strings.Contains(envelope.Error.Message, want) {
			t.Fatalf("%s should fail without a replacement, naming %q: %d, %s", name, want, code, body)
		}
		if retained, err := os.ReadFile(path); err != nil || !bytes.Equal(retained, before) {
			t.Fatalf("%s: failed reissue changed its input: %v", name, err)
		}
	}

	// A Runtime-only lock whose pins still hold comes back unchanged.
	decode(baseline.Bytes())
	if !envelope.OK {
		t.Fatalf("initial lock envelope: %s", baseline.Bytes())
	}
	runtimeOnly := envelope.Result
	runtimePath, _ := write("runtime.json", envelope)
	code, body := reissue(runtimePath, "", false)
	want, err := json.Marshal(runtimeOnly)
	if err != nil {
		t.Fatal(err)
	}
	decode(body)
	got, err := json.Marshal(envelope.Result)
	if code != 0 || err != nil || !bytes.Equal(want, got) {
		t.Fatalf("reissue changed a Runtime-only lock: %d, %v\nwant %s\ngot  %s", code, err, want, got)
	}

	// Dummy digests are well formed but match no Source: they are refused.
	pinned := map[string]json.RawMessage{}
	for name, value := range runtimeOnly {
		pinned[name] = value
	}
	pinned["formatVersion"] = json.RawMessage("4")
	pinned["generators"] = json.RawMessage(`[{"id":"sample.positive","version":"1.0.0","sourceDigest":"sha256:0000000000000000000000000000000000000000000000000000000000000001"}]`)
	pinned["generationInputs"] = json.RawMessage(`[{"kind":"target-contract","id":"sample","version":"1","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000002"}]`)
	envelope.SchemaVersion, envelope.OK, envelope.Result, envelope.Error = "tei.cli.plugin-lock/v0", true, pinned, nil
	pinnedPath, pinnedBefore := write("pinned.json", envelope)
	code, body = reissue(pinnedPath, "", false)
	refused("unverified generation pins", code, body, pinnedPath, pinnedBefore, "cannot be verified without their Sources")

	// A changed environment scope is refused before any generation pin.
	code, body = reissue(pinnedPath, "development", true)
	refused("changed environment scope", code, body, pinnedPath, pinnedBefore, "environment scope")
}

// A lock that records unknown top-level fields but no generation pins still
// comes back through the reissue with those fields kept (#6726).
func TestPluginLockReissuePreservesUnknownTopLevelFields(t *testing.T) {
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
	envelope.Result["futureOptional"] = json.RawMessage(`{"extension":["keep",1]}`)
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
		t.Fatalf("reissue changed a lock with unknown fields: %v\nwant %s\ngot  %s", err, expectedResult, actualResult)
	}
}
