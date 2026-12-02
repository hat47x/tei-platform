package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// frameBytes encodes one JSON value as a Content-Length framed LSP message.
func frameBytes(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "Content-Length: %d\r\n\r\n", len(raw))
	buf.Write(raw)
	return buf.Bytes()
}

// request is a convenience for building a JSON-RPC request frame.
func request(id int, method string, params any) map[string]any {
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		m["params"] = params
	}
	return m
}

// notify is a convenience for building a JSON-RPC notification frame.
func notify(method string, params any) map[string]any {
	m := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		m["params"] = params
	}
	return m
}

// readFrames decodes every Content-Length framed JSON value from data in order.
func readFrames(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	reader := bufio.NewReader(bytes.NewReader(data))
	var frames []map[string]any
	for {
		body, oversized, err := readMessage(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("readFrame: %v", err)
		}
		if oversized {
			t.Fatalf("unexpected oversized frame")
		}
		var value map[string]any
		if err := json.Unmarshal(body, &value); err != nil {
			t.Fatalf("decode frame body %q: %v", body, err)
		}
		frames = append(frames, value)
	}
	return frames
}

// workspaceRoot resolves the repository reference Workspace used by the
// integration tests. The test binary runs in the tool's own directory.
func workspaceRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatalf("resolve workspace: %v", err)
	}
	return abs
}

// fileURI builds a file:// URI from an absolute path. It is written here
// independently of the adapter's pathToURI so the tests exercise the adapter's
// own URI parsing instead of reusing its encoder.
func fileURI(abs string) string {
	p := filepath.ToSlash(abs)
	// Percent-encode only spaces so a path with a space still parses; URL
	// parsing decodes it back. Other characters are left as-is.
	p = strings.ReplaceAll(p, " ", "%20")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

// outsideWorkspaceURI builds a file URI for a path that is outside the fixed
// Workspace on every platform.
//
// It used to be the literal "D:/somewhere/else/other.tei". On Windows that is an
// absolute path outside the Workspace, so the tests passed; on Linux the same
// text is a relative path, so the adapter resolved it inside the process
// directory and accepted it. The CI (Linux) failed while the local run (Windows)
// passed. Building the URI from a temporary directory outside the Workspace keeps
// the meaning the same on both platforms.
func outsideWorkspaceURI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir() // a directory outside the Workspace
	return fileURI(filepath.Join(dir, "other.tei"))
}

// jsonMarshal is a thin wrapper so tests can marshal without importing
// encoding/json in every file.
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// itoa formats a non-negative int as its decimal string. It is shared by the
// framing and integration tests.
func itoa(n int) string {
	return strconv.Itoa(n)
}

// asPosition reads a {line, character} object decoded by encoding/json (which
// yields map[string]any, not the typed struct).
func asPosition(t *testing.T, v any) (line, character int) {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("position is not an object: %T", v)
	}
	l, _ := m["line"].(float64)
	c, _ := m["character"].(float64)
	return int(l), int(c)
}

// workspaceFileURI builds the file:// URI of a Workspace-relative path.
func workspaceFileURI(t *testing.T, rel string) string {
	t.Helper()
	return fileURI(filepath.Join(workspaceRoot(t), filepath.FromSlash(rel)))
}

// findNotification returns the first notification with the given method.
func findNotification(t *testing.T, frames []map[string]any, method string) map[string]any {
	t.Helper()
	for _, frame := range frames {
		if frame["method"] == method {
			return frame
		}
	}
	return nil
}

// findResponse returns the response whose id equals id.
func findResponse(t *testing.T, frames []map[string]any, id float64) map[string]any {
	t.Helper()
	for _, frame := range frames {
		if got, ok := frame["id"].(float64); ok && got == id {
			return frame
		}
	}
	return nil
}

// sourceRange builds a sourceindex.Range from 1-based line/column endpoints. It
// exists so position tests do not depend on the adapter's own offset helpers.
func sourceRange(startLine, startColumn, endLine, endColumn int) sourceindex.Range {
	return sourceindex.Range{
		Start: sourceindex.Position{Line: startLine, Column: startColumn},
		End:   sourceindex.Position{Line: endLine, Column: endColumn},
	}
}
