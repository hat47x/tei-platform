package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// TestUnknownFlagIsNeverReportedAsAMissingRequiredFlag pins #7099: nine commands
// returned early in main.go and never reached the envelope reporting for a flag
// parse failure, so `-bogus` came back as "requires -package". A caller reading
// that adds the missing flag and never learns the unknown one was dropped.
//
// The check is behavioural and covers every enveloped command, so a command added
// later with another early return is caught here rather than in a review.
func TestUnknownFlagIsNeverReportedAsAMissingRequiredFlag(t *testing.T) {
	binary := buildCLIForLifecycle(t)

	// A name no command registers. If one ever does, this test loses its meaning,
	// so the "not defined" assertion below fails rather than passing vacuously.
	const unknown = "-definitely-not-a-flag"

	checked := 0
	for _, record := range commandCatalog().Commands {
		if record.JSONContract != "enveloped" {
			continue
		}
		args := append(strings.Fields(record.Name), unknown)
		stdout, stderr, exit := runCLIAndCaptureStderr(t, binary, args...)
		if exit != 2 {
			t.Fatalf("%s %s: exit=%d want 2 (stdout=%s stderr=%s)",
				record.Name, unknown, exit, stdout, stderr)
		}
		body := stdout
		if len(body) == 0 {
			body = stderr
		}
		// version reports argument failures on stderr without an envelope; the
		// others answer with one. Take whichever was written and assert the same
		// property on it.
		message := strings.TrimSpace(string(body))
		var env struct {
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &env); err == nil {
			if env.Error == nil {
				t.Fatalf("%s: expected an error envelope, got %s", record.Name, body)
			}
			if env.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("%s: code=%s want INVALID_ARGUMENT", record.Name, env.Error.Code)
			}
			message = env.Error.Message
		}
		// The message must name the flag the caller passed, in whatever words the
		// command uses ("flag provided but not defined", "accepts only -json",
		// "unknown ... subcommand"). Not naming it is exactly the defect: the
		// caller then cannot tell which of their flags was wrong.
		if !strings.Contains(message, unknown) {
			t.Fatalf("%s: the message does not name the flag passed (%s): %q",
				record.Name, unknown, message)
		}
		// And the first line must not be a required-flag message. That message sends
		// the caller to add another flag instead of removing the wrong one. Only the
		// first line is checked: some commands print their usage block after the
		// reason, and flag descriptions may contain the word.
		firstLine := message
		if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
			firstLine = firstLine[:i]
		}
		if strings.Contains(firstLine, "requires") {
			t.Fatalf("%s: reported a required flag for an unregistered one: %q",
				record.Name, firstLine)
		}
		checked++
	}
	if checked < 20 {
		t.Fatalf("checked only %d commands; the check would pass vacuously", checked)
	}
}

// runCLIAndCaptureStderr runs the CLI and returns both streams, without asserting
// that stderr is empty: version reports argument failures there by design.
func runCLIAndCaptureStderr(t *testing.T, binary string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	command := exec.Command(binary, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("CLI execution: %v", err)
		}
		code = exit.ExitCode()
	}
	return stdout.Bytes(), stderr.Bytes(), code
}
