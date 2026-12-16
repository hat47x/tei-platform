package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A newer compatible provider no longer supplies a required capability. The
// candidate used to contain both versions, report success, and fail on the
// very next locked read. Check the second environment, not just the first.
func TestPluginLockOutProtectsTheLastReadableSelection(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspace := t.TempDir()
	writeOptionalFixture(t, workspace, true)
	writeWorkspaceFile(t, workspace, "plugins/needy/plugin.tei",
		strings.Replace(optionalFixtureNeedy, "capability optional ", "capability ", 1))
	writeWorkspaceFile(t, workspace, "environments/aaa/environment.tei", "environment aaa {\n}\n")
	writeWorkspaceFile(t, workspace, "environments/test/environment.tei",
		"environment test {\n    plugin tei.opt.needy ^1\n    plugin tei.opt.provider ^1\n}\n")
	path := filepath.Join(workspace, filepath.FromSlash(defaultWorkspaceLockPath))
	update := func() ([]byte, int) {
		return runCLIProcess(t, binary, "plugin-lock", "-workspace", workspace, "-out", path)
	}
	if raw, code := update(); code != 0 {
		t.Fatalf("initial lock: exit %d: %s", code, raw)
	}
	initial, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]json.RawMessage
	if err := json.Unmarshal(initial, &lock); err != nil {
		t.Fatal(err)
	}
	lock["formatVersion"] = json.RawMessage("4")
	lock["generationInputs"] = json.RawMessage(`[{"kind":"target-contract","id":"example.target","version":"1.0.0","digest":"sha256:1111111111111111111111111111111111111111111111111111111111111111"}]`)
	lock["exampleExtension"] = json.RawMessage(`{"keep":true}`)
	previous, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, previous, 0o644); err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(optionalFixtureProvider, "v1.0.0", "v1.1.0", 1)
	writeWorkspaceFile(t, workspace, "plugins/replacement/plugin.tei",
		strings.Replace(next, "runtime.opt.observed", "runtime.opt.other", 1))

	refuse := func() {
		t.Helper()
		raw, code := update()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil || code != 2 || envelope.OK ||
			envelope.Error == nil || envelope.Error.Code != resultCodePluginLockFailed ||
			!strings.Contains(envelope.Error.Message, "test") {
			t.Fatalf("replacement: exit %d: %s (%v)", code, raw, err)
		}
		reservation := filepath.Join(workspace, filepath.FromSlash(pluginLockUpdateReservation))
		if _, err := os.Stat(reservation); !os.IsNotExist(err) {
			t.Fatalf("update reservation left behind: %v", err)
		}
	}
	refuse()
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("refused replacement changed the previous lock: %s (%v)", got, err)
	}
	if raw, code := runCLIProcess(t, binary, "plugin-runtime-plan", "-workspace", workspace,
		"-environment", "test", "-plugin-lock", path); code != 0 {
		t.Fatalf("previous selection: exit %d: %s", code, raw)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	refuse()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("refused first write created a lock: %v", err)
	}
}
