package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayCLIRejectsSelectionAndPinFlagErrors(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	root := t.TempDir()
	readme := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "probe", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"case with list", []string{"-readme", readme, "-case", "probe", "-list", "-expect-section-sha256", strings.Repeat("0", 64)}, "-case"},
		{"malformed pin", []string{"-readme", readme, "-case", "probe", "-expect-section-sha256", "xyz"}, "-expect-section-sha256"},
		{"pin without case", []string{"-readme", readme, "-expect-section-sha256", strings.Repeat("0", 64)}, "-expect-section-sha256"},
		{"case without pin", []string{"-readme", readme, "-case", "probe"}, "-expect-section-sha256"},
		{"case without readme", []string{"-case", "probe"}, "-case"},
		{"changed path without list", []string{"-readme", readme, "-changed-path", "x"}, "-changed-path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(exe, tc.args...)
			cmd.Env = os.Environ()
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			if err == nil {
				t.Fatalf("accepted invalid flags: stdout=%s stderr=%s", &stdout, &stderr)
			}
			ee, ok := err.(*exec.ExitError)
			if !ok || ee.ExitCode() != 2 || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("error=%v stdout=%s stderr=%s", err, &stdout, &stderr)
			}
		})
	}
}
