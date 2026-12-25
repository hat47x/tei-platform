package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
	"tei/tools/reference-application-binary/internal/appgen"
)

// sourceRevision names the managed Source: it is the value `tei model catalog`
// reports, it follows a declaration this generator does not read, and a file
// that is not Source leaves it alone.
func TestSourceRevisionIsTheRevisionOfTheManagedSource(t *testing.T) {
	ws := filepath.Join(t.TempDir(), "ws")
	if err := copyTree(filepath.Join(repoRoot(t), "reference", "workspace"), ws); err != nil {
		t.Fatal(err)
	}
	extract := func() *appgen.GenerationContext {
		t.Helper()
		ctx, err := appgen.ExtractModel(ws, "order_entry")
		if err != nil {
			t.Fatal(err)
		}
		return ctx
	}
	replace := func(file, from, to string) {
		t.Helper()
		path := filepath.Join(ws, filepath.FromSlash(file))
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(source), from) {
			t.Fatalf("%s no longer holds %q", file, from)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(source), from, to, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first := extract()
	catalog, err := operations.CatalogWorkspace(ws, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.SourceRevision != catalog.ModelRevision {
		t.Fatalf("source revision %s, tei model catalog reports %s", first.SourceRevision, catalog.ModelRevision)
	}
	if !strings.Contains(first.ProvenanceJSON, first.SourceRevision) {
		t.Fatalf("the provenance does not carry the source revision: %s", first.ProvenanceJSON)
	}

	if err := os.WriteFile(filepath.Join(ws, "NOTES.txt"), []byte("not Source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := extract().SourceRevision; got != first.SourceRevision {
		t.Fatalf("a file that is not Source changed the revision from %s to %s", first.SourceRevision, got)
	}

	replace("semantic/sales/order.tei", "type OrderStatus from std.code", "type OrderStatus from std.text")
	aliased := extract()
	if aliased.SourceRevision == first.SourceRevision {
		t.Fatal("the revision did not change with a type alias")
	}
	replace("applications/order-entry/queries/recent_orders.sql", "o.customer_id", "o.customer_id /* note */")
	if extract().SourceRevision == aliased.SourceRevision {
		t.Fatal("the revision did not change with the SQL file of a query")
	}
}

// The Source of an imported Workspace is not in the revision, so the generation
// stops instead of naming a Source it does not cover.
func TestGenerationRefusesImportsTheSourceRevisionCannotCover(t *testing.T) {
	root := t.TempDir()
	ws, provider := filepath.Join(root, "ws"), filepath.Join(root, "provider")
	if err := copyTree(filepath.Join(repoRoot(t), "reference", "workspace"), ws); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(provider, "tei.workspace.yaml"):  "workspace: provider\nformatVersion: 1\nsources:\n  - semantic\n",
		filepath.Join(provider, "semantic", "ext.tei"): "namespace ext\n\ntype Code from std.code\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(ws, "tei.workspace.yaml")
	source, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	withImport := strings.Replace(string(source), "  - releases\n", "  - releases\nimports:\n  - alias: ext\n    path: ../provider\n    namespace: ext\n", 1)
	if err := os.WriteFile(manifest, []byte(withImport), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Load(ws); err != nil {
		t.Fatalf("the Workspace with the import does not load: %v", err)
	}
	if _, err := appgen.ExtractModel(ws, "order_entry"); !errors.Is(err, workspace.ErrImportsNotBound) {
		t.Fatalf("want %v, got %v", workspace.ErrImportsNotBound, err)
	}
}
