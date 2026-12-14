package ael

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCheckNamesEveryDiagnosticCode keeps every finding code reachable from a
// test with its own Expected. The repository's diagnostic-code coverage check
// reads these literals; more importantly, a code no scenario produces is a
// promise the checker cannot keep.
func TestCheckNamesEveryDiagnosticCode(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":     "package pkg\n\nimport (\n\t\"example.com/other/thing\"\n\t\"tei/inner\"\n)\n\nvar _ = inner.Value\nvar _ = thing.Value\n",
		"inner/inner.go": "package inner\n\nfunc Value() int { return 1 }\n",
	})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "pkg-component", "layer": "base", "paths": ["pkg", "inner"]},
	    {"id": "empty-component", "layer": "base", "paths": ["nowhere"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "conventions": [
	    {"id": "names", "kind": "file-naming", "scope": {"components": ["pkg-component"]}, "pattern": "contract_*.go"},
	    {"id": "docs", "kind": "package-documentation"},
	    {"id": "tests", "kind": "test-file-presence"}
	  ],
	  "constraints": [
	    {"id": "no-inner", "kind": "forbidden-import", "scope": {"components": ["pkg-component"]}, "import": "tei/inner"}
	  ],
	  "verifications": [
	    {"id": "missing-package", "kind": "test-presence", "package": "tei/absent", "test": "TestAnything"}
	  ]
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	if report.Kind != "tei.ael.check/v0" {
		t.Fatalf("report kind = %q, want tei.ael.check/v0", report.Kind)
	}

	wanted := map[string]bool{
		"AEL_COMPONENT_EMPTY":              false,
		"AEL_FILE_NAME_MISMATCH":           false,
		"AEL_FORBIDDEN_IMPORT":             false,
		"AEL_PACKAGE_DOC_MISSING":          false,
		"AEL_TEST_FILE_MISSING":            false,
		"AEL_UNDECLARED_MODULE":            false,
		"AEL_VERIFICATION_PACKAGE_MISSING": false,
	}
	for _, finding := range report.Findings {
		if _, ok := wanted[finding.Code]; ok {
			wanted[finding.Code] = true
		}
	}
	for code, seen := range wanted {
		if !seen {
			t.Errorf("finding %s was not produced by the fixture: %+v", code, report.Findings)
		}
	}
}

// TestComponentExcludeSeparatesASubtree fixes the exclusion rule: a broad
// component can leave a separable sub-tree to its own component, and without
// the exclusion the two would overlap.
func TestComponentExcludeSeparatesASubtree(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"internal/foo/foo.go":         "package foo\n",
		"internal/checker/checker.go": "package checker\n",
	})
	withExclude := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "domain", "layer": "base", "paths": ["internal"], "exclude": ["internal/checker"]},
	    {"id": "checker", "layer": "base", "paths": ["internal/checker"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, withExclude)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(withExclude, "ael/fixture.json", "sha256:00", graph)
	for _, finding := range report.Findings {
		if finding.Code == "AEL_COMPONENT_OVERLAP" || finding.Code == "AEL_PACKAGE_NOT_IN_COMPONENT" {
			t.Fatalf("exclusion did not separate the sub-tree: %+v", finding)
		}
	}

	withoutExclude := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "domain", "layer": "base", "paths": ["internal"]},
	    {"id": "checker", "layer": "base", "paths": ["internal/checker"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err = Scan(root, withoutExclude)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report = Check(withoutExclude, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_COMPONENT_OVERLAP"); len(got) != 1 {
		t.Fatalf("overlap findings without exclude = %+v, want one", got)
	}
}

// TestComponentExcludeMustLieWithinPaths keeps an exclusion from silently
// naming a path the component never owned.
func TestComponentExcludeMustLieWithinPaths(t *testing.T) {
	if _, err := Parse([]byte(`{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "domain", "layer": "base", "paths": ["internal"], "exclude": ["tools/other"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)); err == nil {
		t.Fatal("an exclude outside the component paths was accepted")
	}
}

// TestCheckReportsOverlappingComponents pins the overlap code separately: the
// fixture above owns each directory once by design.
func TestCheckReportsOverlappingComponents(t *testing.T) {
	root := writeRepo(t, map[string]string{"pkg/pkg.go": "package pkg\n"})
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [
	    {"id": "first", "layer": "base", "paths": ["pkg"]},
	    {"id": "second", "layer": "base", "paths": ["pkg"]}
	  ],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_COMPONENT_OVERLAP"); len(got) != 1 {
		t.Fatalf("overlap findings = %+v, want one for pkg", got)
	}
}

// TestCheckReportsForbiddenModule pins the module policy's refusal when a pinned
// module is still declared off limits.
func TestCheckReportsForbiddenModule(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go": "package pkg\n\nimport \"example.com/forbidden/client\"\n\nvar _ = client.Value\n",
	})
	goMod := "module tei\n\ngo 1.26.0\n\nrequire example.com/forbidden v1.0.0\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	document := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
	  "dependencies": {
	    "layers": [{"id": "base", "mayDependOn": []}],
	    "modules": {"forbid": ["example.com/forbidden"]}
	  }
	}`)
	graph, err := Scan(root, document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(document, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_FORBIDDEN_MODULE"); len(got) != 1 || got[0].Line != 3 {
		t.Fatalf("forbidden module findings = %+v, want one at pkg/pkg.go:3", got)
	}
}
