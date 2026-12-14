package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The E2 review (2026-12-09) asks that the encoding be applied to the received
// cursor position as well as the returned ranges: on a line where Japanese and
// supplementary-plane characters precede the identifier, a client that sends
// UTF-16 positions (the LSP default) must reach the same bytes a utf-8 client
// reaches, and every emitted range must come back as units of the negotiated
// encoding.
//
// The fixture is the realistic authored shape that puts multi-byte characters
// before an indexed identifier on the same line: a Data item table whose
// display column is declared FIRST, so every row starts with Japanese text and
// the attribute identifier follows it. 𠮷 (U+20BB0) is 4 UTF-8 bytes but 2
// UTF-16 code units, so the two encodings disagree about the column.
const multibyteDocument = `# 注文

<!-- tei: data Order in sales -->
| display | attribute | type | required |
| --- | --- | --- | --- |
| 注文𠮷の識別子 | orderId | std.identifier | yes |
| 注文明細 | lineId | std.identifier | no |
`

// multibyteWorkspace builds a throwaway Workspace whose semantic source is the
// tei.md fixture. The manifest and directory layout match the reference
// Workspace's shape, so the real loader accepts it.
func multibyteWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	semantic := filepath.Join(root, "semantic", "sales")
	if err := os.MkdirAll(semantic, 0o755); err != nil {
		t.Fatalf("mkdir the semantic dir: %v", err)
	}
	manifest := "workspace: multibyte\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(semantic, "order.tei.md"), []byte(multibyteDocument), 0o644); err != nil {
		t.Fatalf("write the source: %v", err)
	}
	return root
}

// identifierSpans reports the byte offsets of the orderId identifier inside
// the fixture. The test finds it from the source itself instead of pinning a
// hand-counted column.
func identifierSpans(t *testing.T, source string) (lineStart, identStart, identEnd int) {
	t.Helper()
	const ident = "orderId"
	// The identifier appears in the table row and nowhere else in the fixture.
	identStart = strings.Index(source, "| 注文𠮷の識別子 | "+ident)
	if identStart < 0 {
		t.Fatalf("the fixture lost its identifier row")
	}
	identStart += len("| 注文𠮷の識別子 | ")
	identEnd = identStart + len(ident)
	lineStart = strings.LastIndex(source[:identStart], "\n") + 1
	return lineStart, identStart, identEnd
}

// rowLine reports the 0-based line of the identifier row, from the source.
func rowLine(t *testing.T, source string, identStart int) int {
	t.Helper()
	return strings.Count(source[:identStart], "\n")
}

// asLSPPosition reads a position that the adapter emitted as an lspPosition
// struct (direct call) or a JSON object (serve loop).
func asLSPPosition(t *testing.T, v any) (line, character int) {
	t.Helper()
	switch p := v.(type) {
	case lspPosition:
		return p.Line, p.Character
	case map[string]any:
		l, _ := p["line"].(float64)
		c, _ := p["character"].(float64)
		return int(l), int(c)
	default:
		t.Fatalf("position is not a known shape: %T", v)
		return 0, 0
	}
}

// A utf-16 client's cursor and a utf-8 client's cursor land on the same bytes:
// the position decoding follows the negotiated encoding, not one fixed unit.
func TestNegotiatedUTF16ReachesTheSameBytesAsUTF8(t *testing.T) {
	root := multibyteWorkspace(t)
	artifact := []byte(multibyteDocument)
	lineStart, identStart, _ := identifierSpans(t, multibyteDocument)

	utf16Client := &server{workspace: root, docs: map[string]*document{}, positionEncoding: "utf-16"}
	utf8Client := &server{workspace: root, docs: map[string]*document{}, positionEncoding: "utf-8"}

	// A utf-16 client sends the column in code units over the row's prefix
	// (the Japanese display cell plus the table pipe). The line number comes
	// from the source, not a hand count.
	line := rowLine(t, multibyteDocument, identStart)
	wantUTF16 := utf16Units(artifact[lineStart:identStart])
	got16, ok := utf16Client.byteOffsetAtPosition(artifact, line, wantUTF16)
	if !ok {
		t.Fatalf("utf-16 client position rejected")
	}
	if got16 != identStart {
		t.Fatalf("utf-16 position %d units decoded to byte %d, want %d", wantUTF16, got16, identStart)
	}
	// A utf-8 client sends the column in bytes and reaches the same place.
	got8, ok := utf8Client.byteOffsetAtPosition(artifact, line, identStart-lineStart)
	if !ok {
		t.Fatalf("utf-8 client position rejected")
	}
	if got8 != identStart {
		t.Fatalf("utf-8 position decoded to byte %d, want %d", got8, identStart)
	}
}

