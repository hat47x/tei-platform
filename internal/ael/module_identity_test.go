package ael

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDeclarationModulePinRefusesAnotherRepository closes the guard that
// removing the compiled-in module name gave up: a declaration that pins its
// module must not report on a structurally similar repository the caller
// pointed at by mistake.
func TestDeclarationModulePinRefusesAnotherRepository(t *testing.T) {
	const pinned = "example.com/customer-app"
	const other = "example.com/other-app"

	pinnedTree := writeModuleRepo(t, pinned, map[string]string{
		"svc/svc.go": "package svc\n",
	})
	otherTree := writeModuleRepo(t, other, map[string]string{
		"svc/svc.go": "package svc\n",
	})

	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "customer",
	  "module": "`+pinned+`",
	  "roots": ["."],
	  "components": [{"id": "svc", "layer": "base", "paths": ["svc"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)

	graph, err := Scan(pinnedTree, declaration)
	if err != nil {
		t.Fatalf("scan the repository the declaration pins: %v", err)
	}
	report := Check(declaration, "ael/fixture.json", "sha256:00", graph)
	if report.Module != pinned || report.Status != "clean" {
		t.Fatalf("report = module %q status %q, want the pinned module and clean", report.Module, report.Status)
	}

	if _, err := Scan(otherTree, declaration); err == nil {
		t.Fatal("a declaration pinned to one module accepted another repository; a wrong -root would be reported as that repository's result")
	} else if !strings.Contains(err.Error(), pinned) || !strings.Contains(err.Error(), other) {
		t.Fatalf("refusal does not name both modules: %v", err)
	}
}

// TestQuotedModuleLineIsComparedWithoutItsQuotes keeps the guard from refusing a
// legitimate repository: go.mod may spell the module path as a quoted string,
// and the declaration pins the path itself. Comparing the raw token would report
// a mismatch on a repository that is exactly the pinned one.
func TestQuotedModuleLineIsComparedWithoutItsQuotes(t *testing.T) {
	const module = "example.com/quoted-app"
	root := writeModuleRepo(t, module, map[string]string{
		"svc/svc.go": "package svc\n",
	})
	quoted := filepath.Join(root, "go.mod")
	if err := os.WriteFile(quoted, []byte("module \"example.com/quoted-app\"\n\ngo 1.26.0\n"), 0o644); err != nil {
		t.Fatalf("write quoted go.mod: %v", err)
	}

	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "customer",
	  "module": "`+module+`",
	  "roots": ["."],
	  "components": [{"id": "svc", "layer": "base", "paths": ["svc"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan a quoted module line against its own pin: %v", err)
	}
	if graph.Module != module {
		t.Fatalf("graph module = %q, want the unquoted %q", graph.Module, module)
	}
}

// TestDeclarationWithoutModuleStaysGeneric keeps the generality that makes the
// declaration usable on a customer repository: only an explicit pin narrows the
// check to one module.
func TestDeclarationWithoutModuleStaysGeneric(t *testing.T) {
	const module = "example.com/customer-app"
	root := writeModuleRepo(t, module, map[string]string{
		"svc/svc.go": "package svc\n",
	})
	declaration := parseDeclaration(t, `{
	  "version": "tei.ael/v0",
	  "name": "customer",
	  "roots": ["."],
	  "components": [{"id": "svc", "layer": "base", "paths": ["svc"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
	}`)
	graph, err := Scan(root, declaration)
	if err != nil {
		t.Fatalf("scan without a module pin: %v", err)
	}
	if graph.Module != module {
		t.Fatalf("graph module = %q, want the scanned go.mod's %q", graph.Module, module)
	}
}
