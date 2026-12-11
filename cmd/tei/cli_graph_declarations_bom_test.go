package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A declarations file is authored by a person with an editor, and the editors
// people use on Windows write a UTF-8 BOM in front of the file (`Out-File
// -Encoding utf8` does it by default). RFC 8259 lets a parser ignore a BOM at the
// start, and the repository's own lexer already ignores one, so this reader does
// too. Refusing it would report a parse error about a document the author sees
// nothing wrong with.
//
// Only the leading BOM is ignored: a BOM anywhere else still means the bytes are
// not the single UTF-8 document the caller believes they wrote.

const declarationsBody = `{
  "crs": "EPSG:4326",
  "axisOrder": "lat-lon",
  "positions": [
    {"scope": "default", "kind": "application", "id": "order_entry", "x": 1, "y": 2}
  ]
}`

func writeDeclarations(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write the declarations file: %v", err)
	}
	return path
}

func TestGraphDeclarationsReadAUTF8BOM(t *testing.T) {
	plain, err := readGraphDeclarations(writeDeclarations(t, []byte(declarationsBody)))
	if err != nil {
		t.Fatalf("read the plain file: %v", err)
	}
	withBOM, err := readGraphDeclarations(writeDeclarations(t, append([]byte("\xef\xbb\xbf"), []byte(declarationsBody)...)))
	if err != nil {
		t.Fatalf("a leading UTF-8 BOM must be ignored, not refused: %v", err)
	}
	// The BOM must change nothing: same declared content, same parse result.
	plainJSON, err := json.Marshal(plain)
	if err != nil {
		t.Fatalf("marshal the plain declarations: %v", err)
	}
	bomJSON, err := json.Marshal(withBOM)
	if err != nil {
		t.Fatalf("marshal the BOM declarations: %v", err)
	}
	if !bytes.Equal(plainJSON, bomJSON) {
		t.Fatalf("a BOM changed the parsed declarations:\nplain: %s\nbom:   %s", plainJSON, bomJSON)
	}
	if withBOM.CRS != "EPSG:4326" || withBOM.AxisOrder != "lat-lon" || len(withBOM.Positions) != 1 {
		t.Fatalf("the BOM file parsed to %+v", withBOM)
	}
}

// A BOM after anything else is not a leading marker: the file is not the single
// UTF-8 document the author believes, so it stays a refusal.
func TestGraphDeclarationsRefuseABOMThatIsNotLeading(t *testing.T) {
	// A newline first, then a BOM in front of the first member.
	content := "\n\xef\xbb\xbf" + declarationsBody
	if _, err := readGraphDeclarations(writeDeclarations(t, []byte(content))); err == nil {
		t.Fatal("a BOM that does not lead the file must be refused, not silently dropped")
	}
}

// The CLI path must be the one that benefits: a caller naming a BOM file through
// -declarations gets the same placement as one naming a plain file.
func TestGraphCommandAcceptsBOMDeclarations(t *testing.T) {
	plainPath := writeDeclarations(t, []byte(declarationsBody))
	bomPath := writeDeclarations(t, append([]byte("\xef\xbb\xbf"), []byte(declarationsBody)...))
	run := func(path string) (string, int) {
		var out bytes.Buffer
		code, err := graphCommand(&out, graphArgs{
			Workspace:        graphTestWorkspace,
			Figure:           "map",
			Layout:           "geo",
			Width:            800,
			Height:           600,
			Scope:            "default",
			DeclarationsPath: path,
		})
		if err != nil {
			t.Fatalf("graph returned a process error: %v", err)
		}
		return out.String(), code
	}
	plainText, plainCode := run(plainPath)
	bomText, bomCode := run(bomPath)
	if plainCode != 0 || bomCode != 0 {
		t.Fatalf("exit codes plain=%d bom=%d, want 0 for both:\nplain: %s\nbom:   %s",
			plainCode, bomCode, plainText, bomText)
	}
	if plainText != bomText {
		t.Fatalf("the BOM file produced a different answer:\nplain: %s\nbom:   %s", plainText, bomText)
	}
}
