package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// notebookBoundaryRun executes the shared CLI with standard input when needed.
func notebookBoundaryRun(t *testing.T, dir, stdin string, args ...string) (string, string, int) {
	t.Helper()
	binary := sharedCLIBinary(t)
	command := exec.Command(binary, args...)
	command.Dir = dir
	if stdin != "" {
		command.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	code := 0
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// TestShellRunsNotebookButRefusesDSLCommands fixes the two boundaries:
// `tei shell` runs dispatched CLI commands (notebook included) and refuses a
// DSL `:command` line instead of interpreting it.
func TestShellRunsNotebookButRefusesDSLCommands(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	if err := os.WriteFile(script, []byte("notebook -eval \"x = 6 * 7\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := notebookBoundaryRun(t, dir, "", "shell", "-script", script)
	if code != 0 || !strings.Contains(stdout, "x = 42") {
		t.Fatalf("shell/notebook exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	dslScript := filepath.Join(dir, "dsl.txt")
	if err := os.WriteFile(dslScript, []byte(":show rules\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = notebookBoundaryRun(t, dir, "", "shell", "-script", dslScript)
	if code != 2 || !strings.Contains(stderr, "unknown command") {
		t.Fatalf("shell dsl line exit=%d stderr=%q", code, stderr)
	}
}

// TestNotebookDoesNotInterpretDSLCommands keeps the notebook cell grammar from
// growing a `:` command language; a reader who wants DSL uses `tei dsl`.
func TestNotebookDoesNotInterpretDSLCommands(t *testing.T) {
	_, stderr, code := notebookBoundaryRun(t, t.TempDir(), "", "notebook", "-eval", ":show rules")
	if code != 2 || !strings.Contains(stderr, "unexpected character") {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
}

// TestNotebookSessionDoesNotPersistAcrossProcesses records the session lifetime
// contract: a binding lives in one process; -record is how it is written down.
func TestNotebookSessionDoesNotPersistAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	if stdout, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", "x = 1"); code != 0 {
		t.Fatalf("first exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	_, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", "x + 1")
	if code != 2 || !strings.Contains(stderr, "unknown name") {
		t.Fatalf("second exit=%d stderr=%q", code, stderr)
	}
}

// TestNotebookExitCodeContract pins the three answers: success, a false
// assertion, and invalid input remain distinct across the boundary.
func TestNotebookExitCodeContract(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct {
		cell string
		code int
	}{
		{"1 + 1", 0},
		{"expect(1 + 1, 3, \"mismatch\")", 1},
		{"bogus(1)", 2},
	} {
		_, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", test.cell)
		if code != test.code {
			t.Fatalf("%q exit=%d want %d stderr=%q", test.cell, code, test.code, stderr)
		}
	}
}

// TestNotebookREPLBoundaryUsesOneProcess is the interactive counterpart: the
// cells share one session until EOF, and the process does not write state.
func TestNotebookREPLBoundaryUsesOneProcess(t *testing.T) {
	dir := t.TempDir()
	stdin := "x = 2\n\ny = x + 1\n\ny\n\n"
	stdout, stderr, code := notebookBoundaryRun(t, dir, stdin, "notebook", "-repl")
	if code != 0 || !strings.Contains(stdout, "3") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "notebook-state.json")); err == nil {
		t.Fatal("the REPL wrote persistent state, which the contract forbids")
	}
}
