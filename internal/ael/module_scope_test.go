package ael

import (
	"os"
	"path/filepath"
	"testing"
)

// writeModuleRepo writes a minimal Go module under the module path the test
// names. The repository under check supplies its own module path; a checker
// that names one repository's module in code cannot read this fixture at all.
func writeModuleRepo(t *testing.T, module string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module " + module + "\n\ngo 1.26.0\n"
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

// TestScanUsesTheModuleTheRepositoryDeclares proves the checker resolves the
// module path from the scanned go.mod instead of a module name compiled into
// this binary. The same dependency is forbidden once and permitted once. The
// pair is what keeps the assertion specific: an import misclassified as
// external would not produce the named AEL_FORBIDDEN_DEPENDENCY at the import
// line (it would be judged as an undeclared external module instead).
func TestScanUsesTheModuleTheRepositoryDeclares(t *testing.T) {
	const module = "example.com/acme-orders"
	root := writeModuleRepo(t, module, map[string]string{
		"app/app.go":       "package app\n",
		"ports/ports.go":   "package ports\n\nfunc Open() int { return 1 }\n",
		"app/use_ports.go": "package app\n\nimport \"example.com/acme-orders/ports\"\n\nvar _ = ports.Open\n",
	})

	strict := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "low", "paths": ["app"]},
	    {"id": "ports", "layer": "high", "paths": ["ports"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ]
	  }
	}`)
	graph, err := Scan(root, strict)
	if err != nil {
		t.Fatalf("scan a repository whose module path is not the checker's own: %v", err)
	}
	if graph.Module != module {
		t.Fatalf("graph module = %q, want the scanned go.mod's %q", graph.Module, module)
	}
	if graph.ByImportPath[module+"/ports"] == nil {
		t.Fatalf("import path %q was not resolved as a package of the scanned module", module+"/ports")
	}
	report := Check(strict, "ael/fixture.json", "sha256:00", graph)
	if report.Module != module {
		t.Fatalf("report module = %q, want the scanned go.mod's %q, so a clean result names the module it judged", report.Module, module)
	}
	got := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY")
	if len(got) != 1 || got[0].File != "app/use_ports.go" || got[0].Line != 3 {
		t.Fatalf("forbidden findings = %+v, want exactly the production import of the scanned module's package", got)
	}

	permitted := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [
	    {"id": "app", "layer": "low", "paths": ["app"]},
	    {"id": "ports", "layer": "high", "paths": ["ports"]}
	  ],
	  "dependencies": {
	    "layers": [
	      {"id": "low", "mayDependOn": []},
	      {"id": "high", "mayDependOn": []}
	    ],
	    "allowedEdges": [{"from": "app", "to": "ports", "reason": "declared port dependency"}]
	  }
	}`)
	graph, err = Scan(root, permitted)
	if err != nil {
		t.Fatalf("rescan under the permitting declaration: %v", err)
	}
	report = Check(permitted, "ael/fixture.json", "sha256:00", graph)
	if found := findingsWithCode(report, "AEL_FORBIDDEN_DEPENDENCY"); len(found) != 0 {
		t.Fatalf("the declared allowed edge was not honoured on a foreign module: %+v", found)
	}
	if report.Summary.Packages != 2 || report.Status != "clean" {
		t.Fatalf("report = %+v, want both packages owned and clean", report)
	}
}
