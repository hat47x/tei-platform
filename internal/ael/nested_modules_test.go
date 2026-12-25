package ael

import (
	"strings"
	"testing"
)

// A declaration opts a nested module in by naming its directory. This is what
// makes AEL applicable to a Plugin or reference tree that is published as its
// own Go module: the tree is not the root module's build unit, so the scan skips
// it unless the declaration claims it.
func TestDeclaredNestedModuleIsScannedAndOwnedByItsComponentPath(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"app/app.go":          "package app\n",
		"app/use_extra.go":    "package app\n\nimport \"example.com/extra\"\n\nvar _ = extra.Value\n",
		"plugin/extra/go.mod": "module example.com/extra\n\ngo 1.26.0\n",
		"plugin/extra/lib.go": "package extra\n\nfunc Value() int { return 1 }\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "nestedModules": ["plugin/extra"],
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "low", "paths": ["app"]},
	    {"id": "plugin", "layer": "high", "paths": ["plugin"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ]
	  }
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan with a declared nested module: %v", err)
	}
	if len(graph.Scope.ReadNestedModules) != 1 || graph.Scope.ReadNestedModules[0] != "plugin/extra" {
		t.Fatalf("read nested modules = %v, want plugin/extra", graph.Scope.ReadNestedModules)
	}
	if len(graph.Scope.NestedModules) != 0 {
		t.Fatalf("declared nested module still reported as skipped: %v", graph.Scope.NestedModules)
	}
	pkg := graph.ByImportPath["example.com/extra"]
	if pkg == nil || pkg.Module != "example.com/extra" {
		t.Fatalf("package %q not resolved in the nested module: %+v", "example.com/extra", pkg)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	got := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")
	if len(got) != 1 || got[0].File != "app/use_extra.go" || got[0].Line != 3 {
		t.Fatalf("cross-module dependency findings = %+v, want one at app/use_extra.go:3", got)
	}
	if report.Summary.Packages != 2 {
		t.Fatalf("packages = %d, want the app package and the nested plugin package", report.Summary.Packages)
	}
}

// Without the opt-in the tree stays a separate build unit. The scan must say it
// skipped it, and must not pretend the import was judged: the import is
// reported as an undeclared external module because the root go.mod does not
// pin the nested module's path. That is the previous scope, kept for
// declarations that name nothing.
func TestUndeclaredNestedModuleStaysSkippedAndReported(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"app/app.go":          "package app\n",
		"app/use_extra.go":    "package app\n\nimport \"example.com/extra\"\n\nvar _ = extra.Value\n",
		"plugin/extra/go.mod": "module example.com/extra\n\ngo 1.26.0\n",
		"plugin/extra/lib.go": "package extra\n\nfunc Value() int { return 1 }\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "low", "paths": ["app"]},
	    {"id": "plugin", "layer": "high", "paths": ["plugin"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ]
	  }
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(graph.Scope.NestedModules) != 1 || graph.Scope.NestedModules[0] != "plugin/extra" {
		t.Fatalf("skipped nested modules = %v, want plugin/extra named", graph.Scope.NestedModules)
	}
	if len(graph.Scope.ReadNestedModules) != 0 {
		t.Fatalf("undeclared nested module was read: %v", graph.Scope.ReadNestedModules)
	}
	if graph.ByImportPath["example.com/extra"] != nil {
		t.Fatal("skipped nested module's package was indexed")
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	undeclared := findingsWithCode(report, "AEL_UNDECLARED_MODULE")
	if len(undeclared) != 1 || undeclared[0].File != "app/use_extra.go" {
		t.Fatalf("findings = %+v, want the import reported as an undeclared external module", report.Findings)
	}
	if found := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY"); len(found) != 0 {
		t.Fatalf("a skipped module was still judged as an internal edge: %+v", found)
	}
}

// TestNestedModuleDeclarationFailsClosed keeps a misspelled or contradictory
// opt-in from widening the scope silently: every entry has to name a real
// module the scan can reach.
func TestNestedModuleDeclarationFailsClosed(t *testing.T) {
	root := writeRepo(t, map[string]string{
		"app/app.go":            "package app\n",
		"plugin/extra/go.mod":   "module example.com/extra\n\ngo 1.26.0\n",
		"plugin/extra/lib.go":   "package extra\n\nfunc Value() int { return 1 }\n",
		"plugin/other/other.go": "package other\n",
	})
	cases := []struct {
		name    string
		entry   string
		wantMsg string
	}{
		{"no go.mod", "plugin/other", "no go.mod"},
		{"outside scan roots", "../elsewhere", "escapes the check root"},
		{"excluded by the declaration", "plugin/extra", "excluded"},
		{"directory the scan never reads", "plugin/testdata", "never reads"},
		{"declared twice", "plugin/extra", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			declaration := parseDeclaration(t, `{
			  "version": "tei.ael/v0",
			  "name": "fixture",
			  "nestedModules": ["`+tc.entry+`", "`+tc.entry+`"],
			  "roots": ["."],
			  "excludes": ["plugin/extra"],
			  "components": [{"id": "app", "layer": "low", "paths": ["app"]}],
			  "dependencies": {"layers": [{"id": "low", "mayDependOn": []}]}
			}`)
			_, err := Scan(root, declaration)
			if err == nil {
				t.Fatalf("nestedModules entry %q was accepted", tc.entry)
			}
			if tc.wantMsg != "" && !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("refusal for %q does not explain why: %v", tc.entry, err)
			}
		})
	}
}
