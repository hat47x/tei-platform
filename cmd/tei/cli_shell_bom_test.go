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

// TestShellAcceptsAUTF8BOMFromScriptOrStdin pins the Windows-friendly input
// path: a script saved as UTF-8 with a BOM must run its first command, not
// report `unknown command "\ufeff..."`. The BOM is input encoding, not syntax.
func TestShellAcceptsAUTF8BOMFromScriptOrStdin(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(stdin []byte, args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
		}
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

	direct, directStderr, directCode := run(nil, "version", "-json")
	if directCode != 0 {
		t.Fatalf("version -json exit=%d stderr=%q", directCode, directStderr)
	}

	dir := t.TempDir()
	for _, tc := range []struct {
		name   string
		stdin  []byte
		args   func(script, history string) []string
		script string
	}{
		{
			name:   "script file",
			script: "\ufeffversion -json\n",
			args: func(script, history string) []string {
				return []string{"shell", "-script", script, "-history", history}
			},
		},
		{
			name:  "standard input",
			stdin: []byte("\ufeffversion -json\n"),
			args: func(script, history string) []string {
				return []string{"shell", "-history", history}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := filepath.Join(dir, tc.name+"-script.txt")
			history := filepath.Join(dir, tc.name+"-history.txt")
			if tc.script != "" {
				if err := os.WriteFile(script, []byte(tc.script), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			stdout, stderr, code := run(tc.stdin, tc.args(script, history)...)
			if code != 0 {
				t.Fatalf("shell exited %d: %q", code, stderr)
			}
			if strings.Contains(stderr, "unknown command") {
				t.Fatalf("the BOM was read as part of the command: %q", stderr)
			}
			if stdout != direct {
				t.Fatalf("shell stdout differs from the direct command:\nshell=%q\ndirect=%q", stdout, direct)
			}
			historyBytes, err := os.ReadFile(history)
			if err != nil {
				t.Fatal(err)
			}
			if string(historyBytes) != "tei version -json\n" {
				t.Fatalf("history = %q", historyBytes)
			}
		})
	}
}
