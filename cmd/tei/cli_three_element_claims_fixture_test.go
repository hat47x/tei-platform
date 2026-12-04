package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// claimScopePath writes one declared edit scope and returns its path. The
// okScope and advertised-version expectations run `claims` against it, so the
// fixture is shared rather than repeated.
func claimScopePath(t *testing.T) string {
	t.Helper()
	scope := threeelement.EditScope{
		Actor: "claim-fixture-actor",
		Role:  "implementer",
		Claims: []threeelement.Claim{{
			Category: threeelement.DiffCategoryData,
			ID:       "order",
			Change:   threeelement.DiffKindChanged,
		}},
	}
	raw, err := json.MarshalIndent(scope, "", "  ")
	if err != nil {
		t.Fatalf("marshal claim scope fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "scope.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write claim scope fixture: %v", err)
	}
	return path
}
