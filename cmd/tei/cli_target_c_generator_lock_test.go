package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

func TestTargetCommandCGeneratorExecutableLock(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("running executable verification uses Linux procfs")
	}
	binary := sharedCLIBinary(t)
	digest, err := digestOfFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	workspace := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "date")
	lockPath := filepath.Join(root, "lock.json")
	writeLock := func(lock plugin.Lock) []byte {
		t.Helper()
		lock.FormatVersion = plugin.CodegenLockFormatVersion
		raw, err := json.MarshalIndent(lock, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, '\n')
		if err := os.WriteFile(lockPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	pin := plugin.LockedGenerationInput{
		Kind: plugin.GenerationInputGeneratorExecutable, ID: "tei/target-generator-c", Version: "1.0.0", Digest: digest,
	}
	run := func(dir, workspace string, flags ...string) ([]byte, int) {
		t.Helper()
		args := []string{"target", "-target", "c", "-generator-lock", lockPath,
			"-workspace", workspace, "-out", dir, "-no-checkout"}
		return runCLIProcess(t, binary, append(args, flags...)...)
	}
	rawLock := writeLock(plugin.Lock{GenerationInputs: []plugin.LockedGenerationInput{pin}})
	existing := filepath.Join(root, "published")
	if result, code := run(existing, workspace, "-source-inventory", "-atomic"); code != 0 {
		t.Fatalf("matched pin: exit=%d result=%s", code, result)
	}
	const replayName = "c-replay-settings.json"
	wantReplay := []byte("{\"schema\":\"tei.codegen.c-replay-settings/draft.1\",\"target\":\"c\",\"observeCheckout\":false,\"sourceInventory\":true,\"atomic\":true}\n")
	if raw := readGenerationFile(t, existing, replayName); !bytes.Equal(raw, wantReplay) {
		t.Fatalf("wrong effective settings: %s", raw)
	}
	snapshot := func(dir string) map[string]string {
		t.Helper()
		files := make(map[string]string)
		err := fs.WalkDir(os.DirFS(dir), ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				files[path+"/"] = ""
			} else {
				files[path] = string(readGenerationFile(t, dir, path))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	original := snapshot(existing)
	relocatedWorkspace := filepath.Join(root, "restored-workspace")
	if err := os.CopyFS(relocatedWorkspace, os.DirFS(workspace)); err != nil {
		t.Fatal(err)
	}
	relocatedOutput := filepath.Join(root, "restored-publication")
	if result, code := run(relocatedOutput, relocatedWorkspace, "-source-inventory", "-atomic"); code != 0 {
		t.Fatalf("replay at new paths: exit=%d result=%s", code, result)
	}
	if !maps.Equal(original, snapshot(relocatedOutput)) {
		t.Fatal("replay at new paths changed the publication")
	}
	plain := filepath.Join(root, "ordinary")
	result, code := run(plain, workspace)
	if code != 0 {
		t.Fatalf("matched pin with default publication: exit=%d result=%s", code, result)
	}
	var report struct{ Result targetResult }
	if err := json.Unmarshal(result, &report); err != nil {
		t.Fatal(err)
	}
	if manifest := readGenerationFile(t, plain, "codegen-manifest.json"); record.Fingerprint(manifest) != report.Result.ManifestDigest {
		t.Fatal("the locked default publication did not report its manifest digest")
	}
	found := false
	for _, entry := range report.Result.Files {
		if entry.Path == replayName {
			raw := readGenerationFile(t, plain, replayName)
			want := []byte("{\"schema\":\"tei.codegen.c-replay-settings/draft.1\",\"target\":\"c\",\"observeCheckout\":false,\"sourceInventory\":false,\"atomic\":false}\n")
			if !bytes.Equal(raw, want) || entry.SHA256 != record.DigestHex(raw) {
				t.Fatalf("wrong bound default settings: %s", raw)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("manifest omitted the effective settings")
	}
	published := readGenerationFile(t, existing, "input-record.json")
	var input record.InputRecord
	if err := json.Unmarshal(published, &input); err != nil {
		t.Fatal(err)
	}
	want := record.ExternalInput{
		ID: "generator-executable:tei/target-generator-c", Version: "1.0.0", Digest: digest,
	}
	if input.Lock != record.Fingerprint(rawLock) || len(input.ExternalInputs) != 1 ||
		input.ExternalInputs[0] != want || input.Generator.SourceDigest != "" {
		t.Fatalf("wrong lock or executable observation: %+v", input)
	}

	wrong := pin
	wrong.Digest = record.Fingerprint([]byte("different generator executable"))
	authoring := plugin.LockedGenerationInput{
		Kind: plugin.GenerationInputAuthoring, ID: "tei/authoring", Version: "1.0.0", Digest: wrong.Digest,
	}
	const dedicated = "dedicated file containing only its executable pin"
	for _, tc := range []struct {
		name string
		lock plugin.Lock
		want string
	}{
		{name: "missing", want: "is not in the lock"},
		{name: "mismatched", lock: plugin.Lock{GenerationInputs: []plugin.LockedGenerationInput{wrong}}, want: "digest differs from the lock"},
		{name: "shared_runtime", lock: plugin.Lock{
			Environments:     []plugin.EnvironmentLock{{Environment: "development"}},
			GenerationInputs: []plugin.LockedGenerationInput{pin},
		}, want: dedicated},
		{name: "additional_input", lock: plugin.Lock{
			GenerationInputs: []plugin.LockedGenerationInput{pin, authoring},
		}, want: dedicated},
		{name: "generator_source", lock: plugin.Lock{
			Generators: []plugin.LockedGenerator{{
				Identity: plugin.Identity{ID: "tei/another-generator", Version: "1.0.0"}, SourceDigest: wrong.Digest,
			}},
			GenerationInputs: []plugin.LockedGenerationInput{pin},
		}, want: dedicated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeLock(tc.lock)
			fresh := filepath.Join(root, tc.name)
			for _, dest := range []string{existing, fresh} {
				// The lock must be checked even before trying to load this absent Workspace.
				result, code := run(dest, filepath.Join(root, "missing-workspace"), "-source-inventory", "-atomic")
				var envelope targetEnvelope
				if err := json.Unmarshal(result, &envelope); err != nil {
					t.Fatalf("target did not report a JSON envelope: %v; output=%s", err, result)
				}
				if code != 2 || envelope.OK || envelope.Error == nil ||
					envelope.Error.Code != "INVALID_PLUGIN_LOCK" || !strings.Contains(envelope.Error.Message, tc.want) {
					t.Fatalf("exit=%d result=%s", code, result)
				}
			}
			if _, err := os.Lstat(fresh); !os.IsNotExist(err) {
				t.Fatalf("refused generation created its destination: %v", err)
			}
			if !maps.Equal(original, snapshot(existing)) {
				t.Fatal("refused generation modified the previous publication")
			}
		})
	}
}
