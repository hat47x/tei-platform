package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodePluginLockFileAcceptsBareAndSuccessfulEnvelope(t *testing.T) {
	lock := `{"formatVersion":2,"environments":[]}`
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "bare", raw: lock},
		{name: "envelope without mode", raw: `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"result":` + lock + `}`},
		{name: "environment envelope", raw: `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"mode":"environment","result":` + lock + `}`},
		{name: "additive top-level field", raw: `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"mode":"environment","future":true,"result":` + lock + `}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lock.json")
			if err := os.WriteFile(path, []byte(tc.raw), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := decodePluginLockFile(path)
			if err != nil {
				t.Fatalf("valid lock was refused: %v", err)
			}
			if got.FormatVersion != 2 {
				t.Fatalf("unexpected lock: %+v", got)
			}
		})
	}
}

func TestDecodePluginLockFileRejectsInvalidEnvelope(t *testing.T) {
	lock := `{"formatVersion":2,"environments":[]}`
	valid := `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"mode":"environment","result":` + lock + `}`
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{name: "wrong schema", raw: strings.Replace(valid, "tei.cli.plugin-lock/v0", "tei.cli.other/v0", 1), want: "schemaVersion"},
		{name: "failed", raw: strings.Replace(valid, `"ok":true`, `"ok":false`, 1), want: "successful"},
		{name: "error present", raw: strings.Replace(valid, `"result"`, `"error":{"code":"X","message":"bad"},"result"`, 1), want: "successful"},
		{name: "wrong mode", raw: strings.Replace(valid, `"mode":"environment"`, `"mode":"wrong"`, 1), want: "mode"},
		{name: "missing result", raw: `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"mode":"environment"}`, want: "result"},
		{name: "null result", raw: `{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"mode":"environment","result":null}`, want: "result"},
		{name: "trailing document", raw: valid + ` {}`, want: "after top-level value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lock.json")
			if err := os.WriteFile(path, []byte(tc.raw), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := decodePluginLockFile(path)
			if err == nil {
				t.Fatalf("invalid envelope was accepted: %s", tc.raw)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("refusal does not say %q: %v", tc.want, err)
			}
		})
	}
}

func TestPluginInventoryRejectsFailedLockEnvelopeAsInvalidPluginLock(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")
	lockBody := discoveryRun(t, binary, "plugin-lock", "-workspace", reference, "-environment", "development")
	var produced cliResultEnvelope
	if err := json.Unmarshal(lockBody, &produced); err != nil || !produced.OK {
		t.Fatalf("plugin-lock did not produce a successful envelope: %v (%s)", err, lockBody)
	}
	failed := produced
	failed.OK = false
	failed.Error = &cliFailure{Code: "PLUGIN_RESOLVE_FAILED", Message: "boom"}
	raw, err := json.Marshal(failed)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "failed-lock.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	body, code := runCLIProcess(t, binary, "plugin-inventory", "-workspace", reference,
		"-environment", "development", "-plugin-lock", path)
	if code != 2 {
		t.Fatalf("failed lock envelope exit=%d want=2: %s", code, body)
	}
	var response cliResultEnvelope
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("not an envelope: %v", err)
	}
	if response.OK || response.Error == nil || response.Error.Code != resultCodeInvalidPluginLock {
		t.Fatalf("failed lock envelope was not INVALID_PLUGIN_LOCK: %s", body)
	}
}
