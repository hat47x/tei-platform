package ael

import (
	"os"
	"path/filepath"
	"testing"
)

// go.mod may spell a module path as a quoted string. readGoMod already strips the
// quotes from the module line; a requirement token needs the same treatment, or a
// legitimately pinned dependency looks undeclared and a forbid rule would not
// match it by name.
func TestQuotedRequireTokensAreComparedWithoutQuotes(t *testing.T) {
	const dep = "example.com/quoted-dep"
	root := t.TempDir()
	gomod := "module example.com/app\n\ngo 1.26.0\n\nrequire (\n\t\"" + dep + "\" v1.2.3\n)\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	source := "package app\n\nimport _ \"" + dep + "\"\n"
	if err := os.WriteFile(filepath.Join(root, "app.go"), []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "fixture",
	  "roots": ["."],
	  "components": [{"id": "app", "layer": "base", "paths": ["."]}],
	  "dependencies": {
	    "layers": [{"id": "base", "mayDependOn": []}],
	    "modules": {"forbid": ["example.com/quoted-dep"]}
	  }
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	if got := findingsWithCode(report, "AEL_UNDECLARED_MODULE"); len(got) != 0 {
		t.Fatalf("a quoted require was treated as undeclared: %+v", got)
	}
	forbidden := findingsWithCode(report, "AEL_FORBIDDEN_MODULE")
	if len(forbidden) != 1 || forbidden[0].Line != 3 {
		t.Fatalf("forbidden-module findings = %+v, want the quoted dependency matched by name at the import line", forbidden)
	}
	for _, module := range graph.Modules {
		if module == "\""+dep+"\"" {
			t.Fatalf("requirement kept its quotes: %q", module)
		}
	}
}
