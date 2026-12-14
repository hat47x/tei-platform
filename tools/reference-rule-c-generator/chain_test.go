package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
		{"relation-unique rule", "relation"},
		{"no-overlap rules", "overlap-scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspaceDir := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", tc.fixture)
			loaded, err := workspace.Load(workspaceDir)
			if err != nil {
				t.Fatal(err)
			}
			input, err := workspaceinput.PrepareC(loaded, "", 0)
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
			}
			directDir := filepath.Join(dir, "workspace-generated")
			directReceipt := filepath.Join(dir, "workspace-receipt.json")
			cmd := exec.Command(binary, "-workspace", workspaceDir, "-out", directDir, "-artifact-out", directReceipt)
			if raw, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("the Workspace CLI did not run: %v\n%s", err, raw)
			}
			directReceiptRaw, err := os.ReadFile(directReceipt)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(directReceiptRaw, receiptRaw) {
				t.Fatalf("Workspace and JSON inputs produced different receipts:\n%s\n%s", directReceiptRaw, receiptRaw)
			}
			// Both routes emit the same bytes as cemit.
			direct := cemit.Emit(input)
			if err := direct.Err(); err != nil {
				t.Fatal(err)
			}
			for _, file := range direct.Files {
				for _, where := range []string{outDir, directDir} {
					onDisk, err := os.ReadFile(filepath.Join(where, file.Path))
					if err != nil {
						t.Fatalf("%s: %v", file.Path, err)
					}
					if !bytes.Equal(onDisk, file.Content) {
						t.Errorf("%s in %s differs from the in-process emit", file.Path, where)
					}
				}
			}
		})
	}
}

func TestWorkspaceCLIRefusesMissingOperatorSelection(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "decimal")
	workspaceDir := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspaceDir, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(workspaceDir, "tei.workspace.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	unselected, _, found := bytes.Cut(raw, []byte("implementations:"))
	if !found {
		t.Fatal("missing implementation selection in test fixture")
	}
	if err := os.WriteFile(manifest, unselected, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	receipt := filepath.Join(root, "receipt.json")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-workspace", workspaceDir, "-out", out, "-artifact-out", receipt}, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "sales.order_line.quantity_within_limit") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, path := range []string{out, receipt} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("a failed Workspace preparation wrote %s: %v", path, err)
		}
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

func TestWorkspaceCLIRefusesInvalidOverlapScope(t *testing.T) {
	source := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "overlap-scope")
	for _, tc := range []struct {
		name string
		file string
		from string
		to   string
		code string
	}{
		{"single-valued relation", "membership.tei", "membership many", "membership one", "SEMANTIC_VALIDATION_RELATION_NOT_MANY"},
		{"group outside the relation", "periods.tei.md", "organization.membership.person_id", "organization.department.name", "SEMANTIC_VALIDATION_ATTRIBUTE_OUTSIDE_RELATION_TARGET"},
		{"time instant instead of date", "membership.tei", "CalendarDay from std.date", "CalendarDay from std.datetime", "SEMANTIC_VALIDATION_NO_OVERLAP_REQUIRES_DATE_ATTRIBUTES"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			workspaceDir := filepath.Join(root, "workspace")
			if err := os.CopyFS(workspaceDir, os.DirFS(source)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(workspaceDir, "semantic", tc.file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(raw, []byte(tc.from)) != 1 {
				t.Fatal("test edit must match exactly once")
			}
			if err := os.WriteFile(path, bytes.Replace(raw, []byte(tc.from), []byte(tc.to), 1), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(root, "out")
			receipt := filepath.Join(root, "receipt.json")
			var stdout, stderr bytes.Buffer
			code := run([]string{"-workspace", workspaceDir, "-out", out, "-artifact-out", receipt}, &stdout, &stderr)
			if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.code) {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want %s", code, stdout.String(), stderr.String(), tc.code)
			}
			for _, path := range []string{out, receipt} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("invalid scope published %s: %v", path, err)
				}
			}
		})
	}
}
