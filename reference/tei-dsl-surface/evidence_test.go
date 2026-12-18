package dslsurface

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The evidence record names the tests that back its claims. A claim whose test
// was renamed or deleted would otherwise keep reading as evidence. This test
// collects every full `Test...` name quoted in the evidence README, including
// the product CLI's tests, and requires each to exist as a test function.
//
// It is a drift check, not a re-run: it proves the name exists, and the
// recorded `--- PASS` counts prove the suite ran.
func TestEvidenceNamesReferencedTests(t *testing.T) {
	dir := filepath.Join("..", "..", "plan", "evidence", "P0_4_DSL_SURFACE_2026-12-13")
	var text strings.Builder
	for _, name := range []string{"README.md", "ACCEPTANCE_CHECKLIST.md"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text.Write(b)
		text.WriteString("\n")
	}
	names := regexp.MustCompile("`Test[A-Za-z0-9_]+`").FindAllString(text.String(), -1)
	if len(names) < 20 {
		t.Fatalf("evidence names only %d tests; the drift check is not covering the claims", len(names))
	}
	defined := map[string]bool{}
	for _, dir := range []string{".", filepath.Join("..", "..", "cmd", "tei"), filepath.Join("..", "..", "tools", "repository-plan-check")} {
		if err := collectTests(dir, defined); err != nil {
			t.Fatalf("collect tests in %s: %v", dir, err)
		}
	}
	var missing []string
	for _, quoted := range names {
		name := strings.Trim(quoted, "`")
		if !defined[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("evidence names tests that no test file defines: %v", missing)
	}
}

func collectTests(dir string, out map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil {
				continue
			}
			if strings.HasPrefix(fn.Name.Name, "Test") {
				out[fn.Name.Name] = true
			}
		}
	}
	return nil
}
