package main

import (
	"bytes"
	"encoding/json"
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
		{"strict match without list", []string{"-readme", readme, "-require-match", "-changed-path", "x"}, "-require-match"},
		{"strict match without changed path", []string{"-readme", readme, "-list", "-require-match"}, "-require-match"},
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

// Strict mode turns the advisory candidate list into a coverage gate: a change
// whose path no documented example names is refused with exit code 1, and the
// plan stays on stdout so the caller can read which path was unnamed.
func TestStrictMatchCLIRequiresEveryChangedPath(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	root := repoRoot(t)
	readme := "examples/project-index/README.md"
	named := "examples/project-index/nested/semantic/sales/capability.tei"
	unnamed := "examples/project-index/nested/no-such-file.tei"

	var okOut, okErr bytes.Buffer
	ok := exec.Command(exe, "-list", "-readme", readme, "-changed-path", named, "-require-match")
	ok.Dir = root
	ok.Stdout, ok.Stderr = &okOut, &okErr
	if err := ok.Run(); err != nil {
		t.Fatalf("strict match refused a named path: %v stderr=%s", err, &okErr)
	}

	var badOut, badErr bytes.Buffer
	bad := exec.Command(exe, "-list", "-readme", readme, "-changed-path", named, "-changed-path", unnamed, "-require-match")
	bad.Dir = root
	bad.Stdout, bad.Stderr = &badOut, &badErr
	err := bad.Run()
	ee, isExit := err.(*exec.ExitError)
	if !isExit || ee.ExitCode() != 1 || !strings.Contains(badErr.String(), "matched no documented example") || !strings.Contains(badErr.String(), unnamed) {
		t.Fatalf("strict match did not refuse the unnamed path: err=%v stderr=%s", err, &badErr)
	}
	var plan struct{ Selection pathSelection }
	if err := json.Unmarshal(badOut.Bytes(), &plan); err != nil {
		t.Fatalf("strict refusal dropped the plan: %v stdout=%s", err, &badOut)
	}
	if len(plan.Selection.Candidates) != 1 || len(plan.Selection.UnmatchedPaths) != 1 || plan.Selection.UnmatchedPaths[0] != unnamed {
		t.Fatalf("plan after refusal is wrong: %+v", plan.Selection)
	}
}
