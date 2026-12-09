package main

import (
	"bytes"
	"encoding/json"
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
	writeLock := func(inputs ...plugin.LockedGenerationInput) []byte {
		t.Helper()
		raw, err := json.MarshalIndent(plugin.Lock{FormatVersion: 4, GenerationInputs: inputs}, "", "  ")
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
	run := func(dir, workspace string) ([]byte, int) {
		t.Helper()
		return runCLIProcess(t, binary, "target", "-target", "c", "-generator-lock", lockPath,
			"-workspace", workspace, "-out", dir, "-no-checkout", "-source-inventory", "-atomic")
	}
	rawLock := writeLock(pin)
	existing := filepath.Join(root, "published")
	if result, code := run(existing, workspace); code != 0 {
		t.Fatalf("matched pin: exit=%d result=%s", code, result)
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
	for _, tc := range []struct {
		name   string
		inputs []plugin.LockedGenerationInput
		want   string
	}{
		{name: "missing", want: "is not in the lock"},
		{name: "mismatched", inputs: []plugin.LockedGenerationInput{wrong}, want: "digest differs from the lock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeLock(tc.inputs...)
			fresh := filepath.Join(root, tc.name)
			for _, dest := range []string{existing, fresh} {
				// The lock must be checked even before trying to load this absent Workspace.
				result, code := run(dest, filepath.Join(root, "missing-workspace"))
				if code != 2 || !strings.Contains(string(result), tc.want) {
					t.Fatalf("exit=%d result=%s", code, result)
				}
			}
			if _, err := os.Lstat(fresh); !os.IsNotExist(err) {
				t.Fatalf("refused generation created its destination: %v", err)
			}
			if !bytes.Equal(readGenerationFile(t, existing, "input-record.json"), published) {
				t.Fatal("refused generation modified the previous input record")
			}
		})
	}
}
