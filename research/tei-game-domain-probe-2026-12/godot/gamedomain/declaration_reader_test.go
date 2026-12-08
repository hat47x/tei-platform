package beargame_test

import (
	"path/filepath"
	"testing"

	"tei/internal/workspace"
)

// declaredEnumeration reads one code-typed alias's value list from the probe's
// Workspace, by loading it with the product loader. A test that compares a
// declaration with the game must read the declaration the way a reader does, not
// from a Go list that happens to agree with it.
func declaredEnumeration(t *testing.T, id string) []string {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the probe Workspace did not load: %v", err)
	}
	for _, namespace := range loaded.World.Semantics {
		for _, typ := range namespace.Types {
			if string(typ.ID) == id && len(typ.Values) > 0 {
				return append([]string(nil), typ.Values...)
			}
		}
	}
	t.Fatalf("the Workspace does not declare an enumeration %s", id)
	return nil
}
