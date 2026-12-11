package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

func TestTargetUsesTheSharedGeneratorExecutablePin(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("running executable observation requires Linux procfs")
	}
	first := sharedCLIBinary(t)
	second := filepath.Join(t.TempDir(), "tei-second")
	build := exec.Command("go", "build", "-ldflags=-buildid=shared-lock-negative-control", "-o", second, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build second CLI: %v\n%s", err, output)
	}
	firstDigest, err := digestOfFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondDigest, err := digestOfFile(second)
	if err != nil || secondDigest == firstDigest {
		t.Fatalf("second binary must differ: %s, %v", secondDigest, err)
	}
	for _, target := range []struct {
		name, fixture, generator string
	}{
		{"go", referenceWorkspacePath(), "tei.targetgen/go-application/v0"},
		{"c", filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "date"), "tei/target-generator-c"},
	} {
		t.Run(target.name, func(t *testing.T) {
			root := t.TempDir()
			workspace := filepath.Join(root, "workspace")
			if err := os.CopyFS(workspace, os.DirFS(target.fixture)); err != nil {
				t.Fatal(err)
			}
			lockPath := filepath.Join(workspace, filepath.FromSlash(defaultWorkspaceLockPath))
			if err := os.Remove(lockPath); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			snapshot := func(dir string) map[string]string {
				t.Helper()
				files := make(map[string]string)
				err := fs.WalkDir(os.DirFS(dir), ".", func(path string, entry fs.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if !entry.IsDir() {
						files[path] = string(readGenerationFile(t, dir, path))
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return files
			}
			run := func(binary, out string, want int, message string) {
				t.Helper()
				stdout, code := runCLIProcess(t, binary, "target", "-target", target.name, "-workspace", workspace,
					"-out", out, "-no-checkout", "-atomic")
				var result targetEnvelope
				if err := json.Unmarshal(stdout, &result); err != nil || code != want ||
					(want == 0 && !result.OK) ||
					(want != 0 && (result.Error == nil || result.Error.Code != "INVALID_PLUGIN_LOCK" ||
						!strings.Contains(result.Error.Message, message))) {
					t.Fatalf("target exit %d, want %d: %s (%v)", code, want, stdout, err)
				}
			}
			unlocked := filepath.Join(root, "unlocked")
			run(first, unlocked, 0, "")
			if out, code := runCLIProcess(t, first, "plugin-lock", "-workspace", workspace, "-out", lockPath,
				"-pin-generator", target.name); code != 0 {
				t.Fatalf("pin writer exit %d: %s", code, out)
			}
			published := filepath.Join(root, "published")
			run(first, published, 0, "")
			before := snapshot(published)
			var input record.InputRecord
			if err := json.Unmarshal([]byte(before["input-record.json"]), &input); err != nil {
				t.Fatal(err)
			}
			want := record.ExternalInput{ID: "generator-executable:" + target.generator + "/linux/" + runtime.GOARCH,
				Version: "1.0.0", Digest: firstDigest}
			if input.Lock != "" || input.Generator.ID != target.generator {
				t.Fatalf("wrong input record: %+v", input)
			}
			pinCount := 0
			for _, pin := range input.ExternalInputs {
				if pin == want {
					pinCount++
				}
			}
			_, hasExtraSettings := before["c-replay-settings.json"]
			if pinCount != 1 || hasExtraSettings {
				t.Fatalf("wrong generation evidence: %+v", input.ExternalInputs)
			}
			fresh := filepath.Join(root, "refused")
			run(second, fresh, 2, "digest differs")
			run(second, published, 2, "digest differs")
			if _, err := os.Lstat(fresh); !os.IsNotExist(err) || !maps.Equal(before, snapshot(published)) {
				t.Fatalf("failed verification changed a publication: %v", err)
			}
			raw := readGenerationFile(t, workspace, defaultWorkspaceLockPath)
			var lock plugin.Lock
			if err := json.Unmarshal(raw, &lock); err != nil {
				t.Fatal(err)
			}
			writeLock := func() {
				t.Helper()
				raw, err := json.Marshal(lock)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(lockPath, raw, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			lock.Environments = []plugin.EnvironmentLock{{Environment: "runtime-only"}}
			unrelatedPin := lock.GenerationInputs[0]
			unrelatedPin.ID = target.generator + "/test-os/" + runtime.GOARCH
			unrelatedPin.Digest = secondDigest
			lock.GenerationInputs = append(lock.GenerationInputs, unrelatedPin)
			writeLock()
			after := filepath.Join(root, "after-runtime-change")
			run(first, after, 0, "")
			if !maps.Equal(before, snapshot(after)) {
				t.Fatal("Runtime and unrelated pin changes altered the publication")
			}
			if out, code := runCLIProcess(t, second, "plugin-lock", "-workspace", workspace, "-out", lockPath,
				"-pin-generator", target.name); code != 0 {
				t.Fatalf("explicit pin update exit %d: %s", code, out)
			}
			var updated plugin.Lock
			if err := json.Unmarshal(readGenerationFile(t, workspace, defaultWorkspaceLockPath), &updated); err != nil {
				t.Fatal(err)
			}
			secondPin := lock.GenerationInputs[0]
			secondPin.Digest = secondDigest
			if !slices.Equal(updated.GenerationInputs, []plugin.LockedGenerationInput{secondPin, unrelatedPin}) {
				t.Fatalf("explicit pin update changed the wrong inputs: %+v", updated.GenerationInputs)
			}
			repinned := filepath.Join(root, "repinned")
			run(second, repinned, 0, "")
			var repinnedInput record.InputRecord
			if err := json.Unmarshal(readGenerationFile(t, repinned, "input-record.json"), &repinnedInput); err != nil {
				t.Fatal(err)
			}
			secondInput := want
			secondInput.Digest = secondDigest
			if !slices.Contains(repinnedInput.ExternalInputs, secondInput) || slices.Contains(repinnedInput.ExternalInputs, want) {
				t.Fatalf("wrong evidence after explicit pin update: %+v", repinnedInput.ExternalInputs)
			}
			run(first, fresh, 2, "digest differs")
			lock.GenerationInputs[0].Version = "9.0.0"
			writeLock()
			run(first, fresh, 2, "version differs")
			if target.name == "c" {
				lock.Environments = nil
				lock.GenerationInputs = lock.GenerationInputs[:1]
				lock.GenerationInputs[0].Version = want.Version
				lock.GenerationInputs[0].ID = target.generator
				writeLock()
				run(first, fresh, 2, "has no platform")
				run(first, published, 2, "has no platform")
				if _, err := os.Lstat(fresh); !os.IsNotExist(err) || !maps.Equal(before, snapshot(published)) {
					t.Fatalf("an unmigrated lock changed a publication: %v", err)
				}
				legacy := filepath.Join(root, "legacy")
				if out, code := runCLIProcess(t, first, "target", "-target", "c", "-workspace", workspace,
					"-out", legacy, "-no-checkout", "-generator-lock", lockPath); code != 0 {
					t.Fatalf("explicit legacy lock exit %d: %s", code, out)
				}
				legacyLock := filepath.Join(root, "legacy-lock.json")
				if err := os.WriteFile(legacyLock, readGenerationFile(t, workspace, defaultWorkspaceLockPath), 0o644); err != nil {
					t.Fatal(err)
				}
				sharedPin := secondPin
				sharedPin.Digest = firstDigest
				lock.GenerationInputs = []plugin.LockedGenerationInput{sharedPin}
				writeLock()
				if out, code := runCLIProcess(t, first, "target", "-target", "c", "-workspace", workspace,
					"-out", fresh, "-no-checkout", "-generator-lock", legacyLock); code != 2 || !bytes.Contains(out, []byte("cannot be used together")) {
					t.Fatalf("simultaneous shared and legacy lock exit %d: %s", code, out)
				}
				if _, err := os.Lstat(fresh); !os.IsNotExist(err) {
					t.Fatalf("simultaneous lock selection changed the publication: %v", err)
				}
			}
			lock.GenerationInputs = []plugin.LockedGenerationInput{unrelatedPin}
			writeLock()
			unpinned := filepath.Join(root, "unpinned")
			run(first, unpinned, 0, "")
			if !maps.Equal(snapshot(unlocked), snapshot(unpinned)) {
				t.Fatal("a lock without a target pin changed generation")
			}
			if bytes.Contains([]byte(snapshot(unpinned)["input-record.json"]), []byte("generator-executable:")) {
				t.Fatal("unpinned output records an executable")
			}
			if err := os.WriteFile(lockPath, []byte("{"), 0o644); err != nil {
				t.Fatal(err)
			}
			run(first, fresh, 2, "")
			run(first, published, 2, "")
			if _, err := os.Lstat(fresh); !os.IsNotExist(err) || !maps.Equal(before, snapshot(published)) {
				t.Fatalf("a malformed lock changed a publication: %v", err)
			}
		})
	}
}
