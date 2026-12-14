package ael

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeRepo writes a minimal Go module so a check has real source to read. The
// fixture is independent of the declaration: the test states what the scanner
// should find, not what the implementation happens to produce.
func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module tei\n\ngo 1.26.0\n"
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

func parseDeclaration(t *testing.T, source string) *Document {
	t.Helper()
	document, err := Parse([]byte(source))
	if err != nil {
		t.Fatalf("parse declaration: %v", err)
	}
	return document
}

func findingsWithCode(report Report, code string) []Finding {
	var found []Finding
	for _, finding := range report.Findings {
		if finding.Code == code {
			found = append(found, finding)
		}
	}
	return found
}

// TestCheckReportsForbiddenDependency fixes the direction rule: the low layer
// imports the high layer, and the check names the exact file and line instead of
// the package in general.
func TestCheckReportsForbiddenDependency(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"core/core.go": "package core\n\nfunc Value() int { return 1 }\n",
		"app/app.go":   "package app\n\nimport \"tei/core\"\n\nfunc Use() int { return core.Value() }\n",
		"bad/bad.go":   "package bad\n\nimport \"tei/app\"\n\nfunc Use() int { return app.Use() }\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "core-component", "layer": "base", "paths": ["core"]},
	    {"id": "app-component", "layer": "app", "paths": ["app"]},
	    {"id": "bad-component", "layer": "bad", "paths": ["bad"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "base", "mayDependOn": []},
	      {"id": "app", "mayDependOn": ["base"]},
	      {"id": "bad", "mayDependOn": []}
	    ]
	  }
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)

	got := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")
	if len(got) != 1 {
		t.Fatalf("forbidden dependencies=%d, want 1: %+v", len(got), report.Findings)
	}
	if got[0].File != "bad/bad.go" || got[0].Line != 3 {
		t.Fatalf("finding location = %s:%d, want bad/bad.go:3", got[0].File, got[0].Line)
	}
	if got[0].Component != "bad-component" {
		t.Fatalf("finding component = %q, want bad-component", got[0].Component)
	}
	if report.Status != "violations" || report.Summary.Errors != len(report.Findings) {
		t.Fatalf("report status/errors = %s/%d, want violations and every finding an error", report.Status, report.Summary.Errors)
	}
}

// TestCheckReportsUndeclaredPackage holds coverage: a package no component owns
// is an error rather than silently outside the architecture.
func TestCheckReportsUndeclaredPackage(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"owned/owned.go": "package owned\n",
		"loose/loose.go": "package loose\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "owned-component", "layer": "base", "paths": ["owned"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_PACKAGE_NOT_IN_COMPONENT")
	if len(got) != 1 || got[0].Package != "tei/loose" {
		t.Fatalf("unowned packages = %+v, want tei/loose", got)
	}
}

// TestCheckReportsForbiddenSymbol reads the selector, not the import: a package
// that would otherwise be legal still cannot call os.Exit.
func TestCheckReportsForbiddenSymbol(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go": "package pkg\n\nimport \"os\"\n\nfunc Quit() {\n\tos.Exit(1)\n}\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "constraints": [{
	    "id": "no-os-exit",
	    "kind": "forbidden-symbol",
	    "symbol": "os.Exit",
	    "scope": {"components": ["pkg-component"]}
	  }]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_FORBIDDEN_SYMBOL")
	if len(got) != 1 || got[0].File != "pkg/pkg.go" || got[0].Line != 6 {
		t.Fatalf("forbidden symbols = %+v, want pkg/pkg.go:6", got)
	}
}

// TestCheckReportsMissingVerificationTest keeps the verification section
// honest: naming a test that does not exist is an error, not a note.
func TestCheckReportsMissingVerificationTest(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":      "package pkg\n",
		"pkg/pkg_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestSomething(t *testing.T) {}\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "exists", "kind": "test-presence", "package": "tei/pkg", "test": "TestSomething"},
	    {"id": "missing", "kind": "test-presence", "package": "tei/pkg", "test": "TestNotHere"}
	  ]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_VERIFICATION_TEST_MISSING")
	if len(got) != 1 || got[0].Rule != "missing" {
		t.Fatalf("missing verifications = %+v, want the missing rule only", got)
	}
}

// TestCheckReportsWarningWithoutFailing holds the severity split: a convention
// documents debt as a warning, while the report still names every package.
func TestCheckReportsWarningWithoutFailing(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go": "package pkg\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "conventions": [{"id": "package-documentation", "kind": "package-documentation"}]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_PACKAGE_DOC_MISSING")
	if len(got) != 1 || got[0].Severity != SeverityWarning {
		t.Fatalf("package documentation findings = %+v, want one warning", got)
	}
	if report.Status != "warnings" || report.Summary.Errors != 0 {
		t.Fatalf("report = %s errors=%d, want warnings and no errors", report.Status, report.Summary.Errors)
	}
}

