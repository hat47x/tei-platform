package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// #8509: the plugin commands dispatch before the shared flag check, so a flag
// outside the accept table (-out, -catalog-limit, -signature, ...) used to be
// ignored with exit 0 or a later error. The expectation is written by hand:
// exit 2 and INVALID_ARGUMENT naming the flag, even when every required flag
// is present (the paths need not exist, because the refusal comes first).
func TestPluginCommandsRejectFlagsOutsideTheAcceptTable(t *testing.T) {
	binary := sharedCLIBinary(t)
	for _, tc := range []struct {
		args []string
		flag string
	}{
		{[]string{"plugin-package-switch", "-current", "a.json", "-target", "b.json", "-workspace", "w", "-out", "x"}, "out"},
		{[]string{"plugin-package-switch", "-current", "a.json", "-target", "b.json", "-workspace", "w", "-catalog-limit", "1"}, "catalog-limit"},
		{[]string{"plugin-dependency-closure", "-package", "a.json", "-workspace", "w", "-signature", "s.json"}, "signature"},
		{[]string{"plugin-dependency-closure", "-package", "a.json", "-workspace", "w", "-out", "x"}, "out"},
		{[]string{"plugin-version-compatibility", "-package", "a.json", "-out", "x"}, "out"},
		{[]string{"plugin-version-compatibility", "-package", "a.json", "-trusted-key", "k=v"}, "trusted-key"},
		{[]string{"plugin-candidate-set", "-package", "a.json", "-workspace", "w", "-catalog-limit", "1"}, "catalog-limit"},
		{[]string{"plugin-dependency-coupling", "-package", "a.json", "-workspace", "w", "-out", "x"}, "out"},
		{[]string{"plugin-package-conformance", "-package", "a.json", "-workspace", "w", "-out", "x"}, "out"},
	} {
		cmd := exec.Command(binary, tc.args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			code = exit.ExitCode()
		}
		var envelope cliResultEnvelope
		if code != 2 || json.Unmarshal(stdout.Bytes(), &envelope) != nil || envelope.OK || envelope.Error == nil ||
			envelope.Error.Code != "INVALID_ARGUMENT" ||
			!strings.Contains(envelope.Error.Message, tc.args[0]+" does not accept -"+tc.flag) {
			t.Errorf("argv=%q exit=%d stdout=%q stderr=%q: flag outside the accept table was not rejected", tc.args, code, stdout.String(), stderr.String())
		}
	}
}
