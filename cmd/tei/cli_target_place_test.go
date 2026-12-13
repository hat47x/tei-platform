package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// referenceWorkspaceForPlacement returns the shipped reference Workspace, or
// skips a test when it is unavailable.
func referenceWorkspaceForPlacement(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	return root
}

// writeHostFile writes one file of a Host directory.
func writeHostFile(t *testing.T, root, path, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A placement writes the generation beside the Host's own files and leaves
// them untouched.
func TestTargetPlaceWritesBesideHostFiles(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "the Host's readme\n")
	writeHostFile(t, host, "cmd/main.go", "package main\n")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-place", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the placement failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.Placement == nil || !envelope.Result.Placement.HostAware {
		t.Fatalf("placement=%+v", envelope.Result.Placement)
	}
	if envelope.Result.Boundary != targetPlacementBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
	if _, err := os.Stat(filepath.Join(host, "app.go")); err != nil {
		t.Fatalf("the placement wrote no member: %v", err)
	}
	// The Host's own files are exactly as the Host wrote them.
	readme, err := os.ReadFile(filepath.Join(host, "README.md"))
	if err != nil || string(readme) != "the Host's readme\n" {
		t.Fatalf("the placement changed the Host's readme: %q %v", readme, err)
	}
	mainFile, err := os.ReadFile(filepath.Join(host, "cmd", "main.go"))
	if err != nil || string(mainFile) != "package main\n" {
		t.Fatalf("the placement changed a Host file: %q %v", mainFile, err)
	}
}

// A member path the Host already holds is refused with its own code, and
// nothing is written.
func TestTargetPlaceRefusesAHostPath(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	// app.go is the generated caller, so a Host file at that path conflicts.
	writeHostFile(t, host, "app.go", "package handwritten\n")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-place", "-no-checkout",
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetPlacementRefused {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "app.go") {
		t.Fatalf("the refusal does not name the Host path: %q", envelope.Error.Message)
	}
	if body, _ := os.ReadFile(filepath.Join(host, "app.go")); string(body) != "package handwritten\n" {
		t.Fatalf("the refused placement changed the Host's file: %q", body)
	}
	if _, err := os.Stat(filepath.Join(host, "codegen-manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("the refused placement wrote a manifest: %v", err)
	}
}

// A plan of a placement writes nothing and reports the Host path conflict as a
// refusal.
func TestTargetPlanPlaceWritesNothing(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "host\n")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-plan", "-place", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the placement plan failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Mode != "plan" {
		t.Fatalf("mode=%q", envelope.Mode)
	}
	if envelope.Result.Plan == nil || !envelope.Result.Plan.Place {
		t.Fatalf("plan=%+v", envelope.Result.Plan)
	}
	if _, err := os.Stat(filepath.Join(host, "app.go")); !os.IsNotExist(err) {
		t.Fatalf("the placement plan wrote a member: %v", err)
	}
	if _, err := os.Stat(filepath.Join(host, "codegen-manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("the placement plan wrote a manifest: %v", err)
	}
	statuses := map[string]string{}
	for _, stage := range envelope.Result.Plan.Stages {
		statuses[stage.Name] = stage.Status
	}
	if statuses["placement"] != "done" {
		t.Fatalf("stage statuses=%v", statuses)
	}
	if envelope.Result.Boundary != targetPlacementPlanBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}

	// The same Host with a conflicting path refuses the plan before anything
	// is written.
	writeHostFile(t, host, "app.go", "package handwritten\n")
	refusedCode, refused := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", host,
		"-plan", "-place", "-no-checkout",
	)
	if refusedCode != 1 {
		t.Fatalf("exit code=%d, want 1", refusedCode)
	}
	if refused.Error == nil || refused.Error.Code != resultCodeTargetPlacementRefused {
		t.Fatalf("error=%+v", refused.Error)
	}
	if body, _ := os.ReadFile(filepath.Join(host, "app.go")); string(body) != "package handwritten\n" {
		t.Fatalf("the refused plan changed the Host's file: %q", body)
	}
}

// A placement is never combined with the atomic whole-directory replacement,
// which would throw the Host away, and is refused for the C target.
func TestTargetPlaceRefusesAtomicAndCTarget(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "atomic",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "host"), "-place", "-atomic", "-no-checkout"},
			want: "-place cannot be combined with -atomic",
		},
		{
			name: "c target",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "host"), "-place", "-target", "c"},
			want: "-place is available for -target go only",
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

func TestTargetHelpNamesThePlaceFlag(t *testing.T) {
	var out strings.Builder
	if code, err := runTargetCommand([]string{"-h"}, &out); code != 0 || err != nil {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "-place") {
		t.Fatalf("the help does not name -place:\n%s", out.String())
	}
}