// TestParseRefusesWhatItCannotCheck pins the fail-closed reader: an unknown
// version, an unknown field and a wildcard component path are refused instead of
// read with guessed semantics.
func TestParseRefusesWhatItCannotCheck(t *testing.T) {
	cases := map[string]string{
		"unknown version": `{"version": "tei.ael/v9", "name": "x", "components": [], "dependencies": {"layers": []}}`,
		"unknown field":   `{"version": "tei.ael/v0", "name": "x", "components": [], "dependencies": {"layers": []}, "extra": true}`,
		"wildcard path": `{
		  "version": "tei.ael/v0", "name": "x",
		  "components": [{"id": "all", "layer": "base", "paths": ["internal/*"]}],
		  "dependencies": {"layers": [{"id": "base"}]}
		}`,
		"missing layer": `{
		  "version": "tei.ael/v0", "name": "x",
		  "components": [{"id": "all", "layer": "nowhere", "paths": ["internal"]}],
		  "dependencies": {"layers": [{"id": "base"}]}
		}`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(source))
			if err == nil {
				t.Fatal("declaration was accepted")
			}
			if strings.TrimSpace(err.Error()) == "" {
				t.Fatal("refusal carried no message")
			}
		})
	}
}

// TestScanRecordsWhatItDidNotRead holds the honesty of a clean report: build
// constraints, nested modules and declared exclusions are counted, so a reader
// can tell "checked and clean" from "not looked at".
func TestScanRecordsWhatItDidNotRead(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":           "package pkg\n",
		"pkg/tagged.go":        "//go:build never_set\n\npackage pkg\n\nimport \"example.com/forbidden\"\n\nvar _ = forbidden.Value\n",
		"excluded/excluded.go": "package excluded\n",
		"nested/go.mod":        "module example.com/nested\n\ngo 1.26.0\n",
		"nested/nested.go":     "package nested\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "excludes": ["excluded"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if graph.Scope.FilesExcludedByBuild != 1 {
		t.Fatalf("build-tagged files skipped = %d, want 1", graph.Scope.FilesExcludedByBuild)
	}
	if len(graph.Scope.NestedModules) != 1 || graph.Scope.NestedModules[0] != "nested" {
		t.Fatalf("nested modules = %v, want [nested]", graph.Scope.NestedModules)
	}
	if graph.Scope.ExcludedDirectories != 1 {
		t.Fatalf("excluded directories = %d, want 1", graph.Scope.ExcludedDirectories)
	}
	if graph.Scope.Files != 1 || graph.Scope.Packages != 1 {
		t.Fatalf("scope = %+v, want one package with one file", graph.Scope)
	}
}

// TestCheckRepeatsScopeInTheReport keeps the report self-describing: a reader
// of the JSON should not have to guess which roots produced it.
func TestCheckRepeatsScopeInTheReport(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["pkg"],
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	if len(report.Scope.Roots) != 1 || report.Scope.Roots[0] != "pkg" {
		t.Fatalf("report roots = %v, want [pkg]", report.Scope.Roots)
	}
	if report.Scope.Packages != 1 || report.Scope.Files != 1 {
		t.Fatalf("report scope = %+v, want one package and one file", report.Scope)
	}
}

// TestCheckReportsTestFilePresence holds the per-package test convention: a
// package with no _test.go file is reported as a warning, and a package with one
// is not.
func TestCheckReportsTestFilePresence(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"tested/tested.go":      "package tested\n",
		"tested/tested_test.go": "package tested\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n",
		"untested/untested.go":  "package untested\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "tested-component", "layer": "base", "paths": ["tested"]},
	    {"id": "untested-component", "layer": "base", "paths": ["untested"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "conventions": [{"id": "test-file-presence", "kind": "test-file-presence"}]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_TEST_FILE_MISSING")
	if len(got) != 1 || got[0].Package != "tei/untested" || got[0].Severity != SeverityWarning {
		t.Fatalf("test-file findings = %+v, want one warning for tei/untested", got)
	}
}

// TestScanSkipsTestdata keeps fixture trees out of the architecture: a Go file
// under testdata is input to a test, not a package the module builds.
func TestScanSkipsTestdata(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":                   "package pkg\n",
		"pkg/testdata/fixture/main.go": "package main\n\nfunc main() {}\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, pkg := range graph.Packages {
		if strings.Contains(pkg.Dir, "testdata") {
			t.Fatalf("scan read a testdata package: %s", pkg.Dir)
		}
	}
	if len(graph.Packages) != 1 {
		t.Fatalf("packages = %d, want 1", len(graph.Packages))
	}
}
