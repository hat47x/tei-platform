package main

import (
	"encoding/json"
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

// A generated reader's module graph is verified against go.sum, so a caller
// that requires a closure gets one: the reader build records the modules it
// compiled and publishes.
func TestTargetRequireClosurePassesForAGeneratedReader(t *testing.T) {
	workspaceRoot := referenceWorkspaceForClosure(t)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-reader", declarationReaderID,
		"-module", "example.com/generated-reader",
		"-build", "-no-checkout",
		"-require-closure",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the reader build was refused: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.ClosureStatus != "recorded" || envelope.Result.Closure == nil {
		t.Fatalf("closureStatus=%q closure=%+v", envelope.Result.ClosureStatus, envelope.Result.Closure)
	}
	if _, err := os.Stat(filepath.Join(outDir, "build-closure.json")); err != nil {
		t.Fatalf("the verified reader closure was not published: %v", err)
	}
}

// The reader's module closure names the modules the build compiled and how
// they were verified; it is not an empty closure with a warning.
func TestTargetReaderBuildRecordsAVerifiedModuleClosure(t *testing.T) {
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
	if envelope.Result.ClosureStatus != "recorded" || envelope.Result.Closure == nil {
		t.Fatalf("closureStatus=%q closure=%+v", envelope.Result.ClosureStatus, envelope.Result.Closure)
	}
	for _, warning := range envelope.Result.Warnings {
		if strings.Contains(warning, "build closure not recorded") {
			t.Fatalf("the reader build still reports an unverified closure: %q", warning)
		}
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "build-closure.json"))
	if err != nil {
		t.Fatalf("the reader closure was not published: %v", err)
	}
	var recorded struct {
		Modules            []struct{ Path, Version, Sum, GoMod string } `json:"modules"`
		ModuleVerification string                                       `json:"moduleVerification"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatalf("decode the reader closure: %v", err)
	}
	if len(recorded.Modules) == 0 || recorded.ModuleVerification == "" {
		t.Fatalf("the reader closure names no verified module: %s", raw)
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
