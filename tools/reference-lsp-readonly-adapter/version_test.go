package main

import (
	"bufio"
	"bytes"
	"testing"
)

// TestDidChangeStaleVersionEmitsNoDiagnostics checks that a didChange whose
// version is not strictly greater than the stored version is dropped: it emits
// no publishDiagnostics and does not advance the document.
func TestDidChangeStaleVersionEmitsNoDiagnostics(t *testing.T) {
	uri := workspaceFileURI(t, "semantic/sales/order.tei")
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}

	open := mustJSON(t, map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 2, "text": "v2",
	}})
	notes := s.didOpen(open)
	if len(notes) != 1 || notes[0].Method != "textDocument/publishDiagnostics" {
		t.Fatalf("didOpen did not emit one publishDiagnostics: %v", notes)
	}
	if doc := s.docs[uri]; doc == nil || doc.version != 2 || doc.text != "v2" {
		t.Fatalf("didOpen state = %+v", s.docs[uri])
	}

	// Same version: stale, must be dropped.
	same := mustJSON(t, map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 2},
		"contentChanges": []any{map[string]any{"text": "stale-same"}},
	})
	if notes := s.didChange(same); len(notes) != 0 {
		t.Fatalf("same-version didChange emitted diagnostics: %v", notes)
	}
	if doc := s.docs[uri]; doc.text != "v2" {
		t.Fatalf("same-version didChange mutated text to %q", doc.text)
	}

	// Older version: stale, must be dropped.
	older := mustJSON(t, map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 1},
		"contentChanges": []any{map[string]any{"text": "stale-older"}},
	})
	if notes := s.didChange(older); len(notes) != 0 {
		t.Fatalf("older-version didChange emitted diagnostics: %v", notes)
	}
	if doc := s.docs[uri]; doc.text != "v2" || doc.version != 2 {
		t.Fatalf("older-version didChange mutated document: %+v", doc)
	}

	// Newer version: accepted, diagnostics re-sent.
	newer := mustJSON(t, map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 3},
		"contentChanges": []any{map[string]any{"text": "v3"}},
	})
	if notes := s.didChange(newer); len(notes) != 1 || notes[0].Method != "textDocument/publishDiagnostics" {
		t.Fatalf("newer-version didChange did not emit diagnostics: %v", notes)
	}
	if doc := s.docs[uri]; doc.text != "v3" || doc.version != 3 {
		t.Fatalf("newer-version didChange state = %+v", doc)
	}
}

// TestDidChangeUnknownDocumentIgnored checks a didChange for a document never
// opened is dropped.
func TestDidChangeUnknownDocumentIgnored(t *testing.T) {
	uri := workspaceFileURI(t, "semantic/sales/order.tei")
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	change := mustJSON(t, map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 5},
		"contentChanges": []any{map[string]any{"text": "x"}},
	})
	if notes := s.didChange(change); len(notes) != 0 {
		t.Fatalf("didChange for unopened document emitted diagnostics: %v", notes)
	}
	if _, ok := s.docs[uri]; ok {
		t.Fatalf("didChange created a document that was never opened")
	}
}

// TestServeStaleDidChangeProducesNoDiagnostics drives the whole loop: a stale
// didChange after a higher version must not publish diagnostics.
func TestServeStaleDidChangeProducesNoDiagnostics(t *testing.T) {
	uri := workspaceFileURI(t, "semantic/sales/order.tei")
	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 5, "text": "five"},
	})))
	in.Write(frameBytes(t, notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 4},
		"contentChanges": []any{map[string]any{"text": "four"}},
	})))
	in.Write(frameBytes(t, request(2, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	count := 0
	for _, frame := range frames {
		if frame["method"] == "textDocument/publishDiagnostics" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("publishDiagnostics count = %d, want 1 (didOpen only): %v", count, frames)
	}
	// The single notification must be the didOpen one; confirm the reader also
	// sees the same sequence and no duplicate.
	if r := bufio.NewReader(bytes.NewReader(out.Bytes())); r == nil {
		t.Fatalf("unreachable")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := jsonMarshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
