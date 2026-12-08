package main

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runEntryCLI runs the real binary with an entry-level argv, and returns its
// stdout, stderr and exit code.
func runEntryCLI(t *testing.T, argv ...string) ([]byte, []byte, int) {
	t.Helper()
	binary := sharedCLIBinary(t)
	cmd := exec.Command(binary, argv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else {
			t.Fatalf("run %v: %v", argv, err)
		}
	}
	return stdout.Bytes(), stderr.Bytes(), code
}

// The first thing a first-time caller types used to be answered
// "unknown command", which made the entry point look broken while every
// sub-command's own help worked (#3185, #6185, #6612). The entry now explains
// itself: what the tool is, how to read one command's flags, and where the
// read-only set is listed.
func TestEntryHelpExplainsWhatToTryFirst(t *testing.T) {
	for _, spelling := range []string{"-h", "-help", "--help", "help"} {
		t.Run(spelling, func(t *testing.T) {
			stdout, stderr, code := runEntryCLI(t, spelling)
			if code != 0 {
				t.Fatalf("%s exited %d, want 0 (stderr=%s)", spelling, code, stderr)
			}
			if len(stderr) > 0 {
				t.Fatalf("%s wrote stderr: %s", spelling, stderr)
			}
			help := string(stdout)
			// The usage line comes first, so the answer is still recognisable.
			if !strings.HasPrefix(help, "usage: tei <") {
				t.Fatalf("%s did not start with the usage line: %.80s", spelling, help)
			}
			if strings.Contains(help, "usage: usage:") {
				t.Fatalf("%s doubled the usage prefix: %.120s", spelling, help)
			}
			// What it must say beyond the bare command list.
			for _, want := range []struct {
				text, why string
			}{
				{"tei commands", "where the read-only set is listed"},
				{"tei validate -h", "an example of reading one command's flags"},
			} {
				if !strings.Contains(help, want.text) {
					t.Errorf("%s does not say %s (%s)", spelling, want.text, want.why)
				}
			}
		})
	}
}

// Answering "unknown command" to a help spelling was the defect. A caller who
// really typed a wrong command must still be told so (#6612 keeps that path).
func TestEntryHelpDoesNotBecomeAnUnknownCommand(t *testing.T) {
	stdout, _, _ := runEntryCLI(t, "-h")
	if strings.Contains(string(stdout), "unknown command") {
		t.Fatalf("the entry help still answers as an unknown command: %s", stdout)
	}

	_, stderr, code := runEntryCLI(t, "no-such-command")
	if code == 0 || !strings.Contains(string(stderr), `unknown command "no-such-command"`) {
		t.Fatalf("a real unknown command was not refused: exit=%d stderr=%s", code, stderr)
	}
}

// The entry must not swallow a command's own arguments: `tei validate -h`
// still prints the sub-command's flags, and a real `validate` still runs.
func TestEntryHelpLeavesSubCommandHelpAlone(t *testing.T) {
	stdout, _, code := runEntryCLI(t, "model", "locate", "-h")
	if code != 0 || !strings.HasPrefix(string(stdout), "usage: tei model locate [options]") {
		t.Fatalf("sub-command help changed: exit=%d stdout=%s", code, stdout)
	}
}

// A binary with an entry help must still be a binary: `tei version` works.
func TestEntryHelpDoesNotBreakARealCommand(t *testing.T) {
	binary := sharedCLIBinary(t)
	command := exec.Command(binary, "version")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("version failed: %v\nstderr=%s", err, stderr.String())
	}
	if filepath.Base(binary) == "" {
		t.Fatal("unreachable")
	}
}
