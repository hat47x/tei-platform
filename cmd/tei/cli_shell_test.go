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

// TestShellSplit tokenises command lines without adding shell syntax of its own.
func TestShellSplit(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"version -json", []string{"version", "-json"}},
		{"  validate   -workspace  reference/workspace  ", []string{"validate", "-workspace", "reference/workspace"}},
		{`view -title "a b"`, []string{"view", "-title", "a b"}},
		{"view -title 'a b'", []string{"view", "-title", "a b"}},
		{`view -title a\ b`, []string{"view", "-title", "a b"}},
		{`view -title ""`, []string{"view", "-title", ""}},
		{`graph -workspace C:\work\x`, []string{"graph", "-workspace", `C:\work\x`}},
	} {
		got, err := shellSplit(tc.line)
		if err != nil {
			t.Fatalf("shellSplit(%q): %v", tc.line, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("shellSplit(%q)=%v want %v", tc.line, got, tc.want)
		}
		for index := range got {
			if got[index] != tc.want[index] {
				t.Fatalf("shellSplit(%q)=%v want %v", tc.line, got, tc.want)
			}
		}
	}
	for _, line := range []string{`view -title "unterminated`, `view -title 'unterminated`} {
		if _, err := shellSplit(line); err == nil || !strings.Contains(err.Error(), "unterminated") {
			t.Errorf("shellSplit(%q) = %v, want an unterminated-quote error", line, err)
		}
	}
}

// TestShellResolveLine uses the same alias table argv uses.
func TestShellResolveLine(t *testing.T) {
	for _, tc := range []struct {
		tokens    []string
		canonical string
		rest      []string
	}{
		{[]string{"version", "-json"}, "version", []string{"-json"}},
		{[]string{"model", "catalog", "-workspace", "reference/workspace"}, "model catalog", []string{"-workspace", "reference/workspace"}},
		{[]string{"plugin", "lock", "-h"}, "plugin-lock", []string{"-h"}},
		{[]string{"validate"}, "validate", nil},
	} {
		canonical, rest, err := shellResolveLine(tc.tokens)
		if err != nil {
			t.Fatalf("%v: %v", tc.tokens, err)
		}
		if canonical != tc.canonical || !sameStringSlice(rest, tc.rest) {
			t.Fatalf("%v resolved to %q rest=%v want %q/%v", tc.tokens, canonical, rest, tc.canonical, tc.rest)
		}
	}
	if _, _, err := shellResolveLine([]string{"bogus"}); err == nil {
		t.Fatal("an unknown command resolved")
	}
}

// TestShellContextFill fills only flags the canonical command accepts, and
// never overrides an explicitly passed value.
func TestShellContextFill(t *testing.T) {
	context := shellContext{workspace: "reference/workspace", application: "order_entry"}
	if got := context.fill("model catalog", nil); !sameStringSlice(got, []string{"-workspace", "reference/workspace"}) {
		t.Fatalf("model catalog context = %v", got)
	}
	if got := context.fill("version", nil); got != nil {
		t.Fatalf("version context = %v, want nothing", got)
	}
	if got := context.fill("model catalog", []string{"-workspace", "other"}); !sameStringSlice(got, []string{"-workspace", "other"}) {
		t.Fatalf("explicit workspace was overridden: %v", got)
	}
	if got := context.fill("view", nil); !sameStringSlice(got, []string{"-workspace", "reference/workspace", "-application", "order_entry"}) {
		t.Fatalf("view context = %v", got)
	}
}

// TestShellReplayLine quotes arguments so the history is an ordinary shell
// script (B3).
func TestShellReplayLine(t *testing.T) {
	line := shellReplayLine("view", []string{"-title", "a b", "-input", "order_id=1001"})
	if line != `tei view -title 'a b' -input order_id=1001` {
		t.Fatalf("replay line = %q", line)
	}
	if got := shellQuoteArg(""); got != "''" {
		t.Fatalf("empty arg quote = %q", got)
	}
	if got := shellQuoteArg("it's"); got != `'it'\''s'` {
		t.Fatalf("quote with apostrophe = %q", got)
	}
}

