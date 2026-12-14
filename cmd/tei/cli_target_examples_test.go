package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exampleWorkspace writes a Workspace whose own example table states records
// and the answers it expects. The expectations are written by hand here; the
// test does not read them back from the generated application.
func exampleWorkspace(t *testing.T, examples string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: rule_example\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
		"semantic/stock/stock.tei": "namespace stock\n\ntype Quantity from std.decimal\n\n" +
			"data Shelf {\n    attribute shelfId type std.identifier\n    relation items to stock.item many\n}\n\n" +
			"data Item {\n    attribute code type std.code\n    attribute quantity type stock.quantity\n}\n",
		"semantic/stock/c-rules.tei.md": "# 在庫の規則\n\n```tei\nnamespace stock\n\n" +
			"rule stock.item.quantity_positive:\n  stock.item.quantity is positive\n\n" +
			"rule stock.shelf.items.code_unique:\n  stock.item.code is unique per stock.shelf.items\n```\n",
	}
	if examples != "" {
		files["semantic/stock/b-examples.tei.md"] = examples
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const exampleRowsPass = "# 在庫の例\n\n" +
	"<!-- tei: example of stock.item expecting stock.shelf.items.code_unique satisfied -->\n" +
	"| code | quantity | stock.item.quantity_positive |\n| --- | --- | --- |\n" +
	"| A-1 | 4 | satisfied |\n| B-2 | | undecided |\n| C-3 | 0 | |\n"

const exampleRowsMismatch = "# 在庫の例\n\n" +
	"<!-- tei: example of stock.item expecting stock.shelf.items.code_unique satisfied -->\n" +
	"| code | quantity | stock.item.quantity_positive |\n| --- | --- | --- |\n" +
	"| A-1 | 4 | not-satisfied |\n| B-2 | | undecided |\n"

// The built application answers the Workspace's own examples, and the
// generation is published only when every asked row agrees.
func TestTargetVerifyExamplesPassesAndPublishes(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/examples",
		"-build", "-no-checkout",
		"-verify-examples",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the example verification failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.Examples == nil {
		t.Fatal("the result carries no example report")
	}
	report := envelope.Result.Examples
	if report.Agreeing != 2 || report.NotAgreeing != 0 {
		t.Fatalf("examples agreeing=%d notAgreeing=%d, want 2/0", report.Agreeing, report.NotAgreeing)
	}
	// The relation-wide rule is not part of this application, so its
	// expectation is reported as not checked rather than as agreement.
	found := false
	for _, one := range report.NotChecked {
		if one.Rule == "stock.shelf.items.code_unique" && strings.Contains(one.Reason, "not lowered") {
			found = true
		}
	}
	if !found {
		t.Fatalf("notChecked=%+v", report.NotChecked)
	}
	if report.Boundary != targetExamplesBoundary {
		t.Fatalf("boundary=%q", report.Boundary)
	}
	if envelope.Result.ClosureStatus != "recorded" {
		t.Fatalf("closureStatus=%q", envelope.Result.ClosureStatus)
	}
	if _, err := os.Stat(filepath.Join(outDir, "codegen-manifest.json")); err != nil {
		t.Fatalf("the verified generation was not published: %v", err)
	}
}

// An example the executable answers differently withholds the generation.
func TestTargetVerifyExamplesRefusesAMismatch(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsMismatch)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/examples",
		"-build", "-no-checkout",
		"-verify-examples",
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetExamplesFailed {
		t.Fatalf("error=%+v", envelope.Error)
	}
	report := envelope.Result.Examples
	if report == nil || report.NotAgreeing != 1 {
		t.Fatalf("report=%+v", report)
	}
	if report.Cases[0].Answers[0].Expected != "not-satisfied" || report.Cases[0].Answers[0].Actual != "satisfied" {
		t.Fatalf("the mismatch does not name both answers: %+v", report.Cases[0].Answers[0])
	}
	if envelope.Result.Boundary != targetExamplesFailedBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a failed example verification published a generation: %v", err)
	}
}

func TestTargetVerifyExamplesRequiresBuildAndGo(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, exampleRowsPass)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no build",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-verify-examples"},
			want: "-verify-examples requires -build",
		},
		{
			name: "c target",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "bundle"), "-target", "c", "-build", "-module", "example.com/bundle", "-verify-examples"},
			want: "-verify-examples is available for -target go only",
		},
		{
			name: "with verify",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-module", "example.com/app", "-build", "-verify", "cases.json", "-verify-examples"},
			want: "-verify-examples cannot be combined with -verify",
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

func TestTargetHelpNamesTheVerifyExamplesFlag(t *testing.T) {
	var out strings.Builder
	if code, err := runTargetCommand([]string{"-h"}, &out); code != 0 || err != nil {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "-verify-examples") {
		t.Fatalf("the help does not name -verify-examples:\n%s", out.String())
	}
}
