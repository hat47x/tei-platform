package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// referenceWorkspaceForPlan returns the shipped reference Workspace, or skips.
func referenceWorkspaceForPlan(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	return root
}

// A plan reports what the generation would publish and writes nothing: the
// output directory is still absent after it.
func TestTargetPlanWritesNothingAndReportsTheFirstPublication(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlan(t)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-plan", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the plan failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Mode != "plan" {
		t.Fatalf("mode=%q", envelope.Mode)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a plan wrote the output directory: %v", err)
	}
	if envelope.Result.Plan == nil || !envelope.Result.Plan.ReadOnly {
		t.Fatalf("plan=%+v", envelope.Result.Plan)
	}
	if envelope.Result.Plan.Previous {
		t.Fatal("a plan against an absent directory reports a previous generation")
	}
	if len(envelope.Result.Files) == 0 {
		t.Fatal("the plan names no member")
	}
	if envelope.Result.InputRecordDigest == "" {
		t.Fatal("the plan names no input record")
	}
	// The two stages a plan does not run are named rather than omitted.
	statuses := map[string]string{}
	for _, stage := range envelope.Result.Plan.Stages {
		statuses[stage.Name] = stage.Status
	}
	if statuses["build"] != "not-run" || statuses["execution-verification"] != "not-run" {
		t.Fatalf("stage statuses=%v", statuses)
	}
	if statuses["rule-lowering"] != "done" {
		t.Fatalf("stage statuses=%v", statuses)
	}
	if envelope.Result.Boundary != targetPlanBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
}

// A plan against a published generation reports the change Publish would make,
// and does not write the member it reports as added.
func TestTargetPlanReportsTheChangeFromThePublishedGeneration(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlan(t)
	outDir := filepath.Join(t.TempDir(), "app")
	if code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-no-checkout",
	); code != 0 || !envelope.OK {
		t.Fatalf("the first publish failed: code=%d error=%+v", code, envelope.Error)
	}
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-plan", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the plan failed: code=%d error=%+v", code, envelope.Error)
	}
	if !envelope.Result.Plan.Previous {
		t.Fatal("the plan does not report the published generation")
	}
	added := envelope.Result.Diff.Added
	found := false
	for _, one := range added {
		if one == "line_number_is_positive.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("added=%v", added)
	}
	if _, err := os.Stat(filepath.Join(outDir, "line_number_is_positive.go")); !os.IsNotExist(err) {
		t.Fatalf("the plan wrote the member it reported as added: %v", err)
	}
	// The published generation is exactly the one the first publish wrote.
	if _, err := os.Stat(filepath.Join(outDir, "codegen-manifest.json")); err != nil {
		t.Fatalf("the plan disturbed the published generation: %v", err)
	}
}

// A plan refuses what Publish refuses: an edited published generation is not
// replaced without -replace, and the plan says so before anything is written.
func TestTargetPlanRefusesAnEditedGeneration(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlan(t)
	outDir := filepath.Join(t.TempDir(), "app")
	if code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-no-checkout",
	); code != 0 || !envelope.OK {
		t.Fatalf("the first publish failed: code=%d error=%+v", code, envelope.Error)
	}
	edited := filepath.Join(outDir, "quantity_is_positive.go")
	const addition = "\n// a person edited this file\n"
	raw, err := os.ReadFile(edited)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(edited, append(raw, []byte(addition)...), 0o600); err != nil {
		t.Fatal(err)
	}
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-plan", "-no-checkout",
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetPublishFailed {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "would not be published") {
		t.Fatalf("message=%q", envelope.Error.Message)
	}
	after, err := os.ReadFile(edited)
	if err != nil || string(after) != string(raw)+addition {
		t.Fatalf("the refused plan changed the edited file: %v", err)
	}
}

func TestTargetPlanRefusesStepsThatWriteOrAsk(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlan(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "build",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-plan", "-build", "-module", "example.com/plan"},
			want: "-plan cannot be combined with -build",
		},
		{
			name: "verify",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-plan", "-build", "-module", "example.com/plan", "-verify", "cases.json"},
			want: "-plan cannot be combined with -verify",
		},
		{
			name: "c target",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "bundle"), "-plan", "-target", "c"},
			want: "-plan is available for -target go only",
		},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			code, envelope := runTargetFailure(t, one.args...)
			if code != 2 {
				t.Fatalf("exit code=%d, want 2", code)
			}
			if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("error=%+v", envelope.Error)
			}
			if !strings.Contains(envelope.Error.Message, one.want) {
				t.Fatalf("message=%q, want %q", envelope.Error.Message, one.want)
			}
		})
	}
}

func TestTargetHelpNamesThePlanFlag(t *testing.T) {
	var out strings.Builder
	if code, err := runTargetCommand([]string{"-h"}, &out); code != 0 || err != nil {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "-plan") {
		t.Fatalf("the help does not name -plan:\n%s", out.String())
	}
}
