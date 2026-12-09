package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"testing"
)

// TestDiscoverySuccessShapeMatchesTheResponseBody pins #2824's `successShape`
// field against the body each enveloped command actually writes. `version`
// used to answer with a bare build identity ("identity"); #6961 moved it into
// the result envelope, so every advertised shape is now "envelope" or omitted,
// which mean the same thing. Advertising the retired "identity" shape fails
// here instead of being found by a caller.
func TestDiscoverySuccessShapeMatchesTheResponseBody(t *testing.T) {
	binary := buildCLIForLifecycle(t)

	for _, cmd := range commandCatalog().Commands {
		if cmd.JSONContract != "enveloped" {
			continue
		}
		args := discoveryProbeArgs(cmd.Name)
		command := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("%s: CLI execution: %v", cmd.Name, err)
			}
			code = exit.ExitCode()
		}
		if stderr.Len() > 0 {
			t.Fatalf("%s: enveloped command wrote stderr: %q", cmd.Name, stderr.String())
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(stdout.Bytes(), &body); err != nil {
			t.Fatalf("%s: stdout is not one JSON object: %v (%q)", cmd.Name, err, stdout.String())
		}
		_, hasOK := body["ok"]
		_, hasResult := body["result"]
		switch cmd.SuccessShape {
		case "", "envelope":
			if !hasOK {
				t.Fatalf("%s advertises the envelope but the body has no ok", cmd.Name)
			}
			if code == 0 && !hasResult {
				t.Fatalf("%s exit 0 without result", cmd.Name)
			}
		case "identity":
			t.Fatalf("%s advertises the retired identity shape; the body is the result envelope", cmd.Name)
		default:
			t.Fatalf("%s has an unnamed successShape %q", cmd.Name, cmd.SuccessShape)
		}
	}
}
