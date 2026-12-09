package main

import (
	"path/filepath"
	"testing"
)

// The publishDiagnostics notification must carry the version of the open
// document the answer is about. The adapter inspects the saved Workspace, not
// the buffer, so the only honest thing it can do is echo back the version the
// client told it at didOpen/didChange; without the field a client cannot tell
// whether the answer describes its newest buffer or an older one (#3788).
//
// These expectations are written from the protocol: the params carry "version"
// as a JSON number equal to the version the client declared, and didClose
// answers with no version at all because no document is open.
func TestDiagnosticsNotificationCarriesTheDocumentVersion(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	rel := "semantic/sales/validation.tei"
	uri := workspaceFileURI(t, rel)

	s.didOpen(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 7, "text": ""},
	}))
	notes := s.didChange(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 9, "text": ""},
	}))
	if len(notes) != 1 {
		t.Fatalf("didChange notes = %d, want 1", len(notes))
	}
	params, ok := notes[0].Params.(map[string]any)
	if !ok {
		t.Fatalf("notification params are not an object: %T", notes[0].Params)
	}
	got, ok := params["version"]
	if !ok {
		t.Fatalf("publishDiagnostics carries no version: %+v", params)
	}
	if asFloat(t, got) != 9 {
		t.Fatalf("version = %v, want 9 (the version the client declared at didChange)", got)
	}
}

// The version travels with every publish, not only the first one after an
// edit: didOpen's own publish answers with the opened version.
func TestDiagnosticsNotificationCarriesTheOpenedVersion(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	uri := workspaceFileURI(t, "semantic/sales/validation.tei")

	notes := s.didOpen(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 3, "text": ""},
	}))
	if len(notes) != 1 {
		t.Fatalf("didOpen notes = %d, want 1", len(notes))
	}
	params, ok := notes[0].Params.(map[string]any)
	if !ok {
		t.Fatalf("notification params are not an object: %T", notes[0].Params)
	}
	if asFloat(t, params["version"]) != 3 {
		t.Fatalf("version = %v, want 3 (the version the client declared at didOpen)", params["version"])
	}
}

// A closed document has no version to carry: didClose removes the document, so
// a later publish (if any) must not invent one. The protocol's version field
// is the version of an open text document.
func TestDiagnosticsNotificationOmitsVersionAfterClose(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	uri := workspaceFileURI(t, "semantic/sales/validation.tei")

	s.didOpen(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 1, "text": ""},
	}))
	s.didClose(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
	}))
	// After close the server no longer knows the document. Build the
	// notification the way a later event would and check the field is absent.
	note := s.diagnosticsNotification(uri, "semantic/sales/validation.tei")
	params, ok := note.Params.(map[string]any)
	if !ok {
		t.Fatalf("notification params are not an object: %T", note.Params)
	}
	if _, present := params["version"]; present {
		t.Fatalf("publishDiagnostics carries a version after didClose: %+v", params)
	}
	if filepath.Base(uri) == "" {
		t.Fatal("the URI helper stopped working")
	}
}
