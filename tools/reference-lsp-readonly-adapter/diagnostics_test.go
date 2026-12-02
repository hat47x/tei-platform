package main

import (
	"bytes"
	"testing"
)

// TestDiagnosticsForValidationFile checks that opening semantic/sales/
// validation.tei publishes a warning with a concrete source range. The
// warning is the physical-enforcement finding the reference Workspace already
// carries; the range is line 7 (1-based), bytes 12..48.
func TestDiagnosticsForValidationFile(t *testing.T) {
	root := workspaceRoot(t)
	rel := "semantic/sales/validation.tei"
	uri := workspaceFileURI(t, rel)

	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 1, "text": "ignored"},
	})))
	in.Write(frameBytes(t, request(2, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, root); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	note := findNotification(t, frames, "textDocument/publishDiagnostics")
	if note == nil {
		t.Fatalf("no publishDiagnostics notification: %v", frames)
	}
	params := note["params"].(map[string]any)
	if params["uri"] != uri {
		t.Fatalf("diagnostics uri = %v, want %v", params["uri"], uri)
	}
	diagnostics := params["diagnostics"].([]any)
	if len(diagnostics) == 0 {
		t.Fatalf("expected at least one warning for %s", rel)
	}
	found := false
	for _, raw := range diagnostics {
		d := raw.(map[string]any)
		if d["code"] != "RULE_PHYSICAL_ENFORCEMENT_UNDECLARED" {
			continue
		}
		found = true
		if d["severity"].(float64) != 2 {
			t.Fatalf("severity = %v, want 2 (warning)", d["severity"])
		}
		r := d["range"].(map[string]any)
		line, character := asPosition(t, r["start"])
		endLine, endCharacter := asPosition(t, r["end"])
		if line != 6 || character != 11 {
			t.Fatalf("warning start = %d:%d, want 6:11 (1-based 7:12)", line, character)
		}
		if endLine != 6 || endCharacter != 47 {
			t.Fatalf("warning end = %d:%d, want 6:47 (1-based 7:48)", endLine, endCharacter)
		}
		message, _ := d["message"].(string)
		if message == "" {
			t.Fatalf("diagnostic has an empty message")
		}
	}
	if !found {
		t.Fatalf("RULE_PHYSICAL_ENFORCEMENT_UNDECLARED was not published: %v", diagnostics)
	}
}

// TestDiagnosticsCleanFilePublishesEmptyArray checks a file with no findings
// still gets a publishDiagnostics with an explicitly empty array, so a client
// can clear stale diagnostics.
func TestDiagnosticsCleanFilePublishesEmptyArray(t *testing.T) {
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
		t.Fatalf("diagnostics is nil, want an empty array")
	}
	if len(diagnostics) != 0 {
		t.Fatalf("clean file diagnostics = %v, want empty", diagnostics)
	}
}
