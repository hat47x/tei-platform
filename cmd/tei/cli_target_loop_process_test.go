package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// runRealTarget runs the shared CLI binary for one target command and reads the
// result envelope back, so the assertions below use the shipped command surface
// rather than the in-process handler.
func runRealTarget(t *testing.T, binary, dir string, args ...string) (int, targetEnvelope) {
	t.Helper()
	command := exec.Command(binary, append([]string{"target"}, args...)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	var envelope targetEnvelope
	decodeErr := json.Unmarshal(output, &envelope)
	if err != nil && decodeErr != nil {
		t.Fatalf("the command neither succeeded nor answered an envelope: %v\n%s", err, output)
	}
	if decodeErr != nil {
		t.Fatalf("the command did not write one JSON envelope: %v\n%s", decodeErr, output)
	}
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), envelope
		}
		t.Fatalf("run the command: %v", err)
	}
	return 0, envelope
}

// The six capabilities run from one shipped CLI in one loop: the plan says what
// would be written, the build answers the Workspace's examples and publishes,
// the placement writes beside a Host's own files, and a second plan explains the
// difference from the generation the placement made.
func TestTheTargetFoundationRunsFromOneShippedCLI(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	work := t.TempDir()
	host := filepath.Join(work, "host")
	if err := os.MkdirAll(host, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(host, "README.md"), []byte("the Host's own file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. staged plan: the members, the dependency status, and the stages this
	// command does not run, with nothing written.
	generation := filepath.Join(work, "generation")
	code, planned := runRealTarget(t, binary, work,
		"-workspace", workspaceRoot, "-out", generation, "-plan", "-no-checkout")
	if code != 0 || !planned.OK || planned.Mode != "plan" {
		t.Fatalf("plan: code=%d mode=%q error=%+v", code, planned.Mode, planned.Error)
	}
	if planned.Result.Plan == nil || !planned.Result.Plan.ReadOnly || planned.Result.ClosureStatus != "not-built" {
		t.Fatalf("plan result=%+v", planned.Result)
	}
	if len(planned.Result.Files) == 0 || planned.Result.InputRecordDigest == "" {
		t.Fatal("the plan names no member or input record")
	}
	if _, err := os.Stat(generation); !os.IsNotExist(err) {
		t.Fatalf("the plan wrote the generation directory: %v", err)
	}

	// 2. build, verify against the Workspace's own examples, and place into the
	// Host that already holds a file of its own.
	code, built := runRealTarget(t, binary, work,
		"-workspace", workspaceRoot, "-out", host,
		"-module", "example.com/foundation", "-build", "-no-checkout",
		"-verify-examples", "-place")
	if code != 0 || !built.OK {
		t.Fatalf("build/verify/place: code=%d error=%+v", code, built.Error)
	}
	if built.Result.Examples == nil || built.Result.Examples.Agreeing != 2 || built.Result.Examples.NotAgreeing != 0 {
		t.Fatalf("examples=%+v", built.Result.Examples)
	}
	if built.Result.ClosureStatus != "recorded" || built.Result.Closure == nil {
		t.Fatalf("closureStatus=%q closure=%+v", built.Result.ClosureStatus, built.Result.Closure)
	}
	if built.Result.Placement == nil || !built.Result.Placement.HostAware {
		t.Fatalf("placement=%+v", built.Result.Placement)
	}
	if body, err := os.ReadFile(filepath.Join(host, "README.md")); err != nil || string(body) != "the Host's own file\n" {
		t.Fatalf("the placement changed the Host: %q %v", body, err)
	}
	for _, name := range []string{"app.go", "quantity_is_positive.go", "codegen-manifest.json", "target-app"} {
		if _, err := os.Stat(filepath.Join(host, name)); err != nil {
			t.Fatalf("the placement wrote no %s: %v", name, err)
		}
	}

	// The placed executable runs from the Host directory it was placed into,
	// and answers the rule text rather than the generation records. The
	// expected answers are decided by the rule ("positive" is greater than
	// zero), not read back from the program.
	//
	// The published member carries no platform extension, so on Windows the
	// Host adds one before running it (the same step a Host user performs).
	executable := filepath.Join(host, "target-app")
	if runtime.GOOS == "windows" {
		raw, err := os.ReadFile(executable)
		if err != nil {
			t.Fatal(err)
		}
		executable += ".exe"
		if err := os.WriteFile(executable, raw, 0o700); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(executable)
	}
	if runtime.GOOS == "windows" {
		// The Host runs the bytes the placement wrote, with the extension this
		// platform requires; the copy must not be a different executable.
		placedBytes, err := os.ReadFile(filepath.Join(host, "target-app"))
		if err != nil {
			t.Fatal(err)
		}
		copiedBytes, err := os.ReadFile(executable)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(placedBytes, copiedBytes) {
			t.Fatal("the Host executable is not the placed member")
		}
	}
	recordPath := filepath.Join(host, "record.json")
	if err := os.WriteFile(recordPath, []byte(`{"stock.item.quantity":"4"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	placed := exec.Command(executable, recordPath)
	placed.Dir = host
	answer, err := placed.CombinedOutput()
	if err != nil {
		t.Fatalf("the placed executable did not run from the Host: %v\n%s", err, answer)
	}
	if got := strings.TrimSpace(string(answer)); got != "stock.item.quantity_positive:satisfied" {
		t.Fatalf("the placed executable answered %q, want %q", got, "stock.item.quantity_positive:satisfied")
	}
	if err := os.WriteFile(recordPath, []byte(`{"stock.item.quantity":"0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	second := exec.Command(executable, recordPath)
	second.Dir = host
	answer, err = second.CombinedOutput()
	if err != nil {
		t.Fatalf("the placed executable did not answer a second record: %v\n%s", err, answer)
	}
	ruleID, decision, ok := strings.Cut(strings.TrimSpace(string(answer)), ":")
	if !ok || ruleID != "stock.item.quantity_positive" || decision != "not-satisfied" {
		t.Fatalf("the placed executable answered zero as %q, want stock.item.quantity_positive:not-satisfied", answer)
	}

	// Follow this execution result into the same placement's records, then
	// follow the generated member back to the checked Source declaration.
	traceCommand := exec.Command(binary, "target", "-trace", "-out", host, "-workspace", workspaceRoot)
	traceCommand.Dir = host
	rawTrace, err := traceCommand.CombinedOutput()
	if err != nil {
		t.Fatalf("trace the placed generation: %v\n%s", err, rawTrace)
	}
	var traced traceEnvelope
	if err := json.Unmarshal(rawTrace, &traced); err != nil || !traced.OK || traced.Mode != "trace" {
		t.Fatalf("expected a successful trace: %v\n%s", err, rawTrace)
	}
	const memberPath = "quantity_is_positive.go"
	const sourcePath = "semantic/stock/c-rules.tei.md"
	linked := false
	for _, rule := range traced.Result.Rules {
		if rule.ID != ruleID {
			continue
		}
		if rule.ArtifactPath != sourcePath || rule.Line != 6 || len(rule.Members) != 1 || rule.Members[0] != memberPath {
			t.Fatalf("the reported decision traces to the wrong declaration or member: %+v", rule)
		}
		linked = true
	}
	if !linked {
		t.Fatalf("the placed executable reported %q, which is absent from the trace", ruleID)
	}
	linked = false
	for _, member := range traced.Result.Members {
		if member.Path == memberPath && len(member.Subjects) == 1 && member.Subjects[0] == ruleID {
			linked = true
		}
	}
	if !linked {
		t.Fatalf("member %s does not trace back to %s: %+v", memberPath, ruleID, traced.Result.Members)
	}
	linked = false
	for _, source := range traced.Result.Sources {
		if source.ID == ruleID && source.ArtifactPath == sourcePath && source.Line == 6 && source.Matches {
			linked = true
		}
	}
	if !linked {
		t.Fatalf("the reverse trace did not confirm the original Source: %+v", traced.Result.Sources)
	}
	// Remove the Host-side copies before the next plan so the plan sees the
	// generation the placement wrote, not the test's temporary files.
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if err := os.Remove(executable); err != nil {
			t.Fatal(err)
		}
	}

	// 3. a second plan of the same Host explains the difference from the
	// generation the placement made, and writes nothing.
	code, replanned := runRealTarget(t, binary, work,
		"-workspace", workspaceRoot, "-out", host, "-plan", "-place", "-no-checkout")
	if code != 0 || !replanned.OK {
		t.Fatalf("placement plan: code=%d error=%+v", code, replanned.Error)
	}
	if replanned.Result.Plan == nil || !replanned.Result.Plan.Previous || !replanned.Result.Plan.Place {
		t.Fatalf("plan=%+v", replanned.Result.Plan)
	}
	// The plan does not build, so the executable and module the placement wrote
	// are reported as no longer written by this generation: the diff explains
	// the previous generation rather than being silent about it.
	removed := replanned.Result.Diff.Removed
	joined := strings.Join(removed, ",")
	if !strings.Contains(joined, "target-app") || !strings.Contains(joined, "go.mod") {
		t.Fatalf("the plan does not explain the built members: removed=%v", removed)
	}
	if kept := replanned.Result.Diff.Kept; len(kept) == 0 {
		t.Fatalf("the plan does not name the members it would keep: %+v", replanned.Result.Diff)
	}
	if body, err := os.ReadFile(filepath.Join(host, "README.md")); err != nil || string(body) != "the Host's own file\n" {
		t.Fatalf("the second plan changed the Host: %q %v", body, err)
	}

	// 4. dependency management is exposed as a requirement the CLI enforces:
	// a standard-library application records its closure, so -require-closure
	// passes.
	code, closed := runRealTarget(t, binary, work,
		"-workspace", workspaceRoot, "-out", filepath.Join(work, "strict"),
		"-module", "example.com/strict", "-build", "-no-checkout", "-require-closure")
	if code != 0 || !closed.OK || closed.Result.ClosureStatus != "recorded" {
		t.Fatalf("require-closure: code=%d status=%q error=%+v", code, closed.Result.ClosureStatus, closed.Error)
	}
}
