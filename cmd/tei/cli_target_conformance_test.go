package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The shipped Go Target Generator passes the one-pass conformance run on a
// Workspace whose own examples agree, and the run does not write the caller's
// output directory.
func TestTargetConformancePassesForTheGoGenerator(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	// The build directory beside -out must not change the managed revision.
	outDir := filepath.Join(workspaceRoot, "semantic", "app")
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
	want := []string{"determinism", "formatting", "reproducibility", "examples", "incremental", "isolation"}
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

// An unchanged pin must pass, but adding it is a change to the generation's
// inputs even when the generated files are identical.
func TestTargetConformanceRechecksTheGoGeneratorPin(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("running executable observation requires Linux procfs")
	}
	root := exampleWorkspace(t, exampleRowsPass)
	before, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	var lock bytes.Buffer
	if code, err := writePluginLockCommand(&lock, root, "", defaultWorkspaceLockPath, "go", false, 0); err != nil || code != 0 {
		t.Fatalf("pin generator: code=%d error=%v output=%s", code, err, lock.String())
	}

	out := filepath.Join(t.TempDir(), "app")
	const module = "example.com/conformance"
	code, envelope := runTarget(t, "-workspace", root, "-out", out, "-module", module,
		"-build", "-no-checkout", "-conformance")
	report := envelope.Result.Conformance
	if code != 0 || !envelope.OK || report == nil || !report.Pass {
		t.Fatalf("matching pin: code=%d error=%+v report=%+v", code, envelope.Error, report)
	}

	// Supply the earlier, unpinned generation as the first observation.
	// Copying its inputs into the second one would hide the difference.
	var result bytes.Buffer
	cli := targetCLIArgs{workspace: root, out: out, module: module, build: true, noCheckout: true, conformance: true}
	code, err = runTargetConformanceCommand(cli, before, &result)
	var changed targetEnvelope
	if err != nil || code != 1 || json.Unmarshal(result.Bytes(), &changed) != nil || changed.OK {
		t.Fatalf("added pin: code=%d error=%v output=%s", code, err, result.String())
	}
	report = changed.Result.Conformance
	if report == nil || report.Pass || len(report.Checks) != 6 || report.Checks[0].Name != "determinism" ||
		report.Checks[0].Status != "fail" || report.Checks[0].Detail != "the two generations recorded different inputs" {
		t.Fatalf("the added pin was not observed: %+v", report)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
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
	if len(report.Checks) != 6 || report.Checks[3].Name != "examples" || report.Checks[3].Status != "not-run" {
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

// The generated Rules are unchanged. An independently edited expectation
// belongs to another input revision, not to a failed answer from this build.
func TestTargetConformanceRefusesAnotherExampleRevision(t *testing.T) {
	first := exampleWorkspace(t, exampleRowsPass)
	app, err := targetgen.Generate(targetgen.Options{Root: first})
	if err != nil {
		t.Fatal(err)
	}
	root := exampleWorkspace(t, strings.Replace(exampleRowsPass, "4 | satisfied", "4 | not-satisfied", 1))
	out := filepath.Join(t.TempDir(), "app")
	// Publish a verified generation first. The later revision must not
	// replace, remove or add any member of that existing artifact.
	code, published := runTarget(t, "-workspace", first, "-out", out, "-module", "example.com/check",
		"-build", "-no-checkout", "-verify-examples")
	if code != 0 || !published.OK {
		t.Fatalf("initial publication failed: code=%d error=%+v", code, published.Error)
	}
	before := targetConformancePublishedFiles(t, out)
	if _, ok := before["codegen-manifest.json"]; !ok {
		t.Fatal("the initial publication has no manifest")
	}
	cli := targetCLIArgs{
		workspace: root, out: out, module: "example.com/check",
		build: true, noCheckout: true, conformance: true,
	}
	var buf bytes.Buffer
	code, err = runTargetConformanceCommand(cli, app, &buf)
	var response targetEnvelope
	if err != nil || code != 1 || json.Unmarshal(buf.Bytes(), &response) != nil || response.OK ||
		response.Error == nil || response.Error.Code != resultCodeTargetConformanceFailed {
		t.Fatalf("code=%d err=%v output=%s", code, err, buf.String())
	}
	report := response.Result.Conformance
	if report == nil || len(report.Checks) != 6 || report.Checks[3].Name != "examples" ||
		report.Checks[3].Status != "fail" || !strings.Contains(report.Checks[3].Detail, "no example rows were run") {
		t.Fatalf("the rows of another revision were not refused separately: %+v", report)
	}
	after := targetConformancePublishedFiles(t, out)
	if !maps.Equal(before, after) {
		t.Fatalf("the refused revision changed the published generation: before %d members, after %d", len(before), len(after))
	}
}

// Snapshot actual published member names and bytes, not the manifest's own
// claims about them. Include directories so an unexpected empty directory
// also changes the comparison.
func targetConformancePublishedFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	members := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			members[rel+"/"] = ""
			return nil
		}
		if !entry.Type().IsRegular() {
			t.Fatalf("unexpected published member type: %s", rel)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		members[rel] = string(body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return members
}
