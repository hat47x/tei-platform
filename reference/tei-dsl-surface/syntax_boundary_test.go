package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The product's syntax reference (#4169) is generated from the parser's own
// topLevelDeclarations table. The DSL surface's distinctive heads are not in
// that table: the surface is a candidate generator with its own reader, not a
// second product grammar, and the generated reference does not describe it.
// The shared words (namespace/type/data) are the product's; the surface only
// spells them in its own indentation form.
func TestDSLHeadsAreNotProductTopLevelDeclarations(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "syntax", "parser.go"))
	if err != nil {
		t.Fatalf("read parser: %v", err)
	}
	source := string(b)
	start := strings.Index(source, "var topLevelDeclarations = []topLevelDeclaration{")
	if start < 0 {
		t.Fatalf("parser has no topLevelDeclarations table")
	}
	end := strings.Index(source[start:], "\n}")
	if end < 0 {
		t.Fatalf("table has no closing brace")
	}
	table := source[start : start+end]
	for _, head := range []string{"macro", "map", "implement"} {
		if strings.Contains(table, `{"`+head+`",`) {
			t.Fatalf("DSL head %q became a product top-level declaration without the D2 decision", head)
		}
	}
	for _, word := range []string{"namespace", "type", "data"} {
		if !strings.Contains(table, `{"`+word+`",`) {
			t.Fatalf("shared product word %q left the declaration table", word)
		}
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "syntax-reference.md"))
	if err != nil {
		t.Fatalf("read generated reference: %v", err)
	}
	for _, head := range []string{"macro", "map", "implement"} {
		if strings.Contains(string(doc), "| `"+head+"` |") {
			t.Fatalf("generated syntax reference lists DSL head %q", head)
		}
	}
}

// The product loader does not read .dsl sources (D2): a workspace whose only
// definition file is .dsl declares no namespace to the product. The surface's
// LoadWorkspace view therefore cannot make a .dsl file a product Source, and
// the Studio self-build loop (#4583) has no .dsl input either.
func TestProductLoaderDoesNotReadDSLFiles(t *testing.T) {
	temp := t.TempDir()
	manifest := "workspace: p04_dsl_boundary\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dsl := "namespace sales\ndata Order\n  attribute order_id std.identifier\n"
	if err := os.WriteFile(filepath.Join(dir, "definitions.dsl"), []byte(dsl), 0o644); err != nil {
		t.Fatalf("dsl: %v", err)
	}
	if _, err := LoadWorkspace(temp, "sales"); err == nil {
		t.Fatalf("the product loader read a .dsl source without the D2 decision")
	}
}
