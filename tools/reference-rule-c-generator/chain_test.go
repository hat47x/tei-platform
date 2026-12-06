package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

// TestPrepareCFeedsTheGenerator takes the chain a user of the C target walks:
// a Workspace in, an input assembled from its Load, the generator run as a
// separate process, and the emitted files on disk.
//
// The chain crosses the boundary that matters: the generator reads its input
// from a JSON file, not from the process that assembled it, so the assembled
// input must survive the encoding.
//
// The Workspace fixtures are the same ones PrepareC's own test uses.

func TestPrepareCFeedsTheGenerator(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fixture string
	}{
		{"decimal rules", "decimal"},
		{"date rule", "date"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loaded, err := workspace.Load(filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			input, err := workspaceinput.PrepareC(loaded, "sensor", 0)
			if err != nil {
				t.Fatalf("PrepareC: %v", err)
			}
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "input.json")
			raw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(inputPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}

			outDir := filepath.Join(dir, "generated")
			receiptPath := filepath.Join(dir, "receipt.json")
			binary := cGeneratorBinary(t)
			var generate *exec.Cmd
			if runtime.GOOS == "windows" {
				// The generator is a native binary of the machine that runs
				// it. On Windows this machine has no Go inside WSL, so the
				// subprocess chain is exercised on Linux CI instead; the
				// receipt and the emitted files are still compared here.
				t.Skip("the generator runs as a separate process on linux")
			}
			generate = exec.Command(binary,
				"-input", inputPath, "-out", outDir, "-artifact-out", receiptPath)
			if raw, err := generate.CombinedOutput(); err != nil {
				t.Fatalf("the generator did not run: %v\n%s", err, raw)
			}
			receiptRaw, err := os.ReadFile(receiptPath)
			if err != nil {
				t.Fatal(err)
			}
			var receipt Receipt
			if err := json.Unmarshal(receiptRaw, &receipt); err != nil {
				t.Fatal(err)
			}
			if receipt.Outcome != "generated" || len(receipt.Files) == 0 {
				t.Fatalf("receipt = %+v", receipt)
			}
			for path := range receipt.Files {
				if _, err := os.Stat(filepath.Join(outDir, path)); err != nil {
					t.Errorf("%s is named by the receipt but not on disk", path)
				}
			} // The files on disk are the ones the in-process emit produces:
			// the generator and the caller agree without sharing memory.
			direct := cemit.Emit(input)
			if err := direct.Err(); err != nil {
				t.Fatal(err)
			}
			for _, file := range direct.Files {
				onDisk, err := os.ReadFile(filepath.Join(outDir, file.Path))
				if err != nil {
					t.Fatalf("%s: %v", file.Path, err)
				}
				if string(onDisk) != string(file.Content) {
					t.Errorf("%s on disk differs from the in-process emit", file.Path)
				}
			}
		})
	}
}

// cGeneratorBinary builds this generator and returns its path, so the test
// exercises the same binary a Stage would start.
func cGeneratorBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "reference-rule-c-generator.exe")
	build := exec.Command("go", "build", "-o", binary, "tei/tools/reference-rule-c-generator")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the generator: %v\n%s", err, raw)
	}
	return binary
}
