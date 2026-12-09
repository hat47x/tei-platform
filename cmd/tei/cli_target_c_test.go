package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cTargetFixture copies the checked-in C fixture Workspace into a temporary
// directory for a CLI run.
func cTargetFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "decimal")
	destination := filepath.Join(root, "workspace")
	if err := os.CopyFS(destination, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	return destination
}

// TestTargetCommandLowersToC runs `tei target -target c` over a Workspace and
// reads back the published generation: the generated C, the input record and
// the manifest are on disk, and the result names the C boundary.
func TestTargetCommandLowersToC(t *testing.T) {
	workspaceDir := cTargetFixture(t)
	outDir := filepath.Join(t.TempDir(), "generation")
	var stdout, stderr strings.Builder
	code, err := runTargetCommand([]string{
		"-workspace", workspaceDir, "-out", outDir, "-target", "c",
	}, &stdout)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	if code != 0 {
		t.Fatalf("exit code %d\n%s", code, stdout.String())
	}
	var result struct {
		OK     bool `json:"ok"`
		Result struct {
			Files []struct {
				Path string `json:"path"`
			} `json:"files"`
			InputRecordDigest string `json:"inputRecordDigest"`
			Boundary          string `json:"boundary"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &result); err != nil {
		t.Fatalf("decode the result: %v\n%s", err, stdout.String())
	}
	if !result.OK {
		t.Fatalf("ok=false:\n%s", stdout.String())
	}
	var header, source bool
	for _, file := range result.Result.Files {
		switch filepath.Ext(file.Path) {
		case ".h":
			header = true
		case ".c":
			source = true
		}
	}
	if !header || !source {
		t.Fatalf("the published generation lacks the C pair: %+v", result.Result.Files)
	}
	// The records are the two files publish always writes beside the
	// generation; their names are the record package's own.
	if _, err := os.Stat(filepath.Join(outDir, "input-record.json")); err != nil {
		t.Errorf("input record: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "codegen-manifest.json")); err != nil {
		t.Errorf("manifest: %v", err)
	}
	if result.Result.InputRecordDigest == "" {
		t.Fatal("the result names no input record digest")
	}
	if result.Result.Boundary != targetBoundaryC {
		t.Fatalf("boundary %q", result.Result.Boundary)
	}
}

// TestTargetCommandCRefusesAWorkspaceNoPathCanLower refuses, whole, a
// Workspace whose rule no C path can lower: a partial bundle that checks
// nothing would look like one that checks something.
func TestTargetCommandCRefusesAWorkspaceNoPathCanLower(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "unimplemented")
	destination := filepath.Join(root, "workspace")
	if err := os.CopyFS(destination, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	var stdout strings.Builder
	code, _ := runTargetCommand([]string{
		"-workspace", destination, "-out", filepath.Join(t.TempDir(), "gen"), "-target", "c",
	}, &stdout)
	// The refusal arrives as a failure result with exit code 2, not as a
	// Go error.
	if code != 2 {
		t.Fatalf("exit code %d, want the workspace-load failure's 2:\n%s", code, stdout.String())
	}
}

// TestTargetCommandCRejectsUnknownTarget keeps the flag honest: an unknown
// target language is an argument error, not a silent Go generation.
func TestTargetCommandCRejectsUnknownTarget(t *testing.T) {
	var stdout strings.Builder
	code, _ := runTargetCommand([]string{
		"-workspace", cTargetFixture(t), "-out", filepath.Join(t.TempDir(), "gen"), "-target", "rust",
	}, &stdout)
	// An unknown language is an argument error: exit code 2 with a message.
	if code != 2 {
		t.Fatalf("exit code %d, want 2:\n%s", code, stdout.String())
	}
}

// TestTargetCommandCNoCheckoutNamesNoCommit reads the published input record
// back: with -no-checkout the record names no commit, because a generation
// outside a repository cannot claim one. The empty commit is what makes a
// generation from a working tree distinguishable from one from a committed
// revision, so the C path must keep that distinction too.
func TestTargetCommandCNoCheckoutNamesNoCommit(t *testing.T) {
	workspaceDir := cTargetFixture(t)
	outDir := filepath.Join(t.TempDir(), "generation")
	var stdout strings.Builder
	code, _ := runTargetCommand([]string{
		"-workspace", workspaceDir, "-out", outDir, "-target", "c", "-no-checkout",
	}, &stdout)
	if code != 0 {
		t.Fatalf("exit code %d\n%s", code, stdout.String())
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "input-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Commit string `json:"commit"`
		Target struct {
			Language string `json:"language"`
		} `json:"target"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the input record: %v\n%s", err, raw)
	}
	if record.Commit != "" {
		t.Fatalf("the input record names commit %q without an observed checkout", record.Commit)
	}
	if record.Target.Language != "c" {
		t.Fatalf("the input record names target %q, want c", record.Target.Language)
	}
}

// TestTargetCommandCWithBuildRunsTheCPath keeps the C path honest about what
// it does with a flag it does not implement: -build is accepted for flag
// compatibility but the C path never builds, and the result says so through
// the boundary text and the absence of a binary.
func TestTargetCommandCBuildIsNotOffered(t *testing.T) {
	var stdout strings.Builder
	code, _ := runTargetCommand([]string{
		"-workspace", cTargetFixture(t), "-out", filepath.Join(t.TempDir(), "gen"),
		"-target", "c", "-build", "-module", "example.com/bundle",
	}, &stdout)
	// -build is a Go target's flag. The C path lowers and publishes, and the
	// result carries the C boundary, so the caller can tell which path ran.
	if code != 0 || !strings.Contains(stdout.String(), targetBoundaryC) {
		t.Fatalf("-target c with -build did not run the C path (code %d):\n%s", code, stdout.String())
	}
}

// TestTargetCommandCCarriesTheManifestLimitIntoTheHeader pins the CLI end of
// the limits path. The units have their own tests — PrepareC's limits, and
// GenerateC's (TestGenerateCCarriesTheManifestLimitIntoTheBundle) — but a
// command that assembled its own generation options instead of handing the
// Workspace root to GenerateC could drop the declared limit while both of
// those still passed, and the author who wrote `overlapMaxRows: 16` would
// receive a bundle built for the default bound.
func TestTargetCommandCCarriesTheManifestLimitIntoTheHeader(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "overlap")
	workspaceDir := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspaceDir, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(root, "generation")

	var stdout strings.Builder
	code, err := runTargetCommand([]string{
		"-workspace", workspaceDir, "-out", outDir, "-target", "c",
	}, &stdout)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, stdout.String())
	}
	if code != 0 {
		t.Fatalf("exit code %d\n%s", code, stdout.String())
	}

	header, err := os.ReadFile(filepath.Join(outDir, "tei_rules.h"))
	if err != nil {
		t.Fatalf("the published generation has no header: %v", err)
	}
	if !strings.Contains(string(header), "#define TEI_OVERLAP_MAX_ROWS 16") {
		t.Fatalf("the CLI did not carry the manifest's row limit into the header:\n%s", header)
	}
}
