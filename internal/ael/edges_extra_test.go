package ael

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileNamingConventionMismatch(t *testing.T) {
	// Repository with a file that does not match the naming convention.
	root := writeRepo(t, map[string]string{
		"good/good_ok.go": "package good\n",
		"bad/bad.go":      "package bad\n",
	})
	// Convention: files must match *_ok.go, include tests default true.
	doc := parseDeclaration(t, `{
      "version": "tei.ael/v0",
      "name": "fixture",
      "components": [{"id": "good-component", "layer": "base", "paths": ["good"]}, {"id": "bad-component", "layer": "base", "paths": ["bad"]}],
      "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
      "conventions": [{"id": "file-naming", "kind": "file-naming", "pattern": "*_ok.go"}]
    }`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(doc, "ael/fixture.json", "sha256:00", graph)
	// Expect a warning for the mismatched file.
	got := findingsWithCode(report, "AEL_FILE_NAME_MISMATCH")
	if len(got) != 1 || got[0].File != "bad/bad.go" {
		t.Fatalf("file naming mismatch findings = %+v, want one for bad/bad.go", got)
	}
	// Matching file should not produce a warning.
	for _, f := range report.Findings {
		if f.File == "good/good.go" && f.Code == "AEL_FILE_NAME_MISMATCH" {
			t.Fatalf("unexpected naming warning for good/good.go")
		}
	}
}

func TestForbiddenImportPrefixMatching(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go": "package pkg\n\nimport \"example.com/forbidden/sub\"\n\nfunc Use() {}\n",
	})
	doc := parseDeclaration(t, `{
      "version": "tei.ael/v0",
      "name": "fixture",
      "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
      "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
      "constraints": [
        {"id": "prefix", "kind": "forbidden-import", "import": "example.com/forbidden", "importPrefix": true},
        {"id": "exact",  "kind": "forbidden-import", "import": "example.com/forbidden", "importPrefix": false}
      ]
    }`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(doc, "ael/fixture.json", "sha256:00", graph)
	// The importPrefix=true constraint should produce a finding.
	pref := findingsWithCode(report, "AEL_FORBIDDEN_IMPORT")
	if len(pref) != 1 || pref[0].Rule != "prefix" {
		t.Fatalf("expected forbidden-import finding for prefix constraint, got %+v", pref)
	}
	// The exact (prefix false) constraint should not match the sub import.
	for _, f := range report.Findings {
		if f.Code == "AEL_FORBIDDEN_IMPORT" && f.Rule == "exact" {
			t.Fatalf("exact constraint should not match child import, got %+v", f)
		}
	}
}

func TestExcludeDirectoryEffect(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"included/inc.go": "package included\n\nimport \"example.com/forbidden\"\n",
		"excluded/bad.go": "package excluded\n\nimport \"example.com/forbidden\"\n",
	})
	doc := parseDeclaration(t, `{
      "version": "tei.ael/v0",
      "name": "fixture",
      "excludes": ["excluded"],
      "components": [{"id": "inc", "layer": "base", "paths": ["included"]}, {"id": "exc", "layer": "base", "paths": ["excluded"]}],
      "dependencies": {"layers": [{"id": "base", "mayDependOn": []}], "modules": {"forbid": ["example.com/forbidden"]}}
    }`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	// Ensure the excluded directory is not scanned.
	for _, pkg := range graph.Packages {
		if strings.Contains(pkg.Dir, "excluded") {
			t.Fatalf("excluded directory scanned: %s", pkg.Dir)
		}
	}
	report := Check(doc, "ael/fixture.json", "sha256:00", graph)
	// No forbidden module findings should be reported for the excluded import.
	for _, f := range report.Findings {
		if f.Code == "AEL_FORBIDDEN_MODULE" {
			t.Fatalf("unexpected forbidden module finding from excluded directory: %+v", f)
		}
	}
}

func TestScanScopeCountersHonest(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go":       "package pkg\n",
		"pkg/tagged.go":    "//go:build never_set\n\npackage pkg\n\nimport \"example.com/forbidden\"\n\nvar _ = forbidden.Value\n",
		"nested/go.mod":    "module example.com/nested\n\ngo 1.26.0\n",
		"nested/nested.go": "package nested\n",
	})
	doc := parseDeclaration(t, `{
      "version": "tei.ael/v0",
      "name": "fixture",
      "excludes": [],
      "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
      "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
    }`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if graph.Scope.FilesExcludedByBuild != 1 {
		t.Fatalf("expected 1 build-tagged file excluded, got %d", graph.Scope.FilesExcludedByBuild)
	}
	if len(graph.Scope.NestedModules) != 1 || graph.Scope.NestedModules[0] != "nested" {
		t.Fatalf("expected nested module 'nested', got %v", graph.Scope.NestedModules)
	}
}

func TestCheckStatusWarningsOnly(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"pkg/pkg.go": "package pkg\n",
	})
	doc := parseDeclaration(t, `{
      "version": "tei.ael/v0",
      "name": "fixture",
      "components": [{"id": "pkg-component", "layer": "base", "paths": ["pkg"]}],
      "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
      "conventions": [{"id": "doc", "kind": "package-documentation"}]
    }`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(doc, "ael/fixture.json", "sha256:00", graph)
	if report.Status != "warnings" {
		t.Fatalf("expected report status 'warnings', got %s", report.Status)
	}
	if report.Summary.Errors != 0 {
		t.Fatalf("expected zero errors, got %d", report.Summary.Errors)
	}
}

