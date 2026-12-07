package schematosemantic_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/schematosemantic"
	"tei/internal/workspace"
)

// TestRenderedProjectionLoadsWhenTheProviderReportsNoReferencedSchema is the
// same contract as TestRenderedProjectionLoadsAsAWorkspaceSource, for the
// shape a provider that reports no referenced schema produces.
//
// SQLite's catalog reader states an empty ReferencedSchema, so the foreign key
// names the table only. The projection resolved the target's Data name from the
// snapshot but named the key's target attribute from the raw fields, so the
// rendered source stated an attribute no Data carries and `workspace.Load`
// refused it with UNKNOWN_SEMANTIC_RELATION_KEY_TARGET_ATTRIBUTE. I measured
// that on a real SQLite catalog, through `tei db-introspect -semantic-source`.
//
// The contract is the loader's answer, not a string comparison: a model built
// from an existing database is only useful if it can be written down and read
// back.
func TestRenderedProjectionLoadsWhenTheProviderReportsNoReferencedSchema(t *testing.T) {
	result, err := schematosemantic.Project(sqliteShapedForeignKeySnapshot(), schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	rendered := schematosemantic.RenderSource(result)
	if !strings.Contains(rendered, "relation ") {
		t.Fatalf("the rendered source states no relation, so the test proves nothing:\n%s", rendered)
	}
	// The key states the symbols, qualified the way the loader resolves them.
	if !strings.Contains(rendered, "key legacy.child.parent_id -> legacy.parent.id") {
		t.Fatalf("the rendered key is not stated in the qualified form the loader resolves:\n%s", rendered)
	}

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
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("the rendered projection does not load as a Workspace source:\n%s\n\n%v", rendered, err)
	}
}
