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

// The generator reads fixed folders whatever sources lists. A file it would read
// from outside the Source stops the generation; one it does not read does not.
func TestGenerationRefusesAFileTheSourceRevisionDoesNotCover(t *testing.T) {
	const query = "SELECT id FROM orders;\n"
	for _, tc := range []struct {
		name          string
		files         map[string]string
		link, sources string
		want          []string
	}{
		{name: "a query folder that sources lists", files: map[string]string{"queries/extra.sql": query}, sources: "queries"},
		{name: "files the generator does not read", files: map[string]string{"queries/NOTES.txt": "x", "drafts/extra.sql": query}},
		{name: "a link in a folder that sources lists", files: map[string]string{"drafts/extra.sql": query, "queries/keep.sql": query}, link: "queries/extra.sql", sources: "queries"},
		{name: "a query folder that sources does not list", files: map[string]string{"queries/extra.sql": query, "queries/old/more.SQL": query}, want: []string{"queries/extra.sql", "queries/old/more.SQL"}},
		{name: "a link to a file outside the Source", files: map[string]string{"drafts/extra.sql": query, "queries/NOTES.txt": "x"}, link: "queries/extra.sql", want: []string{"queries/extra.sql"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := filepath.Join(t.TempDir(), "ws")
			if err := copyTree(filepath.Join(repoRoot(t), "reference", "workspace"), ws); err != nil {
				t.Fatal(err)
			}
			for file, text := range tc.files {
				path := filepath.Join(ws, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.link != "" {
				if err := os.Symlink(filepath.Join("..", "drafts", "extra.sql"), filepath.Join(ws, filepath.FromSlash(tc.link))); err != nil {
					t.Skipf("no symbolic links here: %v", err)
				}
			}
			if tc.sources != "" {
				listInSources(t, ws, tc.sources)
			}
			_, err := appgen.ExtractModel(ws, "order_entry")
			if len(tc.want) == 0 && err != nil || len(tc.want) != 0 && err == nil {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			for _, file := range tc.want {
				if !strings.Contains(err.Error(), file) {
					t.Fatalf("the refusal does not name %s: %v", file, err)
				}
			}
		})
	}

	// The other folders, and before the check of the versions, whose advice does
	// not fit a folder that is not in the Source.
	ws := filepath.Join(t.TempDir(), "ws")
	if err := copyTree(filepath.Join(repoRoot(t), "reference", "workspace"), ws); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(ws, "tei.workspace.yaml")
	if err := os.WriteFile(manifest, []byte("workspace: empty\nformatVersion: 1\nsources:\n  - releases\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(ws, "releases")); err != nil {
		t.Fatal(err)
	}
	_, err := appgen.ExtractModel(ws, "order_entry")
	for _, file := range []string{"semantic/sales/order.tei", "applications/order-entry/application.tei", "databases/sales-core/database.tei"} {
		if err == nil || !strings.Contains(err.Error(), file) {
			t.Fatalf("the refusal does not name %s: %v", file, err)
		}
	}
}

func listInSources(t *testing.T, ws, folder string) {
	t.Helper()
	manifest := filepath.Join(ws, "tei.workspace.yaml")
	source, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(strings.Replace(string(source), "  - releases\n", "  - releases\n  - "+folder+"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
