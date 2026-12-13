package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// referenceWorkspaceForClosure returns the shipped reference Workspace, or
// skips a test when it is unavailable.
func referenceWorkspaceForClosure(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	return root
}

// A standard-library application records its closure, so -require-closure
// passes and the result says the closure was recorded.
func TestTargetRequireClosurePassesForAStandardLibraryApplication(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/closure",
		"-build", "-no-checkout",
		"-require-closure",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the build failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.ClosureStatus != "recorded" {
		t.Fatalf("closureStatus=%q", envelope.Result.ClosureStatus)
	}
	if envelope.Result.Closure == nil {
		t.Fatal("the result carries no closure")
	}
}

// A generated reader needs an external module the closure cannot verify, so a
// caller that requires a closure is refused before anything is published.
func TestTargetRequireClosureRefusesAnUnverifiedReaderClosure(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-reader", declarationReaderID,
		"-module", "example.com/generated-reader",
		"-build", "-no-checkout",
		"-require-closure",
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetClosureUnverified {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "dependency closure was not recorded") {
		t.Fatalf("message=%q", envelope.Error.Message)
	}
	// Nothing was placed: an artifact whose dependencies are unknown is not
	// published just because the build succeeded.
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a refused closure still published a generation: %v", err)
	}
}

// Without -require-closure the same reader build keeps the warning and the
// "not-recorded" status, and publishes: the caller decides whether to accept
// an unverified closure.
func TestTargetReaderBuildWithoutRequireClosurePublishesWithAWarning(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-reader", declarationReaderID,
		"-module", "example.com/generated-reader",
		"-build", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the reader build failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.ClosureStatus != "not-recorded" {
		t.Fatalf("closureStatus=%q", envelope.Result.ClosureStatus)
	}
	if envelope.Result.Closure != nil {
		t.Fatal("the reader build claimed a closure")
	}
	if len(envelope.Result.Warnings) == 0 {
		t.Fatal("the reader build did not warn about the unverified closure")
	}
}

func TestTargetRequireClosureRequiresABuildAndAGoTarget(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no build",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-require-closure"},
			want: "-require-closure requires -build",
		},
		{
			name: "c target",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "bundle"), "-target", "c", "-build", "-module", "example.com/bundle", "-require-closure"},
			want: "-require-closure is available for -target go only",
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

// A plan and a C bundle build nothing here, so their closure status says so.
func TestTargetPlanSaysNoClosureWasBuilt(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	for _, target := range []string{"go", "c"} {
		t.Run(target, func(t *testing.T) {
			code, envelope := runTarget(t,
				"-workspace", workspaceRoot,
				"-out", filepath.Join(t.TempDir(), "out"),
				"-target", target, "-plan", "-no-checkout",
			)
			if code != 0 || !envelope.OK {
				t.Fatalf("the plan failed: code=%d error=%+v", code, envelope.Error)
			}
			if envelope.Result.ClosureStatus != "not-built" {
				t.Fatalf("closureStatus=%q", envelope.Result.ClosureStatus)
			}
		})
	}
}

func TestTargetHelpNamesTheRequireClosureFlag(t *testing.T) {
	var out strings.Builder
	if code, err := runTargetCommand([]string{"-h"}, &out); code != 0 || err != nil {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "-require-closure") {
		t.Fatalf("the help does not name -require-closure:\n%s", out.String())
	}
}
