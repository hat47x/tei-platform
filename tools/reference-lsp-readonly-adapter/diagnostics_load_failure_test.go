package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A saved Workspace that cannot be read is an inspection failure, not a clean
// file. The adapter used to publish an empty diagnostics array in both cases,
// so the client cleared its stale findings for a file that was never inspected
// (#3788 review comment, 2026-12-03). The expectation below is written from
// that distinction, not from the implementation: a load failure publishes ONE
// Error diagnostic whose code names the unreadable Workspace, and a clean file
// keeps publishing an explicitly empty array.
//
// The URI is inside the Workspace the client opened, while the saved Workspace
// root the server reads has its manifest removed, so operations.ValidateWorkspace
// fails at the load stage before any file is inspected. That is how a load
// failure reaches this path: the client opened a file it believes is in the
// Workspace, and the saved Workspace behind it was not inspectable.
func TestDiagnosticsWorkspaceLoadFailureIsNotAnEmptyAnswer(t *testing.T) {
	rel := "semantic/sales/order.tei"

	// A copy of the reference Workspace with its manifest removed: the client
	// opens a file inside it, but the saved Workspace cannot be loaded.
	broken := filepath.Join(t.TempDir(), "broken-workspace")
	if err := copyWorkspaceWithoutManifest(t, broken); err != nil {
		t.Fatalf("prepare a broken Workspace copy: %v", err)
	}

	// The URI must resolve inside the server's root, so it points into the
	// broken copy 窶・exactly where a client of that saved Workspace would be.
	s := &server{workspace: broken, docs: map[string]*document{}}
	uri := fileURI(filepath.Join(broken, filepath.FromSlash(rel)))
	open := mustJSON(t, map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "text": ""}})
	notes := s.didOpen(open)
	if len(notes) != 1 {
		t.Fatalf("didOpen notes = %d, want 1", len(notes))
	}
	params := notes[0].Params.(map[string]any)
	diagnostics, ok := params["diagnostics"].([]map[string]any)
	if !ok {
		t.Fatalf("diagnostics is not []map[string]any: %T", params["diagnostics"])
	}
	if len(diagnostics) != 1 {
		t.Fatalf("a load failure published %d diagnostics, want exactly one named reason: %+v",
			len(diagnostics), diagnostics)
	}
	d := diagnostics[0]
	const wantCode = "WORKSPACE_UNREADABLE"
	if d["code"] != wantCode {
		t.Fatalf("code = %v, want %v", d["code"], wantCode)
	}
	if severity := asFloat(t, d["severity"]); severity != 1 {
		t.Fatalf("severity = %v, want 1 (Error): a failed inspection is not a hint", d["severity"])
	}
	// LSP requires a range; the failure has no per-file position, so the
	// expectation is the file's first position and nothing wider.
	line, character := asPosition(t, d["range"].(map[string]any)["start"])
	endLine, endCharacter := asPosition(t, d["range"].(map[string]any)["end"])
	if line != 0 || character != 0 || endLine != 0 || endCharacter != 0 {
		t.Fatalf("range = %d:%d..%d:%d, want 0:0..0:0 (the failure has no file position)",
			line, character, endLine, endCharacter)
	}
	message, _ := d["message"].(string)
	if message == "" {
		t.Fatalf("the unreadable-Workspace diagnostic carries no message")
	}
	// The message must not name this file as the problem: the failure is about
	// the saved Workspace, and the range is only an anchor.
	if !strings.Contains(message, "Workspace") {
		t.Fatalf("message does not name the unreadable Workspace: %q", message)
	}
	if _, ok := d["source"]; !ok {
		t.Fatalf("diagnostic carries no source")
	}
}

// A Workspace that loads but the file is clean keeps the explicitly empty
// array. This is the positive control for the test above: if the load-failure
// path published one diagnostic for every file, this expectation would fail
// too, and the two answers would have collapsed into one.
func TestDiagnosticsCleanFileStaysAnExplicitEmptyArray(t *testing.T) {
	root := workspaceRoot(t)
	rel := "semantic/sales/order.tei"
	uri := workspaceFileURI(t, rel)

	s := &server{workspace: root, docs: map[string]*document{}}
	open := mustJSON(t, map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "text": ""}})
	notes := s.didOpen(open)
	if len(notes) != 1 {
		t.Fatalf("didOpen notes = %d, want 1", len(notes))
	}
	params := notes[0].Params.(map[string]any)
	diagnostics, ok := params["diagnostics"].([]map[string]any)
	if !ok {
		t.Fatalf("diagnostics is not []map[string]any: %T", params["diagnostics"])
	}
	if diagnostics == nil {
		t.Fatalf("diagnostics is nil, want an explicitly empty array")
	}
	if len(diagnostics) != 0 {
		t.Fatalf("clean file diagnostics = %v, want empty", diagnostics)
	}
	for _, d := range diagnostics {
		if d["code"] == "WORKSPACE_UNREADABLE" {
			t.Fatalf("a clean file was reported as an unreadable Workspace: %+v", d)
		}
	}
}

// copyWorkspaceWithoutManifest copies the reference Workspace into dst and
// removes the manifest, so the copy has Source files but cannot be loaded. The
// copy is shallow on purpose: the load failure happens before any Source file
// is read, so one file beside the removed manifest is enough to show that the
// failure is about the Workspace, not about the file.
func copyWorkspaceWithoutManifest(t *testing.T, dst string) error {
	t.Helper()
	srcRoot := workspaceRoot(t)
	if err := os.CopyFS(dst, os.DirFS(srcRoot)); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dst, "tei.workspace.yaml"))
}

// asFloat reads a JSON number the way encoding/json decodes it into a
// map[string]any value: any numeric kind, not always float64.
func asFloat(t *testing.T, v any) int {
	t.Helper()
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		t.Fatalf("value is not a number: %T", v)
		return 0
	}
}
