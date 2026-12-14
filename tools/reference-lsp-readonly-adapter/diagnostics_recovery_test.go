package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A load failure and a recovery must produce different publishDiagnostics
// answers for the same file, in this order:
//
//  1. the saved Workspace is loadable: the file's own findings are published
//  2. the saved Workspace cannot be loaded: one WORKSPACE_UNREADABLE Error is
//     published, and the file's findings are NOT (they were not checked)
//  3. the saved Workspace is loadable again: the file's findings come back
//
// #3788 (2026-12-03) asked for this sequence as an E0/E1 regression: a client
// that keeps a file open sees each of these three states in turn, and an empty
// array in the middle would have cleared its stale findings for what is an
// inspection failure. The earlier test (diagnostics_load_failure_test.go)
// fixes states 1 and 2 separately; this test fixes the sequence, because a
// recovery that publishes nothing, or a failure that keeps publishing the old
// findings, passes the separate tests while breaking the sequence.
func TestDiagnosticsSequenceFailureThenRecoveryRestoresFindings(t *testing.T) {
	rel := "semantic/sales/validation.tei"

	// A copy of the reference Workspace whose manifest the test moves aside and
	// back. Moving (not deleting) is what makes state 3 possible: the manifest
	// is restored, not rebuilt, so the recovery is a real recovery.
	root := filepath.Join(t.TempDir(), "ws")
	if err := os.CopyFS(root, os.DirFS(workspaceRoot(t))); err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	stashed := manifest + ".away"

	s := &server{workspace: root, docs: map[string]*document{}}
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))

	// State 1: the Workspace is loadable, so the file's own finding is
	// published. The reference Workspace carries one physical-enforcement
	// warning on this file; if it ever disappears, this test loses the
	// recovery claim and must be re-anchored.
	open := mustJSON(t, map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "text": ""}})
	notes := s.didOpen(open)
	if len(notes) != 1 {
		t.Fatalf("state 1: didOpen notes = %d, want 1", len(notes))
	}
	first := diagnosticsOf(t, notes[0])
	if len(first) == 0 {
		t.Fatalf("state 1: the loadable Workspace published no findings for %s", rel)
	}
	for _, d := range first {
		if d["code"] == "WORKSPACE_UNREADABLE" {
			t.Fatalf("state 1: a loadable Workspace was reported as unreadable: %+v", d)
		}
	}

	// State 2: the manifest is moved away, so the saved Workspace cannot be
	// loaded. The next publish must be the one unreadable-Workspace Error, and
	// must not repeat the file's findings, because they were not checked.
	if err := os.Rename(manifest, stashed); err != nil {
		t.Fatalf("stash the manifest: %v", err)
	}
	second := s.didChange(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 2, "text": ""},
	}))
	if len(second) != 1 {
		t.Fatalf("state 2: didChange notes = %d, want 1", len(second))
	}
	failed := diagnosticsOf(t, second[0])
	if len(failed) != 1 {
		t.Fatalf("state 2: a load failure published %d diagnostics, want exactly one named reason: %+v",
			len(failed), failed)
	}
	if failed[0]["code"] != "WORKSPACE_UNREADABLE" {
		t.Fatalf("state 2: code = %v, want WORKSPACE_UNREADABLE", failed[0]["code"])
	}

	// State 3: the manifest is restored, so the Workspace is loadable again.
	// The file's own findings must come back: the client cleared nothing, but
	// the answer must return to the inspected state rather than staying at the
	// failure notice.
	if err := os.Rename(stashed, manifest); err != nil {
		t.Fatalf("restore the manifest: %v", err)
	}
	third := s.didChange(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 3, "text": ""},
	}))
	if len(third) != 1 {
		t.Fatalf("state 3: didChange notes = %d, want 1", len(third))
	}
	recovered := diagnosticsOf(t, third[0])
	if len(recovered) == 0 {
		t.Fatalf("state 3: the recovered Workspace published no findings for %s", rel)
	}
	for _, d := range recovered {
		if d["code"] == "WORKSPACE_UNREADABLE" {
			t.Fatalf("state 3: a recovered Workspace is still reported as unreadable: %+v", d)
		}
	}
	// The recovered answer is the inspected one: the same findings state 1 had.
	if len(recovered) != len(first) {
		t.Fatalf("state 3: recovered %d diagnostics, state 1 had %d",
			len(recovered), len(first))
	}
}

// diagnosticsOf reads the diagnostics array out of one publishDiagnostics
// notification. The decoded element type depends on the frame path (serve loop
// versus direct call), so both are accepted here.
func diagnosticsOf(t *testing.T, note notification) []map[string]any {
	t.Helper()
	params, ok := note.Params.(map[string]any)
	if !ok {
		t.Fatalf("notification params are not an object: %T", note.Params)
	}
	raw, ok := params["diagnostics"]
	if !ok {
		t.Fatalf("notification carries no diagnostics: %+v", params)
	}
	switch list := raw.(type) {
	case []map[string]any:
		return list
	case []any:
		out := make([]map[string]any, 0, len(list))
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				t.Fatalf("diagnostic is not an object: %T", item)
			}
			out = append(out, m)
		}
		return out
	default:
		t.Fatalf("diagnostics is not an array: %T", raw)
		return nil
	}
}