func TestCheckDecodesEquivalentImportLiterals(t *testing.T) {
	for _, tc := range []struct {
		name, literal string
	}{
		{"quoted", `"tei/tools/helper"`},
		{"raw", "`tei/tools/helper`"},
		{"escaped", `"tei/\x74ools/helper"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeRepo(t, map[string]string{
				"pkg/pkg.go":             "package pkg\nimport _ " + tc.literal + "\n",
				"tools/helper/helper.go": "package helper\n",
			})
			doc := parseDeclaration(t, `{
				"version":"tei.ael/v0", "name":"fixture",
				"components":[{"id":"pkg","layer":"base","paths":["pkg"]},{"id":"tools","layer":"tools","paths":["tools"]}],
				"dependencies":{"layers":[{"id":"base","mayDependOn":[]},{"id":"tools","mayDependOn":[]}]},
				"constraints":[{"id":"no-tools","kind":"forbidden-import","import":"tei/tools","importPrefix":true}]
			}`)
			graph, err := Scan(root, doc)
			if err != nil {
				t.Fatal(err)
			}
			report := Check(doc, "ael/fixture.json", "sha256:00", graph)
			for _, code := range []string{"AEL_FORBIDDEN_IMPORT", "AEL_FORBIDDEN_DEPENDENCY"} {
				got := findingsWithCode(report, code)
				if len(got) != 1 || got[0].File != "pkg/pkg.go" || got[0].Line != 2 {
					t.Fatalf("%s: %+v, want one finding at pkg/pkg.go:2", code, got)
				}
			}
		})
	}
}

func TestParseRequiresEndOfJSONInput(t *testing.T) {
	const valid = `{
		"version":"tei.ael/v0","name":"fixture",
		"components":[{"id":"pkg","layer":"base","paths":["pkg"]}],
		"dependencies":{"layers":[{"id":"base","mayDependOn":[]}]}
	}`
	for _, tc := range []struct {
		name, suffix string
		ok           bool
	}{
		{"end", "", true},
		{"whitespace", " \n\t", true},
		{"closing array", "]", false},
		{"closing object", "}", false},
		{"second value", " {}", false},
		{"invalid token", " x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse([]byte(valid + tc.suffix))
			if tc.ok && (err != nil || doc == nil) {
				t.Fatalf("valid declaration rejected: %v", err)
			}
			if !tc.ok && (err == nil || doc != nil) {
				t.Fatalf("trailing content accepted: doc=%v err=%v", doc, err)
			}
		})
	}
}

func TestScanIncludesRootPackageAndRefusesAmbiguousRoots(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"root.go":             "package root\n",
		"internal/pkg/pkg.go": "package pkg\n",
		"nested/go.mod":       "module example.com/nested\n",
		"nested/sub/sub.go":   "package sub\n",
		"ordinary.txt":        "not a directory",
	})
	doc := parseDeclaration(t, `{
		"version":"tei.ael/v0","name":"fixture",
		"components":[{"id":"all","layer":"base","paths":["."]}],
		"dependencies":{"layers":[{"id":"base","mayDependOn":[]}]}
	}`)
	graph, err := Scan(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	pkg := graph.ByImportPath["tei"]
	if len(graph.Packages) != 2 || pkg == nil || len(pkg.Files) != 1 || pkg.Files[0].Path != "root.go" {
		t.Fatalf("root package or coverage missing: %+v", graph.Packages)
	}
	if len(graph.Scope.NestedModules) != 1 || graph.Scope.NestedModules[0] != "nested" {
		t.Fatalf("nested modules: %v", graph.Scope.NestedModules)
	}
	for _, tc := range []struct {
		name  string
		roots []string
		want  string
	}{
		{"duplicate normalized", []string{"internal", "internal/."}, "overlapping scan roots"},
		{"contained", []string{"internal/pkg", "internal"}, "overlapping scan roots"},
		{"root includes child", []string{".", "internal"}, "overlapping scan roots"},
		{"ordinary file", []string{"ordinary.txt"}, "non-directory"},
		{"nested descendant", []string{"nested/sub"}, "nested module"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc.Roots = tc.roots
			if graph, err := Scan(root, doc); err == nil || !strings.Contains(err.Error(), tc.want) || graph != nil {
				t.Fatalf("graph=%v err=%v, want %q", graph, err, tc.want)
			}
		})
	}
}

func TestScanRefusesExplicitSymlinkRoots(t *testing.T) {
	root := writeRepo(t, map[string]string{"real/pkg/pkg.go": "package pkg\n"})
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "linked")); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	doc := parseDeclaration(t, `{
		"version":"tei.ael/v0","name":"fixture",
		"components":[{"id":"all","layer":"base","paths":["."]}],
		"dependencies":{"layers":[{"id":"base","mayDependOn":[]}]}
	}`)
	for _, selected := range []string{"linked", "linked/pkg"} {
		doc.Roots = []string{selected}
		if graph, err := Scan(root, doc); err == nil || !strings.Contains(err.Error(), "symbolic link") || graph != nil {
			t.Fatalf("root %q: graph=%v err=%v", selected, graph, err)
		}
	}
}
