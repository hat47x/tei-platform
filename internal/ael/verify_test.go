package ael

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestVerifyRunsDeclaredCommands holds the execution contract: a command
// condition passes only when the process exits with the declared code.
func TestVerifyRunsDeclaredCommands(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "passing", "kind": "command", "command": "go", "args": ["version"]},
	    {"id": "wrong-exit", "kind": "command", "command": "go", "args": ["version"], "expectExitCode": 1}
	  ]
	}`)
	report, err := Verify(document, "ael/fixture.json", "sha256:00", root, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Status != VerifyFailed || report.Summary.Total != 2 || report.Summary.Passed != 1 || report.Summary.Failed != 1 {
		t.Fatalf("report = %+v, want one pass and one failure", report)
	}
	for _, run := range report.Results {
		if run.ID == "passing" && run.Status != VerifyPassed {
			t.Fatalf("passing command reported %s: %+v", run.Status, run)
		}
		if run.ID == "wrong-exit" && run.Status != VerifyFailed {
			t.Fatalf("wrong-exit command reported %s: %+v", run.Status, run)
		}
	}
}

// TestVerifyChecksTestPresence keeps static and executed conditions in one
// answer without letting presence stand in for a passing test.
func TestVerifyChecksTestPresence(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":      "package pkg\n",
		"pkg/pkg_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestPresent(t *testing.T) {}\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "present", "kind": "test-presence", "package": "tei/pkg", "test": "TestPresent"},
	    {"id": "absent", "kind": "test-presence", "package": "tei/pkg", "test": "TestAbsent"}
	  ]
	}`)
	report, err := Verify(document, "ael/fixture.json", "sha256:00", root, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Summary.Passed != 1 || report.Summary.Failed != 1 {
		t.Fatalf("summary = %+v, want one pass and one failure", report.Summary)
	}
	for _, run := range report.Results {
		if run.ID == "present" && run.Status != VerifyPassed {
			t.Fatalf("present test reported %s", run.Status)
		}
		if run.ID == "absent" && (run.Status != VerifyFailed || !strings.Contains(run.Detail, "TestAbsent")) {
			t.Fatalf("absent test = %+v, want a failure naming TestAbsent", run)
		}
	}
}

// TestVerifyOnlyRunsTheNamedCondition holds the reviewer's re-run path: the
// other conditions are reported as not-run rather than silently dropped.
func TestVerifyOnlyRunsTheNamedCondition(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "first", "kind": "command", "command": "go", "args": ["version"]},
	    {"id": "second", "kind": "command", "command": "go", "args": ["version"]}
	  ]
	}`)
	report, err := Verify(document, "ael/fixture.json", "sha256:00", root, "second")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Kind != "tei.ael.verify/v0" {
		t.Fatalf("report kind = %q, want tei.ael.verify/v0", report.Kind)
	}
	if report.Status != VerifyPartial || report.Summary.Total != 2 || report.Summary.Passed != 1 || report.Summary.NotRun != 1 {
		t.Fatalf("summary = %+v, want one pass and one not-run", report.Summary)
	}
	for _, run := range report.Results {
		if run.ID == "first" && run.Status != VerifyNotRun {
			t.Fatalf("unselected run = %s, want %s", run.Status, VerifyNotRun)
		}
	}
}

// TestVerifyFailsWhenTheCommandCannotStart keeps an unstartable command a
// failure, not a pass by absence of an exit code.
func TestVerifyFailsWhenTheCommandCannotStart(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "missing-command", "kind": "command", "command": "ael-command-that-does-not-exist"}
	  ]
	}`)
	report, err := Verify(document, "ael/fixture.json", "sha256:00", root, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Summary.Failed != 1 || report.Results[0].Status != VerifyFailed {
		t.Fatalf("report = %+v, want one failed run", report)
	}
}

func TestVerifyRejectsUnknownAndEmptySelections(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "first", "kind": "command", "command": "ael-command-that-does-not-exist"}
	  ]
	}`)
	if report, err := Verify(document, "", "", root, "unknown"); err == nil || !strings.Contains(err.Error(), "unknown verification ID") || report.Status != "" || len(report.Results) != 0 {
		t.Fatalf("unknown selector: report=%+v err=%v", report, err)
	}
	document.Verifications = nil
	if report, err := Verify(document, "", "", root, ""); err == nil || report.Status != "" || len(report.Results) != 0 {
		t.Fatalf("empty verification set: report=%+v err=%v", report, err)
	}
}

func TestVerificationOutputMatchesBeyondDiagnosticLimitAndAcrossWrites(t *testing.T) {
	b := limitedBuffer{needle: []byte("expected marker")}
	for _, part := range []string{strings.Repeat("a", maxVerificationOutput+1), "expected ", "marker", strings.Repeat("z", maxVerificationOutput), "actual tail"} {
		if n, err := b.Write([]byte(part)); err != nil || n != len(part) {
			t.Fatalf("write=%d err=%v", n, err)
		}
	}
	if !b.matched || !strings.HasSuffix(b.tail(), "actual tail") || strings.Contains(b.tail(), "expected marker") || len(b.buf) != maxVerificationOutput {
		t.Fatalf("matched=%v diagnostic len=%d tail=%q", b.matched, len(b.buf), b.tail()[len(b.tail())-20:])
	}
	var negative limitedBuffer
	negative.needle = []byte("absent")
	negative.Write([]byte(strings.Repeat("x", maxVerificationOutput+1)))
	if negative.matched {
		t.Fatal("missing marker matched")
	}
}

func TestVerificationCommandBoundsInheritedOutputPipe(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The command directory is the package directory, not t.TempDir: the helper
	// leaves a detached child running, and on Windows a directory the child still
	// holds cannot be removed by the test cleanup.
	workingDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	run := verifyCommand(Verification{
		ID: "pipe", Kind: "command", Command: executable,
		Args:           []string{"-test.run=^TestVerificationProcessHelper$", "--", "parent"},
		TimeoutSeconds: 10,
	}, workingDir)
	if run.Status != VerifyFailed || !strings.Contains(run.Detail, "output pipes") {
		t.Fatalf("run=%+v", run)
	}
	if elapsed := time.Since(started); elapsed >= 8*time.Second {
		t.Fatalf("inherited pipe blocked verification for %s", elapsed)
	}
}

func TestVerificationCommandReportsDeadline(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The detached child is left running by the helper; see the note above on
	// why the command directory is not t.TempDir.
	workingDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	run := verifyCommand(Verification{
		ID: "deadline", Kind: "command", Command: executable,
		Args:           []string{"-test.run=^TestVerificationProcessHelper$", "--", "child"},
		TimeoutSeconds: 1,
	}, workingDir)
	if run.Status != VerifyFailed || !strings.Contains(run.Detail, "timed out") {
		t.Fatalf("run=%+v", run)
	}
}

// Run the same test binary as a subprocess, without depending on a shell.
func TestVerificationProcessHelper(t *testing.T) {
	args := os.Args
	if len(args) < 2 || args[len(args)-2] != "--" {
		return
	}
	switch args[len(args)-1] {
	case "parent":
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		child := exec.Command(executable, "-test.run=^TestVerificationProcessHelper$", "--", "child")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if err := child.Process.Release(); err != nil {
			t.Fatal(err)
		}
	case "child":
		// Exit on its own even if the parent closes its end of the pipe.
		time.Sleep(5 * time.Second)
	}
}
