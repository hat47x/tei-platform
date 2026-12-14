package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped Go Target Generator passes the one-pass conformance run on a
// Workspace whose own examples agree, and the run does not write the caller's
// output directory.
func TestTargetConformancePassesForTheGoGenerator(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/conformance",
		"-build", "-no-checkout",
		"-conformance",
	)
	if code != 0 || !envelope.OK || envelope.Error != nil {
		raw, _ := json.MarshalIndent(envelope.Result.Conformance, "", "  ")
		t.Fatalf("the conformance run failed: code=%d error=%+v report=%s", code, envelope.Error, raw)
	}
	if envelope.Result.Conformance == nil {
		t.Fatal("the result carries no conformance report")
	}
	report := envelope.Result.Conformance
	if !report.Pass {
		t.Fatalf("the conformance run reported pass=%t", report.Pass)
	}
	if report.Schema != targetConformanceSchema {
		t.Fatalf("schema=%q", report.Schema)
	}
	if report.Boundary != targetConformanceBoundary || envelope.Result.Boundary != report.Boundary {
		t.Fatalf("boundaries: result=%q conformance=%q", envelope.Result.Boundary, report.Boundary)
	}
	want := []string{"determinism", "formatting", "examples", "incremental", "isolation"}
	if len(report.Checks) != len(want) {
		t.Fatalf("ran %d checks, want %d: %+v", len(report.Checks), len(want), report.Checks)
	}
	for i, name := range want {
		if report.Checks[i].Name != name {
			t.Fatalf("check %d is %q, want %q", i+1, report.Checks[i].Name, name)
		}
		if report.Checks[i].Status != conformancePass {
			t.Fatalf("%s=%s: %s", name, report.Checks[i].Status, report.Checks[i].Detail)
		}
	}
	// The run writes its scratch directories beside -out; the generation
	// directory itself is the caller's and is not written by the checks.
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("the conformance run wrote the output directory: %v", err)
	}
}

// A Workspace whose own example table disagrees is a failed check with the
// reason, not a pass.
func TestTargetConformanceRefusesAMismatchedExample(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsMismatch)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/conformance",
		"-build", "-no-checkout",
		"-conformance",
	)
	if code != 1 || envelope.OK {
		t.Fatalf("exit code=%d ok=%t, want 1 and false", code, envelope.OK)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetConformanceFailed {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if envelope.Result.Conformance == nil {
		t.Fatal("the failure carries no conformance report")
	}
	report := envelope.Result.Conformance
	if report.Pass {
		t.Fatal("a mismatched example was reported as a pass")
	}
	if report.Boundary != targetConformanceFailedBoundary || envelope.Result.Boundary != report.Boundary {
		t.Fatalf("boundaries: result=%q conformance=%q", envelope.Result.Boundary, report.Boundary)
	}
	found := false
	for _, check := range report.Checks {
		if check.Name == "examples" {
			found = true
			if check.Status != conformanceFail {
				t.Fatalf("examples=%s, want fail: %s", check.Status, check.Detail)
			}
		}
	}
	if !found {
		t.Fatalf("the report names no examples check: %+v", report.Checks)
	}
}

// A run that could not build must not claim that the examples failed or passed.
func TestTargetConformanceDoesNotClaimUnrunChecksPassed(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	t.Setenv("PATH", t.TempDir()) // No Go toolchain to build the application.
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", filepath.Join(t.TempDir(), "app"),
		"-module", "example.com/conformance",
		"-build", "-no-checkout", "-conformance",
	)
	if code != 1 || envelope.OK || envelope.Error == nil || envelope.Error.Code != resultCodeTargetConformanceFailed {
		t.Fatalf("incomplete conformance run: exit code=%d ok=%t error=%+v", code, envelope.OK, envelope.Error)
	}
	report := envelope.Result.Conformance
	if report == nil || report.Pass || report.Boundary != targetConformanceFailedBoundary || envelope.Result.Boundary != report.Boundary {
		t.Fatalf("incomplete conformance report: %+v, boundary=%q", report, envelope.Result.Boundary)
	}
	if len(report.Checks) != 5 || report.Checks[2].Name != "examples" || report.Checks[2].Status != "not-run" {
		t.Fatalf("expected the example check to be unrun: %+v", report.Checks)
	}
}

// The conformance run asks for the pieces it needs instead of guessing them.
func TestTargetConformanceRequiresBuildAndGoTarget(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "no-build", args: []string{"-conformance"}, want: "-conformance requires -build"},
		{name: "no-module", args: []string{"-conformance", "-build"}, want: "-module is required with -build"},
		{name: "c-target", args: []string{"-conformance", "-build", "-module", "example.com/c", "-target", "c"}, want: "-conformance is available for -target go only"},
		{name: "plan", args: []string{"-conformance", "-build", "-module", "example.com/x", "-plan"}, want: "-conformance cannot be combined with -plan, -place or -atomic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "app")
			args := append([]string{"-workspace", workspaceRoot, "-out", outDir, "-no-checkout"}, tc.args...)
			code, envelope := runTarget(t, args...)
			if code != 2 || envelope.Error == nil {
				t.Fatalf("code=%d error=%+v", code, envelope.Error)
			}
			if envelope.Error.Message != tc.want {
				t.Fatalf("message=%q, want %q", envelope.Error.Message, tc.want)
			}
		})
	}
}

// The help names the one-pass check so a caller can discover it.
func TestTargetHelpNamesTheConformanceFlag(t *testing.T) {
	var out bytes.Buffer
	code, err := runTargetCommand([]string{"-help"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("help code=%d error=%v", code, err)
	}
	if !strings.Contains(out.String(), "-conformance") {
		t.Fatalf("help does not name -conformance:\n%s", out.String())
	}
}
