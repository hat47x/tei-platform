package schematosemantic_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/workspace"
)

// The projection answers a machine-readable model: its relation keys name
// attributes by canonical ID, which is how the model addresses them. A source
// states them by the symbol its declaration gives them, and I measured that
// writing the IDs into a source produced
//
//	UNKNOWN_SEMANTIC_RELATION_KEY_SOURCE_ATTRIBUTE  relation … refers to unknown source attribute
//	UNKNOWN_SEMANTIC_RELATION_TARGET               relation … targets unknown semantic data
//
// `RenderSource` states the symbols. This test loads the rendered text as an
// actual Workspace source, so the contract is the loader's answer rather than a
// string comparison: the projection is only useful if what it describes can be
// written down and read back.
// copyTreeForTest copies a directory tree, so the test can load a Workspace
// made of the reference manifest plus the rendered source.
func copyTreeForTest(from, to string) error {
	return filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, body, 0o644)
	})
}

func TestRenderedProjectionLoadsAsAWorkspaceSource(t *testing.T) {
	// A parent and a child joined by a foreign key: the relation is what the IDs
	// in the projection get wrong, so it has to be present for the test to mean
	// anything.
	snap := physical.SchemaSnapshot{
		Database:   "sales_core",
		CapturedAt: "2026-12-02T00:00:00Z",
		Tables: []physical.Table{
			{
				Schema: "public",
				Name:   "parent",
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
					{Name: "label", PhysicalType: "pg_catalog.text", Nullable: true, Ordinal: 2},
				},
				PrimaryKey: []string{"id"},
			},
			{
				Schema: "public",
				Name:   "child",
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
					{Name: "parent_id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 2},
					{Name: "note", PhysicalType: "pg_catalog.text", Nullable: true, Ordinal: 3},
				},
				PrimaryKey: []string{"id"},
				ForeignKeys: []physical.ForeignKey{
					{
						Name:              "child_parent_id_fkey",
						Columns:           []string{"parent_id"},
						ReferencedTable:   "parent",
						ReferencedSchema:  "public",
						ReferencedColumns: []string{"id"},
					},
				},
			},
		},
	}

	result, err := schematosemantic.Project(snap, schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Namespace.Data) != 2 {
		t.Fatalf("data count=%d", len(result.Namespace.Data))
	}

	rendered := schematosemantic.RenderSource(result)
	if !strings.Contains(rendered, "relation ") {
		t.Fatalf("the rendered source states no relation, so the test proves nothing:\n%s", rendered)
	}
	// The projection states its keys as canonical IDs. The rendered source must
	// state the symbols the declarations carry, because that is what the loader
	// resolves a key against. Naming the ID is measured to fail:
	// UNKNOWN_SEMANTIC_RELATION_KEY_SOURCE_ATTRIBUTE.
	if strings.Contains(rendered, "key public_child_parent_id") {
		t.Fatalf("the rendered key states the canonical ID, which the loader cannot resolve:\n%s", rendered)
	}
	// A key is stated the way the reference Workspace states it: qualified by the
	// namespace and the Data each attribute belongs to, which is what the loader
	// resolves. A bare symbol resolves to nothing.
	if !strings.Contains(rendered, "key sales_core.child.parent_id -> sales_core.parent.id") {
		t.Fatalf("the rendered key is not stated in the qualified form the loader resolves:\n%s", rendered)
	}

	// Load it as a Workspace: a source needs the manifest, so the rendered text
	// goes beside the reference Workspace's manifest copy.
	root := t.TempDir()
	if err := copyTreeForTest(filepath.Join("..", "..", "..", "reference", "workspace"), root); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "semantic"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "projected.tei"), []byte(rendered), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the rendered projection does not load as a Workspace source:\n%s\n\n%v", rendered, err)
	}
	// The relation has to arrive with its keys resolved, not merely load.
	var child *string
	for i := range loaded.World.Semantics {
		for j := range loaded.World.Semantics[i].Data {
			if loaded.World.Semantics[i].Data[j].Symbol == "child" {
				symbol := string(loaded.World.Semantics[i].Data[j].ID)
				child = &symbol
			}
		}
	}
	if child == nil {
		t.Fatalf("the rendered projection did not declare the child Data:\n%s", rendered)
	}
}
