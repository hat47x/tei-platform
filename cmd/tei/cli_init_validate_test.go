package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitWritesAndValidates is the acceptance the templates were made for:
// `tei init` writes a workspace and `tei validate` accepts it, in one pass,
// for each of the three templates. The validation runs the real tei binary in
// a real subprocess against the real written bytes — not a fixture, and not
// this test process's in-memory state — so a template that only loads in
// process cannot pass here.
//
// The run is skipped when neither a built binary nor `go` is reachable; a skip
// is not a pass, and CI runs the same shape against the compiled CLI.
func TestInitWritesAndValidates(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: the subprocess pass is skipped, which is not a pass")
	}
	tei := teiBinaryForTests(t)
	for _, name := range workspaceTemplateNames() {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "ws")
			if err := runInitCommand([]string{"-template", name, "-out", out}, os.Stdout); err != nil {
				t.Fatalf("init: %v", err)
			}
			cmd := exec.Command(tei, "validate", "-workspace", out)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("tei validate -workspace %s failed: %v\n%s", out, err, output)
			}
			// Text validate ends in "ok" on its last line; warnings may sit
			// above it, so the whole output is not compared.
			if lastLine(string(output)) != "ok" {
				t.Fatalf("validate did not end in ok: %q", string(output))
			}
		})
	}
}

// lastLine returns the final non-empty line of output, with its line ending
// trimmed. Text validate prints warnings before `ok`, so the last line is what
// states the outcome.
func lastLine(output string) string {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if trimmed := strings.TrimSpace(lines[i]); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// teiBinaryForTests returns a tei executable for subprocess validation: the
// binary under test when the test binary was itself built as tei, a tei binary
// sitting beside the test binary, or a fresh `go build` into the parent test's
// directory otherwise. Built once before the subtests run: each subtest's
// t.TempDir() is its own and is removed with it, so the binary cannot live
// there.
func teiBinaryForTests(t *testing.T) string {
	t.Helper()
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		_, name := filepath.Split(exe)
		if name == "tei.exe" || name == "tei" {
			return exe
		}
		if _, err := os.Stat(filepath.Join(dir, "tei.exe")); err == nil {
			return filepath.Join(dir, "tei.exe")
		}
		if _, err := os.Stat(filepath.Join(dir, "tei")); err == nil {
			return filepath.Join(dir, "tei")
		}
	}
	target := filepath.Join(t.TempDir(), "tei.exe")
	build := exec.Command("go", "build", "-o", target, "./cmd/tei")
	build.Dir = filepath.Join("..", "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Skipf("go build failed; the subprocess pass did not run, which is not a pass: %v\n%s", err, output)
	}
	return target
}
