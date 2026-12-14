package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/ael"
)

// writeAELFixture writes a repository with a declaration and returns its root.
func writeAELFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":         "module tei\n\ngo 1.26.0\n",
		"core/core.go":   "package core\n",
		"loose/loose.go": "package loose\n\nimport \"tei/core\"\n\nvar _ = core.Value\n",
		"ael/tei.ael.json": `{
		  "version": "tei.ael/v0",
		  "name": "fixture",
		  "components": [{"id": "core-component", "layer": "base", "paths": ["core"]}],
		  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
		}`,
	}
	for relative, content := range files {
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("create fixture dir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", relative, err)
		}
	}
	return root
}

// TestAELCheckReportsViolation fixes the command contract: a repository whose
// package no component owns exits 1, and its JSON report says violations rather
// than hiding the finding behind a zero exit.
func TestAELCheckReportsViolation(t *testing.T) {
	root := writeAELFixture(t)
	var out bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", root}, &out)
	if err != nil {
		t.Fatalf("ael check: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (violations)", code)
	}
	var report ael.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out.String())
	}
	if report.Kind != ael.CheckKind || report.Status != "violations" || report.Summary.Errors == 0 {
		t.Fatalf("report = %s status=%s errors=%d", report.Kind, report.Status, report.Summary.Errors)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "AEL_PACKAGE_NOT_IN_COMPONENT" && finding.Package == "tei/loose" {
			found = true
		}
	}
	if !found {
		t.Fatalf("report does not name tei/loose: %+v", report.Findings)
	}
	if report.Declaration.Path != "ael/tei.ael.json" {
		t.Fatalf("declaration path = %q, want ael/tei.ael.json", report.Declaration.Path)
	}
	if !strings.HasPrefix(report.Declaration.Digest, "sha256:") {
		t.Fatalf("declaration digest = %q, want a sha256 digest", report.Declaration.Digest)
	}
}

// TestAELCheckTextNamesLocation fixes the human rendering, which is what a
// developer reads before opening the file.
func TestAELCheckTextNamesLocation(t *testing.T) {
	root := writeAELFixture(t)
	var out bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", root, "-format", "text"}, &out)
	if err != nil {
		t.Fatalf("ael check: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	text := out.String()
	for _, wanted := range []string{"status: violations", "AEL_PACKAGE_NOT_IN_COMPONENT", "loose"} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("text report does not contain %q:\n%s", wanted, text)
		}
	}
}

// TestAELVerifyReportsFailure fixes the verify contract: a declared command
// whose exit code contradicts the declaration exits 1 and names the failure.
func TestAELVerifyReportsFailure(t *testing.T) {
	root := writeAELFixture(t)
	declaration := `{
	  "version": "tei.ael/v0",
	  "name": "verify-fixture",
	  "roots": ["core"],
	  "components": [{"id": "core-component", "layer": "base", "paths": ["core"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "wrong", "kind": "command", "command": "go", "args": ["version"], "expectExitCode": 1}
	  ]
	}`
	path := filepath.Join(root, "verify.ael.json")
	if err := os.WriteFile(path, []byte(declaration), 0o644); err != nil {
		t.Fatalf("write declaration: %v", err)
	}
	var out bytes.Buffer
	code, err := runAELVerifyCommand([]string{"-root", root, "-declaration", path, "-format", "json"}, &out)
	if err != nil {
		t.Fatalf("ael verify: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	var report ael.VerifyReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out.String())
	}
	if report.Kind != ael.VerifyKind || report.Status != ael.VerifyFailed || report.Summary.Failed != 1 {
		t.Fatalf("report = %+v, want one failed verification", report)
	}
}

// TestAELCheckRefusesUnusableInput keeps argument and declaration failures at
// exit 2: a check that could not read its declaration did not check anything.
func TestAELCheckRefusesUnusableInput(t *testing.T) {
	root := writeAELFixture(t)
	cases := []struct {
		name string
		args []string
	}{
		{"unknown format", []string{"-root", root, "-format", "yaml"}},
		{"unknown severity", []string{"-root", root, "-fail-on", "info"}},
		{"positional", []string{"-root", root, "extra"}},
		{"missing declaration", []string{"-root", root, "-declaration", filepath.Join(root, "missing.json")}},
		{"no subcommand", []string{"-root", root}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if tc.name == "no subcommand" {
				code, _ := runAELCommand(nil, &out)
				if code != 2 {
					t.Fatalf("exit code = %d, want 2", code)
				}
				return
			}
			code, err := runAELCheckCommand(tc.args, &out)
			if err == nil || code != 2 {
				t.Fatalf("code=%d err=%v, want exit 2 with an error", code, err)
			}
		})
	}
}
