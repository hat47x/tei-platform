package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

const featureIndexManifest = "workspace: feature_index_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

const featureIndexOrderDocument = `# 注文

<!-- tei: data Order in sales -->
| attribute | type |
| --- | --- |
| id | std.text |
`

func writeFeatureIndexWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{"tei.workspace.yaml": featureIndexManifest}
	for name, content := range files {
		all[name] = content
	}
	for name, content := range all {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLoadReadsAFeatureIndexBesideItsDocuments(t *testing.T) {
	root := writeFeatureIndexWorkspace(t, map[string]string{
		"semantic/sales/index.tei.md": "# 販売\n\n" +
			"<!-- tei: feature sales -->\n" +
			"| item | value |\n" +
			"| --- | --- |\n" +
			"| title | 販売 |\n" +
			"| summary | 受注の意味と規則。 |\n" +
			"| entry | order.tei.md |\n" +
			"| requires | customer.customer |\n",
		"semantic/sales/order.tei.md": featureIndexOrderDocument,
	})
	result, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(result.FeatureIndexes) != 1 {
		t.Fatalf("feature indexes=%d, want 1", len(result.FeatureIndexes))
	}
	index := result.FeatureIndexes[0]
	if index.ID != "sales" || index.Title != "販売" || index.Summary != "受注の意味と規則。" {
		t.Fatalf("index=%+v", index)
	}
	if index.File != "semantic/sales/index.tei.md" || index.Dir != "semantic/sales" {
		t.Fatalf("file=%q dir=%q", index.File, index.Dir)
	}
	if len(index.Entries) != 1 || index.Entries[0].Path != "order.tei.md" {
		t.Fatalf("entries=%+v", index.Entries)
	}
	if len(index.Requires) != 1 || index.Requires[0].ID != "customer.customer" {
		t.Fatalf("requires=%+v", index.Requires)
	}
	// The index is a declaration the loader read, so the authoring observation
	// counts it; it still adds no World element.
	found := false
	for _, source := range result.AuthoringSources {
		if source.Path == "semantic/sales/index.tei.md" {
			found = true
			if source.Definitions != 1 {
				t.Fatalf("index definitions=%d, want 1 declaration", source.Definitions)
			}
		}
	}
	if !found {
		t.Fatalf("index not recorded in AuthoringSources: %+v", result.AuthoringSources)
	}
	data := 0
	for _, namespace := range result.World.Semantics {
		data += len(namespace.Data)
	}
	if data != 1 {
		t.Fatalf("the index changed the World: %d Data declarations", data)
	}
}

func TestFeatureIndexSummaryChangesSourceRevisionButNotWorld(t *testing.T) {
	const path = "semantic/sales/index.tei.md"
	const index = "# Sales\n\n<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n| title | Sales |\n| summary | Order guide. |\n| entry | order.tei.md |\n"
	root := writeFeatureIndexWorkspace(t, map[string]string{
		path:                          index,
		"semantic/sales/order.tei.md": featureIndexOrderDocument,
	})
	observe := func(summary string) (Result, string) {
		t.Helper()
		loaded, err := Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded.FeatureIndexes) != 1 || loaded.FeatureIndexes[0].Summary != summary {
			t.Fatalf("feature indexes=%+v, want summary %q", loaded.FeatureIndexes, summary)
		}
		sources, err := BuildSourceIndexFromLoad(root, loaded)
		if err != nil {
			t.Fatal(err)
		}
		return loaded, sourceindex.ModelRevision(sources)
	}
	before, beforeRevision := observe("Order guide.")
	edited := strings.Replace(index, "Order guide.", "Guide to order declarations.", 1)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	after, afterRevision := observe("Guide to order declarations.")
	if !reflect.DeepEqual(before.World, after.World) {
		t.Fatal("changing only the navigation summary changed the loaded World")
	}
	if beforeRevision == afterRevision {
		t.Fatalf("managed Source revision stayed %q after an index edit", beforeRevision)
	}
}

func TestLoadRefusesAFeatureMarkOutsideIndexTEIMD(t *testing.T) {
	root := writeFeatureIndexWorkspace(t, map[string]string{
		"semantic/sales/notes.tei.md": "# メモ\n\n" +
			"<!-- tei: feature sales -->\n" +
			"| item | value |\n" +
			"| --- | --- |\n" +
			"| title | 販売 |\n" +
			"| summary | 説明。 |\n",
	})
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "feature index must be a file named index.tei.md") {
		t.Fatalf("error=%v", err)
	}
}

func TestLoadRefusesTwoFeatureIndexesInOneDocument(t *testing.T) {
	root := writeFeatureIndexWorkspace(t, map[string]string{
		"semantic/sales/index.tei.md": "# 販売\n\n" +
			"<!-- tei: feature sales -->\n" +
			"| item | value |\n" +
			"| --- | --- |\n" +
			"| title | 販売 |\n" +
			"| summary | 説明。 |\n\n" +
			"<!-- tei: feature other -->\n" +
			"| item | value |\n" +
			"| --- | --- |\n" +
			"| title | その他 |\n" +
			"| summary | 説明。 |\n",
	})
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "more than one feature index") {
		t.Fatalf("error=%v", err)
	}
}