// TestShellBatchFromScript runs the real binary: stdout is the child's own
// output, the echo goes to stderr, and the history is replayable.
func TestShellBatchFromScript(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	history := filepath.Join(dir, "history.txt")
	if err := os.WriteFile(script, []byte("version -json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("shell", "-script", script, "-history", history)
	if code != 0 {
		t.Fatalf("shell exit=%d stderr=%q", code, stderr)
	}
	direct, _, _ := run("version", "-json")
	if stdout != direct {
		t.Fatalf("shell stdout differs from the command's own stdout:\nshell=%q\ndirect=%q", stdout, direct)
	}
	if !strings.Contains(stderr, "tei> tei version -json") {
		t.Fatalf("the filled command was not echoed: %q", stderr)
	}
	historyBytes, err := os.ReadFile(history)
	if err != nil {
		t.Fatal(err)
	}
	if string(historyBytes) != "tei version -json\n" {
		t.Fatalf("history = %q", historyBytes)
	}
}

// TestShellContextAndHistory runs a command whose declaration accepts
// -workspace: the filled flag appears in the history and the result matches the
// direct command.
func TestShellContextAndHistory(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspace, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	history := filepath.Join(dir, "history.txt")
	if err := os.WriteFile(script, []byte("model catalog\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("shell", "-script", script, "-workspace", workspace, "-history", history)
	if code != 0 {
		t.Fatalf("shell exit=%d stderr=%q", code, stderr)
	}
	direct, _, _ := run("model", "catalog", "-workspace", workspace)
	if stdout != direct {
		t.Fatalf("filled command output differs from the direct command")
	}
	historyBytes, err := os.ReadFile(history)
	if err != nil {
		t.Fatal(err)
	}
	expectedHistory := shellReplayLine("model catalog", []string{"-workspace", workspace}) + "\n"
	if string(historyBytes) != expectedHistory {
		t.Fatalf("history = %q want %q", historyBytes, expectedHistory)
	}
}

// TestShellHistoryReplaysIdentically is #6920 B3: the history is an ordinary
// shell script of tei commands, and replaying it through the shell produces the
// same stdout as the session that wrote it.
func TestShellHistoryReplaysIdentically(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspace, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	history := filepath.Join(dir, "history.txt")
	if err := os.WriteFile(script, []byte("model catalog\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	sessionOut, stderr, code := run("shell", "-script", script, "-workspace", workspace, "-history", history)
	if code != 0 {
		t.Fatalf("session shell exit=%d stderr=%q", code, stderr)
	}
	replayOut, replayErr, replayCode := run("shell", "-script", history)
	if replayCode != 0 {
		t.Fatalf("replayed history exit=%d stderr=%q", replayCode, replayErr)
	}
	if sessionOut != replayOut {
		t.Fatalf("history replay differs from the session:\nsession=%q\nreplay =%q", sessionOut, replayOut)
	}
}

// TestShellStdinRunsEachLine checks the default input: lines piped on standard
// input are executed one at a time, so an interactive terminal sees the result
// of a line before typing the next one.
func TestShellStdinRunsEachLine(t *testing.T) {
	binary := sharedCLIBinary(t)
	cmd := exec.Command(binary, "shell")
	cmd.Stdin = strings.NewReader("version -json\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("shell from stdin: %v (%s)", err, stderr.String())
	}
	direct := exec.Command(binary, "version", "-json")
	var directOut bytes.Buffer
	direct.Stdout = &directOut
	if err := direct.Run(); err != nil {
		t.Fatalf("direct version: %v", err)
	}
	if stdout.String() != directOut.String() {
		t.Fatalf("stdin output differs from the direct command:\nshell=%q\ndirect=%q", stdout.String(), directOut.String())
	}
	if !strings.Contains(stderr.String(), "tei> tei version -json") {
		t.Fatalf("the executed line was not echoed: %q", stderr.String())
	}
}

// TestShellDoesNotInterpretDSLCommands fixes the shell boundary (P0-2/P0-4):
// `tei shell` runs CLI command words only. The DSL surface's `:commands` belong
// to `tei dsl` / `tei-dsl-shell`; a `:` line here is an unknown command, not a
// second DSL interpreter.
func TestShellDoesNotInterpretDSLCommands(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	if err := os.WriteFile(script, []byte(":show\nversion -json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "shell", "-script", script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != 2 {
		t.Fatalf("shell exit=%d want 2 for a DSL command line", code)
	}
	if !strings.Contains(stderr.String(), `unknown command ":show"`) {
		t.Fatalf("the DSL line was not rejected as an unknown command: %q", stderr.String())
	}
	// The next CLI line still runs, so a mistaken line does not end the batch.
	if !strings.Contains(stdout.String(), "tei.cli.version/v1") {
		t.Fatalf("the shell stopped after the rejected DSL line: %q", stdout.String())
	}
}

// TestShellContinuesAfterFailureAndKeepsTheExitCode checks B2: the shell does
// not reinterpret the child's answer; it reports the first nonzero exit after
// finishing the script.
func TestShellContinuesAfterFailureAndKeepsTheExitCode(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "script.txt")
	if err := os.WriteFile(script, []byte("bogus\nversion -json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "shell", "-script", script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != 2 {
		t.Fatalf("shell exit=%d want 2", code)
	}
	if !strings.Contains(stderr.String(), `unknown command "bogus"`) {
		t.Fatalf("the failure was not diagnosed: %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "tei.cli.version/v1") {
		t.Fatalf("the shell stopped before the next line: %q", stdout.String())
	}
}

// TestShellErrorPaths covers the shell's own argument errors.
func TestShellErrorPaths(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	if stdout, stderr, code := run("shell", "-h"); code != 0 || stderr != "" || !strings.Contains(stdout, "tei shell") {
		t.Fatalf("shell -h exit=%d stderr=%q stdout=%.80q", code, stderr, stdout)
	}
	for _, args := range [][]string{
		{"shell", "-script", filepath.Join(t.TempDir(), "missing.txt")},
		{"shell", "extra"},
		{"shell", "-not-a-flag"},
	} {
		_, stderr, code := run(args...)
		if code != 2 || strings.TrimSpace(stderr) == "" {
			t.Fatalf("argv=%q exit=%d stderr=%q", args, code, stderr)
		}
	}
}
