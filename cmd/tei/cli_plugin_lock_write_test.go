package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

func TestPluginLockOutUpdatesRuntimeAndPreservesGenerationPins(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := os.CopyFS(workspace, os.DirFS(referenceWorkspacePath())); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspace, filepath.FromSlash(defaultWorkspaceLockPath))
	read := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(raw []byte) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(want int, args ...string) []byte {
		t.Helper()
		base := []string{"plugin-lock", "-workspace", workspace, "-out", path}
		out, code := runCLIProcess(t, binary, append(base, args...)...)
		if code != want {
			t.Fatalf("plugin-lock exit %d, want %d: %s", code, want, out)
		}
		return out
	}
	run(0)
	var lock map[string]json.RawMessage
	if err := json.Unmarshal(read(), &lock); err != nil {
		t.Fatal(err)
	}
	lock["formatVersion"] = json.RawMessage("4")
	lock["generators"] = json.RawMessage(`[{"id":"example.generator","version":"1.0.0","sourceDigest":"sha256:1111111111111111111111111111111111111111111111111111111111111111"}]`)
	lock["generationInputs"] = json.RawMessage(`[{"kind":"generator-executable","id":"tei/target-generator-c","version":"1.0.0","digest":"sha256:2222222222222222222222222222222222222222222222222222222222222222"}]`)
	lock["exampleExtension"] = json.RawMessage(`{"keep":["value",1]}`)
	expectedEnvironments := bytes.Clone(lock["environments"])
	lock["environments"] = json.RawMessage("[]")
	stale, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	write(stale)
	run(0)
	updated := read()
	var result map[string]json.RawMessage
	if err := json.Unmarshal(updated, &result); err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	for _, name := range []string{"formatVersion", "generators", "generationInputs", "exampleExtension", "environments"} {
		compact.Reset()
		if err := json.Compact(&compact, result[name]); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := lock[name]
		if name == "environments" {
			want = expectedEnvironments
		}
		var expected bytes.Buffer
		if err := json.Compact(&expected, want); err != nil || !bytes.Equal(compact.Bytes(), expected.Bytes()) {
			t.Fatalf("%s: got %s, want %s, err=%v", name, compact.Bytes(), expected.Bytes(), err)
		}
	}
	if out, code := runCLIProcess(t, binary, "plugin-runtime-plan", "-workspace", workspace,
		"-environment", "development", "-plugin-lock", path); code != 0 {
		t.Fatalf("runtime reader exit %d: %s", code, out)
	}
	run(0)
	run(2, "-environment", "development")
	reservation := filepath.Join(workspace, filepath.FromSlash(pluginLockUpdateReservation))
	if err := os.Mkdir(reservation, 0o700); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(reservation, "plugin-lock.json")
	interrupted := []byte(`{"formatVersion":`)
	if err := os.WriteFile(staged, interrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := run(2); !bytes.Contains(out, []byte("confirm no writer is active")) {
		t.Fatalf("missing recovery guidance: %s", out)
	}
	if !bytes.Equal(read(), updated) {
		t.Fatal("repeated or refused update changed the lock")
	}
	if raw, err := os.ReadFile(staged); err != nil || !bytes.Equal(raw, interrupted) {
		t.Fatalf("refused update changed the staged file: %q, %v", raw, err)
	}
	if err := os.Remove(staged); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(reservation); err != nil {
		t.Fatal(err)
	}
	run(0)
	if !bytes.Equal(read(), updated) {
		t.Fatal("retry after recovery changed the committed lock")
	}
	broken := []byte("malformed lock\n")
	write(broken)
	run(2)
	if !bytes.Equal(read(), broken) {
		t.Fatal("invalid lock was overwritten")
	}
}

func TestPluginLockOutRejectsAStaleUpdateSnapshot(t *testing.T) {
	for _, name := range []string{"existing lock changed", "missing lock created"} {
		t.Run(name, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if err := root.Mkdir(".tei", 0o755); err != nil {
				t.Fatal(err)
			}
			var observed []byte
			if name == "existing lock changed" {
				const old = `{"formatVersion":2,"environments":[]}`
				if err := root.WriteFile(defaultWorkspaceLockPath, []byte(old), 0o644); err != nil {
					t.Fatal(err)
				}
				observed, err = readWorkspacePluginLock(root)
				if err != nil {
					t.Fatal(err)
				}
			}
			// Another writer has already committed before this attempt
			// finishes resolving the Workspace and reserves its write.
			pin := plugin.LockedGenerationInput{
				Kind: plugin.GenerationInputGeneratorExecutable, ID: "test-generator/linux/amd64",
				Version: "1.0.0", Digest: record.Fingerprint([]byte("new executable")),
			}
			committed, err := writeWorkspacePluginLock(root, observed, plugin.Catalog{}, nil, &pin)
			if err != nil || !slices.Equal(committed.GenerationInputs, []plugin.LockedGenerationInput{pin}) {
				t.Fatalf("preceding update did not save the pin: %+v, %v", committed, err)
			}
			newer, err := readWorkspacePluginLock(root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := writeWorkspacePluginLock(root, observed, plugin.Catalog{}, nil, nil); err == nil ||
				!strings.Contains(err.Error(), "changed during the update") {
				t.Fatalf("stale update: %v", err)
			}
			if got, err := root.ReadFile(defaultWorkspaceLockPath); err != nil || !bytes.Equal(got, newer) {
				t.Fatalf("newer lock changed: %s, %v", got, err)
			}
			if _, err := root.Stat(pluginLockUpdateReservation); !os.IsNotExist(err) {
				t.Fatalf("update reservation was left behind: %v", err)
			}
		})
	}
}

func TestPluginLockOutPinsTheRunningGenerator(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("running executable observation requires Linux procfs")
	}
	binary := sharedCLIBinary(t)
	digest, err := digestOfFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := os.CopyFS(workspace, os.DirFS(referenceWorkspacePath())); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(workspace, filepath.FromSlash(defaultWorkspaceLockPath))
	run := func(want int, args ...string) {
		t.Helper()
		out, code := runCLIProcess(t, binary, append([]string{"plugin-lock", "-workspace", workspace}, args...)...)
		if code != want {
			t.Fatalf("plugin-lock exit %d, want %d: %s", code, want, out)
		}
	}
	run(0, "-out", lockPath, "-pin-generator", "c")
	run(0, "-out", lockPath, "-pin-generator", "go")
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	var lock plugin.Lock
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	platform := "/linux/" + runtime.GOARCH
	want := []plugin.LockedGenerationInput{
		{Kind: plugin.GenerationInputGeneratorExecutable, ID: "tei/target-generator-c" + platform, Version: "1.0.0", Digest: digest},
		{Kind: plugin.GenerationInputGeneratorExecutable, ID: "tei.targetgen/go-application/v0" + platform, Version: "1.0.0", Digest: digest},
	}
	if lock.FormatVersion != 4 || !slices.Equal(lock.GenerationInputs, want) || len(lock.Environments) == 0 {
		t.Fatalf("wrong platform-specific lock: %+v", lock)
	}
	run(0, "-out", lockPath, "-pin-generator", "c")
	run(2, "-pin-generator", "go")
	run(2, "-out", lockPath, "-pin-generator", "other")
	if after, err := os.ReadFile(lockPath); err != nil || !bytes.Equal(after, raw) {
		t.Fatalf("identical or rejected pin changed the lock: %v", err)
	}
}
