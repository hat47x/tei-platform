package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A -declarations file addresses subjects by scope/kind/id. The layout drops a
// declaration for a subject the projection does not carry — a figure cannot draw
// what it does not show — and that is the right behaviour for a file reused
// across figures. Dropping it *silently* is not: an identifier typo then appears
// only as position-missing on the subject the author meant, and the file's own
// line is never named.
//
// These tests pin the report: the CLI answers with the declared identifiers that
// matched no projected node, so the typo is visible in the answer.

func writeDeclarationsFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write the declarations file: %v", err)
	}
	return path
}

func runGraphWithDeclarations(t *testing.T, declarationsPath string) (map[string]any, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := graphCommand(&out, graphArgs{
		Workspace:        graphTestWorkspace,
		Figure:           "map",
		Layout:           "geo",
		Width:            800,
		Height:           600,
		Scope:            "default",
		DeclarationsPath: declarationsPath,
	})
	if err != nil {
		t.Fatalf("graph returned a process error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("graph did not write JSON: %v\n%s", err, out.String())
	}
	return decoded, code
}

// A declaration whose subject the projection does not carry is named in the
// answer, and the rest of the placement still happens: one bad line must not
// throw away the declarations that do address projected nodes.
func TestGraphDeclarationsNameTheOnesNoProjectedNodeCarries(t *testing.T) {
	path := writeDeclarationsFile(t, `{
  "crs": "EPSG:4326",
  "axisOrder": "lat-lon",
  "positions": [
    {"scope": "default", "kind": "application", "id": "order_entry", "x": 0, "y": 0},
    {"scope": "default", "kind": "application", "id": "orde-entry-typo", "x": 1, "y": 1}
  ]
}`)
	report, code := runGraphWithDeclarations(t, path)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0: %v", code, report)
	}
	result, _ := report["result"].(map[string]any)
	if result == nil {
		t.Fatalf("no result in the answer: %v", report)
	}
	unmatched, _ := result["declarationsUnmatched"].([]any)
	if len(unmatched) != 1 {
		t.Fatalf("declarationsUnmatched = %v, want exactly the typo", result["declarationsUnmatched"])
	}
	// The identifier is the one the author wrote in their own file.
	if unmatched[0] != "default/application/orde-entry-typo" {
		t.Fatalf("declarationsUnmatched[0] = %v, want default/application/orde-entry-typo", unmatched[0])
	}
	// The declaration that did address a projected node was still placed.
	placement, _ := result["placement"].(map[string]any)
	points, _ := placement["points"].([]any)
	if len(points) == 0 {
		t.Fatalf("the matched declaration was not placed: %v", placement)
	}
}

// A file whose every declaration addresses a projected node answers without the
// field at all, so a reader can read "absent" as "nothing was dropped".
func TestGraphDeclarationsReportNothingWhenEveryOneMatches(t *testing.T) {
	path := writeDeclarationsFile(t, `{
  "crs": "EPSG:4326",
  "axisOrder": "lat-lon",
  "positions": [
    {"scope": "default", "kind": "application", "id": "order_entry", "x": 0, "y": 0}
  ]
}`)
	report, code := runGraphWithDeclarations(t, path)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0: %v", code, report)
	}
	result, _ := report["result"].(map[string]any)
	if _, present := result["declarationsUnmatched"]; present {
		t.Fatalf("declarationsUnmatched must be absent when every declaration matches, got %v",
			result["declarationsUnmatched"])
	}
}
