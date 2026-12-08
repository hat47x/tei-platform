package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// cliProcessStreams runs the built CLI and keeps stdout and stderr apart. The
// in-process tests call runVersionCommand with a bytes.Buffer, so they cannot
// show where main puts the error; a caller that piped the two streams
// together would still pass those tests.
type cliProcessStreams struct {
	stdout string
	stderr string
	code   int
}

func runCLIProcessWithStreams(t *testing.T, binary string, args ...string) cliProcessStreams {
	t.Helper()
	command := exec.Command(binary, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("argv=%q: CLI execution: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return cliProcessStreams{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// TestArgumentFailuresKeepStandardOutputMachineReadable pins the per-command
// stream rules. A command that cannot answer in JSON keeps the reason on
// standard error and leaves standard output empty, so a caller never parses a
// free-text line as JSON; `version -x` and `commands extra` still do that.
//
// Since #6961 C2 the enveloped commands answer the argument failure itself:
// `version -json` and `validate -json` write one failure envelope on standard
// output with exit code 2 and nothing on standard error. The difference is per
// command, not a CLI-wide default, which is why both are fixed here.
func TestArgumentFailuresKeepStandardOutputMachineReadable(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	binary := buildCLIForLifecycle(t)

	// Text-only argument failures: standard output stays empty.
	for _, tc := range []struct {
		args    []string
		message string
	}{
		{args: []string{"version", "-x"}, message: `version accepts only -json, got "-x"`},
		{args: []string{"version", "-workspace", "."}, message: `version accepts only -json, got "-workspace"`},
		{args: []string{"commands", "extra"}, message: "commands does not accept arguments"},
	} {
		got := runCLIProcessWithStreams(t, binary, tc.args...)
		if got.code != 2 {
			t.Fatalf("argv=%q: exit=%d (want 2)", tc.args, got.code)
		}
		if got.stdout != "" {
			t.Fatalf("argv=%q: standard output must stay empty, got %q", tc.args, got.stdout)
		}
		if !strings.Contains(got.stderr, tc.message) {
			t.Fatalf("argv=%q: standard error must explain the failure, got %q", tc.args, got.stderr)
		}
	}

	// -json argument failures answer with the envelope on standard output only.
	// The flag decides the form before validation, so a refused flag before it
	// is reported in the same envelope.
	for _, args := range [][]string{
		{"version", "-json", "-x"},
		{"version", "-x", "-json"},
		{"validate", "-json", "-nope"},
	} {
		got := runCLIProcessWithStreams(t, binary, args...)
		if got.code != 2 {
			t.Fatalf("argv=%q: exit=%d (want 2)", args, got.code)
		}
		if got.stderr != "" {
			t.Fatalf("argv=%q: a JSON-failure command must not write stderr: %q", args, got.stderr)
		}
		var envelope struct {
			SchemaVersion string      `json:"schemaVersion"`
			OK            bool        `json:"ok"`
			Result        *struct{}   `json:"result"`
			Error         *cliFailure `json:"error"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
			t.Fatalf("argv=%q: argument failure is not one envelope: %v (%q)", args, err, got.stdout)
		}
		if envelope.SchemaVersion == "" || envelope.OK || envelope.Error == nil ||
			envelope.Error.Code != resultCodeInvalidArgument || envelope.Result != nil {
			t.Fatalf("argv=%q: argument failure lost its shape: %q", args, got.stdout)
		}
	}

	// `-h` is not an argument failure, whichever side of -json it sits on.
	for _, args := range [][]string{
		{"version", "-h"},
		{"version", "-json", "-h"},
		{"version", "-h", "-json"},
	} {
		got := runCLIProcessWithStreams(t, binary, args...)
		if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "usage: tei version") {
			t.Fatalf("argv=%q: help: exit=%d stdout=%q stderr=%q", args, got.code, got.stdout, got.stderr)
		}
	}
}
