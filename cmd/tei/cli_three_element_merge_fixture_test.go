package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// mergeResponsePath writes one conflicted merge response and returns its path.
// The okScope and advertised-version expectations run review-aggregate against
// it, so the fixture is shared rather than repeated.
func mergeResponsePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	envelope := map[string]any{
		"schemaVersion": "tei.cli.three-element.merge/v0",
		"ok":            true,
		"okScope":       threeelement.OKScopeMergeProposedOnly,
		"result": threeelement.MergeResult{
			SchemaVersion: "tei.three-element.merge/v0",
			Status:        threeelement.MergeStatusConflicted,
			Conflicts: []threeelement.MergeConflict{{
				Category: threeelement.DiffCategoryData,
				ID:       "order",
				Kind:     threeelement.MergeConflictModifyModify,
			}},
		},
	}
	raw, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		t.Fatalf("marshal merge fixture: %v", err)
	}
	path := filepath.Join(dir, "merge.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write merge fixture: %v", err)
	}
	return path
}