// prepareRename must answer with a range in the negotiated encoding, and the
// range must select the identifier when applied to the same bytes: encoding
// the range with the wrong unit would make F2 rename the wrong span.
func TestPrepareRenameRangeUsesTheNegotiatedEncoding(t *testing.T) {
	root := multibyteWorkspace(t)
	rel := "semantic/sales/order.tei.md"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	artifact := []byte(multibyteDocument)
	lineStart, identStart, identEnd := identifierSpans(t, multibyteDocument)

	utf16Server := &server{workspace: root, docs: map[string]*document{}, positionEncoding: "utf-16"}
	units := utf16Units(artifact[lineStart:identStart])
	row := rowLine(t, multibyteDocument, identStart)

	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": row, "character": units + 3},
	})
	result, err := utf16Server.prepareRename(params)
	if err != nil {
		t.Fatalf("prepareRename: %v", err)
	}
	if result == nil {
		t.Fatal("prepareRename answered null for a declared attribute")
	}
	shaped, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("prepareRename answered %T", result)
	}
	rng, ok := shaped["range"].(map[string]any)
	if !ok {
		t.Fatalf("prepareRename range is not an object: %T", shaped["range"])
	}
	startLine, startChar := asLSPPosition(t, rng["start"])
	endLine, endChar := asLSPPosition(t, rng["end"])

	// Apply the emitted range to the same bytes: convert the units back and
	// check the span holds the identifier. This is the round trip the editor
	// performs before it renames.
	gotStart, ok := utf16Server.byteOffsetAtPosition(artifact, startLine, startChar)
	if !ok {
		t.Fatalf("emitted start position does not decode")
	}
	gotEnd, ok := utf16Server.byteOffsetAtPosition(artifact, endLine, endChar)
	if !ok {
		t.Fatalf("emitted end position does not decode")
	}
	got := string(artifact[gotStart:gotEnd])
	want := multibyteDocument[identStart:identEnd]
	if got != want {
		t.Fatalf("the emitted range selects %q, want %q (the identifier)", got, want)
	}
}

// The rename plan's occurrence views must be built from the same bytes the
// plan was computed from. A fresh read of the file between the two steps would
// make the emitted range point into different bytes than the plan's offsets
// mean.
func TestRenameOccurrencesUseThePlanBytes(t *testing.T) {
	root := multibyteWorkspace(t)
	rel := "semantic/sales/order.tei.md"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	artifact := []byte(multibyteDocument)
	lineStart, identStart, _ := identifierSpans(t, multibyteDocument)

	utf16Server := &server{workspace: root, docs: map[string]*document{}, positionEncoding: "utf-16"}
	units := utf16Units(artifact[lineStart:identStart])
	row := rowLine(t, multibyteDocument, identStart)

	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": row, "character": units + 3},
		"newName":      "orderedId",
	})
	result, err := utf16Server.rename(params)
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if len(shaped.Occurrences) == 0 {
		t.Fatal("the plan carries no occurrences")
	}
	for _, occurrence := range shaped.Occurrences {
		// The view's range must select the occurrence's own text when applied
		// to the source bytes: plan bytes and view bytes are one.
		if occurrence.URI != uri {
			continue
		}
		gotStart, ok := utf16Server.byteOffsetAtPosition(artifact, occurrence.Range.Start.Line, occurrence.Range.Start.Character)
		if !ok {
			t.Fatalf("occurrence start does not decode")
		}
		gotEnd, ok := utf16Server.byteOffsetAtPosition(artifact, occurrence.Range.End.Line, occurrence.Range.End.Character)
		if !ok {
			t.Fatalf("occurrence end does not decode")
		}
		if gotEnd <= gotStart {
			t.Fatalf("occurrence range is empty: %d..%d", gotStart, gotEnd)
		}
		if gotEnd > len(artifact) {
			t.Fatalf("occurrence end %d runs past the source bytes", gotEnd)
		}
		if got := string(artifact[gotStart:gotEnd]); got != occurrence.Text {
			t.Fatalf("occurrence range selects %q, want the plan's text %q", got, occurrence.Text)
		}
	}
}
