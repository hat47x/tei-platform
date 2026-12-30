package main

import (
	"bytes"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// TestInitializeDeclaration checks the initialize result declares the position
// encoding the negotiation picked. LSP 3.17: the client lists the encodings it
// supports (capabilities.general.positionEncodings), and the server answers
// with the one it picked. The adapter supports utf-8 and the default utf-16.
func TestInitializeDeclaration(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}

	// A client that offers utf-8 gets utf-8.
	result := s.initializeResult(mustJSON(t, map[string]any{
		"capabilities": map[string]any{
			"general": map[string]any{
				"positionEncodings": []string{"utf-16", "utf-8"},
			},
		},
	}))
	if result["positionEncoding"] != "utf-8" {
		t.Fatalf("positionEncoding = %v, want utf-8 (the client offered utf-8)", result["positionEncoding"])
	}
	caps, ok := result["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities is not an object: %T", result["capabilities"])
	}
	if caps["positionEncodingProvider"] != true {
		t.Fatalf("capabilities.positionEncodingProvider = %v, want true", caps["positionEncodingProvider"])
	}

	// A client that stays silent gets the LSP default utf-16, not the server's
	// own preference: answering utf-8 to a client that never agreed would
	// misalign every position after a multi-byte character.
	result = s.initializeResult(mustJSON(t, map[string]any{}))
	if result["positionEncoding"] != "utf-16" {
		t.Fatalf("positionEncoding = %v, want utf-16 (the client listed nothing)", result["positionEncoding"])
	}
	if s.positionEncoding != "utf-16" {
		t.Fatalf("server negotiated %q, want utf-16", s.positionEncoding)
	}

	// A client that lists only utf-16 keeps utf-16.
	result = s.initializeResult(mustJSON(t, map[string]any{
		"capabilities": map[string]any{
			"general": map[string]any{
				"positionEncodings": []string{"utf-16"},
			},
		},
	}))
	if result["positionEncoding"] != "utf-16" {
		t.Fatalf("positionEncoding = %v, want utf-16 (the client offered only utf-16)", result["positionEncoding"])
	}
}

// TestIntegrationOrderFile drives initialize -> didOpen -> definition ->
// references -> documentSymbol against the real reference Workspace. The
// expected values are produced by calling workspace.Load and
// workspace.BuildSourceIndex directly (independent of the adapter) and then
// shaping them to the LSP answers the adapter must return.
func TestIntegrationOrderFile(t *testing.T) {
	root := workspaceRoot(t)
	rel := "semantic/sales/order.tei"
	uri := workspaceFileURI(t, rel)

	// Independent expected value: a fresh Load + BuildSourceIndex.
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("workspace.Load: %v", err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("workspace.BuildSourceIndex: %v", err)
	}

	var in bytes.Buffer
	// The client offers utf-8, so the session negotiates utf-8 and the byte
	// positions below are the encoding's units.
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{
		"capabilities": map[string]any{
			"general": map[string]any{
				"positionEncodings": []string{"utf-16", "utf-8"},
			},
		},
	})))
	in.Write(frameBytes(t, notify("initialized", map[string]any{})))
	in.Write(frameBytes(t, notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 1, "text": "placeholder"},
	})))
	// The definition of sales.order: its identifier starts on line 7, "data Order".
	in.Write(frameBytes(t, request(2, "textDocument/definition", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 6, "character": 6},
	})))
	// All occurrences of sales.order from the same position.
	in.Write(frameBytes(t, request(3, "textDocument/references", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 6, "character": 6},
		"context":      map[string]any{"includeDeclaration": true},
	})))
	in.Write(frameBytes(t, request(4, "textDocument/documentSymbol", map[string]any{
		"textDocument": map[string]any{"uri": uri},
	})))
	in.Write(frameBytes(t, request(5, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, root); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())

	// initialize advertises the exact capabilities, plus the LSP 3.17
	// utf-8 position encoding declaration.
	init := findResponse(t, frames, 1)
	initResult := init["result"].(map[string]any)
	caps := initResult["capabilities"].(map[string]any)
	if caps["textDocumentSync"].(float64) != 1 {
		t.Fatalf("textDocumentSync = %v, want 1", caps["textDocumentSync"])
	}
	for _, name := range []string{"definitionProvider", "referencesProvider", "documentSymbolProvider", "hoverProvider"} {
		if caps[name] != true {
			t.Fatalf("%s = %v, want true", name, caps[name])
		}
	}
	if caps["positionEncodingProvider"] != true {
		t.Fatalf("capabilities.positionEncodingProvider = %v, want true", caps["positionEncodingProvider"])
	}
	if initResult["positionEncoding"] != "utf-8" {
		t.Fatalf("positionEncoding = %v, want utf-8", initResult["positionEncoding"])
	}

	// definition: the declaration of sales.order.
	definition := findResponse(t, frames, 2)
	definitionLocations := definition["result"].([]any)
	wantDefinitions := locationsForSubject(t, index, sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, true)
	if !sameLocations(t, definitionLocations, wantDefinitions) {
		t.Fatalf("definition = %v, want %v", definitionLocations, wantDefinitions)
	}
	if len(definitionLocations) == 0 {
		t.Fatalf("definition returned no location")
	}
	defRange := definitionLocations[0].(map[string]any)["range"].(map[string]any)
	defLine, defChar := asPosition(t, defRange["start"])
	if defLine != 6 || defChar != 5 {
		t.Fatalf("definition start = %d:%d, want line 6 char 5 (data Order identifier)", defLine, defChar)
	}
	// The returned URI must round-trip back to the same Workspace file.
	if got := definitionLocations[0].(map[string]any)["uri"].(string); got != uri {
		t.Fatalf("definition uri = %q, want %q", got, uri)
	}

	// references: every occurrence of sales.order (declaration included).
	references := findResponse(t, frames, 3)
	referenceLocations := references["result"].([]any)
	wantReferences := locationsForSubject(t, index, sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, false)
	if !sameLocations(t, referenceLocations, wantReferences) {
		t.Fatalf("references = %v, want %v", referenceLocations, wantReferences)
	}
	if len(referenceLocations) == 0 {
		t.Fatalf("references returned no location")
	}

	// documentSymbol: one symbol per Subject in the file, ordered by range.
	symbols := findResponse(t, frames, 4)["result"].([]any)
	wantSymbols := symbolsForFile(index, rel)
	if len(symbols) != len(wantSymbols) {
		t.Fatalf("documentSymbol count = %d, want %d", len(symbols), len(wantSymbols))
	}
	for i, symbol := range symbols {
		got := symbol.(map[string]any)
		if got["name"] != wantSymbols[i].name {
			t.Fatalf("symbol[%d].name = %v, want %v", i, got["name"], wantSymbols[i].name)
		}
		r := got["range"].(map[string]any)
		line, character := asPosition(t, r["start"])
		if line != wantSymbols[i].line || character != wantSymbols[i].character {
			t.Fatalf("symbol[%d] %s start = %d:%d, want %d:%d", i, got["name"], line, character, wantSymbols[i].line, wantSymbols[i].character)
		}
	}
}

// TestIntegrationOrderFileHover checks hover returns a markdown JSON code block
// for a subject that InspectSubject resolves.
func TestIntegrationOrderFileHover(t *testing.T) {
	root := workspaceRoot(t)
	rel := "semantic/sales/order.tei"
	uri := workspaceFileURI(t, rel)

	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "version": 1, "text": ""},
	})))
	in.Write(frameBytes(t, request(2, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 6, "character": 6},
	})))
	// A position that names no subject returns null, not an error.
	in.Write(frameBytes(t, request(3, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 0, "character": 0},
	})))
	in.Write(frameBytes(t, request(4, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, root); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())

	hover := findResponse(t, frames, 2)
	result, ok := hover["result"].(map[string]any)
	if !ok {
		t.Fatalf("hover result = %v, want an object", hover["result"])
	}
	contents := result["contents"].(map[string]any)
	if contents["kind"] != "markdown" {
		t.Fatalf("hover kind = %v, want markdown", contents["kind"])
	}
	value := contents["value"].(string)
	if !bytes.Contains([]byte(value), []byte("```json")) {
		t.Fatalf("hover value is not a json code block: %q", value)
	}
	if !bytes.Contains([]byte(value), []byte("semantic-data")) && !bytes.Contains([]byte(value), []byte("sales.order")) {
		t.Fatalf("hover value does not mention the subject: %q", value)
	}

	empty := findResponse(t, frames, 3)
	if empty == nil {
		t.Fatalf("no response to the empty-position hover")
	}
	if _, hasError := empty["error"]; hasError {
		t.Fatalf("empty-position hover returned an error: %v", empty["error"])
	}
	if result, present := empty["result"]; !present || result != nil {
		t.Fatalf("hover over empty position = %v (present=%v), want null", result, present)
	}
}

// TestDidOpenOutsideWorkspaceIgnored checks a URI outside the fixed Workspace
// is ignored: no document is stored and no diagnostics are sent.
func TestDidOpenOutsideWorkspaceIgnored(t *testing.T) {
	root := workspaceRoot(t)
	s := &server{workspace: root, docs: map[string]*document{}}
	// The outside path is derived from the Workspace, not written as a
	// Windows literal. `D:/somewhere/else` is only outside on a drive layout
	// that has a D: at all; on the Linux CI the literal parsed as a relative
	// path and the case stopped testing anything.
	outsideDir := filepath.Join(filepath.Dir(strings.TrimSuffix(root, string(filepath.Separator))), "elsewhere")
	outside := fileURI(filepath.Join(outsideDir, "other.tei"))
	open := mustJSON(t, map[string]any{"textDocument": map[string]any{"uri": outside, "version": 1, "text": "x"}})
	if notes := s.didOpen(open); len(notes) != 0 {
		t.Fatalf("didOpen outside Workspace emitted diagnostics: %v", notes)
	}
	if len(s.docs) != 0 {
		t.Fatalf("didOpen outside Workspace stored a document (uri %s, workspace %s)", outside, root)
	}
}

// TestRelativeURIVariants checks drive-letter URIs resolve inside the fixed
// Workspace and others do not.
func TestRelativeURIVariants(t *testing.T) {
	root := workspaceRoot(t)
	s := &server{workspace: root, docs: map[string]*document{}}
	if rel, ok := s.relativeURI(workspaceFileURI(t, "semantic/sales/order.tei")); !ok || rel != "semantic/sales/order.tei" {
		t.Fatalf("drive-letter URI rel = %q,%v", rel, ok)
	}
	// A URI with a percent-encoded space decodes back to the same path.
	withSpace := fileURI(filepath.Join(root, "semantic", "a b.tei"))
	if rel, ok := s.relativeURI(withSpace); !ok || rel != "semantic/a b.tei" {
		t.Fatalf("percent-encoded URI rel = %q,%v", rel, ok)
	}
	// An http URI is refused.
	if _, ok := s.relativeURI("http://example.com/a.tei"); ok {
		t.Fatalf("http URI was accepted")
	}
	// A path escaping the Workspace is refused. The escaping path is derived
	// from the Workspace root, not written as a literal: a hard-coded
	// `file:///D:/...` is only "outside" on a machine whose drive layout matches
	// it, so the same assertion passed on Windows and failed on the Linux CI.
	// Deriving it keeps the case meaningful on both.
	outsideParent := filepath.Join(filepath.Dir(strings.TrimSuffix(root, string(filepath.Separator))), "outside-workspace")
	escaped := fileURI(filepath.Join(outsideParent, "x.tei"))
	if _, ok := s.relativeURI(escaped); ok {
		t.Fatalf("escaping URI was accepted: %s (workspace %s)", escaped, root)
	}
}

// --- expected value builders (independent of the adapter) ------------------

func locationsForSubject(t *testing.T, index sourceindex.Index, subject sourceindex.Subject, definitionsOnly bool) []any {
	t.Helper()
	var out []any
	for _, ref := range index.References {
		if ref.Subject != subject {
			continue
		}
		if definitionsOnly && ref.Role != sourceindex.RoleDefinition {
			continue
		}
		out = append(out, map[string]any{
			"rstart": ref.Range.Start,
			"rend":   ref.Range.End,
		})
	}
	return out
}

type expectedSymbol struct {
	name      string
	line      int
	character int
}

func symbolsForFile(index sourceindex.Index, rel string) []expectedSymbol {
	type entry struct {
		name string
		rng  sourceindex.Range
	}
	grouped := map[sourceindex.Subject]entry{}
	var order []sourceindex.Subject
	for _, ref := range index.References {
		if ref.ArtifactPath != rel || ref.Role == sourceindex.RoleUsage {
			continue
		}
		existing, ok := grouped[ref.Subject]
		if !ok {
			grouped[ref.Subject] = entry{name: ref.Subject.ID, rng: ref.Range}
			order = append(order, ref.Subject)
			continue
		}
		if ref.Range.Start.Line < existing.rng.Start.Line ||
			(ref.Range.Start.Line == existing.rng.Start.Line && ref.Range.Start.Column < existing.rng.Start.Column) {
			existing.rng = ref.Range
			grouped[ref.Subject] = existing
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := grouped[order[i]].rng, grouped[order[j]].rng
		if a.Start.Line != b.Start.Line {
			return a.Start.Line < b.Start.Line
		}
		return a.Start.Column < b.Start.Column
	})
	out := make([]expectedSymbol, 0, len(order))
	for _, subject := range order {
		e := grouped[subject]
		out = append(out, expectedSymbol{name: e.name, line: e.rng.Start.Line - 1, character: e.rng.Start.Column - 1})
	}
	return out
}

// sameLocations compares two location lists as multisets of (start,end) byte
// positions, so the adapter's URI and range packing is checked apart from the
// ordering the index already normalizes.
func sameLocations(t *testing.T, got []any, want []any) bool {
	t.Helper()
	if len(got) != len(want) {
		return false
	}
	gotKeys := locationKeys(t, got)
	wantKeys := locationKeysFromExpected(want)
	sort.Strings(gotKeys)
	sort.Strings(wantKeys)
	if len(gotKeys) != len(wantKeys) {
		return false
	}
	for i := range gotKeys {
		if gotKeys[i] != wantKeys[i] {
			return false
		}
	}
	return true
}

func locationKeys(t *testing.T, locs []any) []string {
	t.Helper()
	keys := make([]string, 0, len(locs))
	for _, loc := range locs {
		m := loc.(map[string]any)
		r := m["range"].(map[string]any)
		sl, sc := asPosition(t, r["start"])
		el, ec := asPosition(t, r["end"])
		keys = append(keys, itoa(sl)+":"+itoa(sc)+"-"+itoa(el)+":"+itoa(ec))
	}
	return keys
}

func locationKeysFromExpected(locs []any) []string {
	keys := make([]string, 0, len(locs))
	for _, loc := range locs {
		m := loc.(map[string]any)
		start := m["rstart"].(sourceindex.Position)
		end := m["rend"].(sourceindex.Position)
		keys = append(keys, itoa(start.Line-1)+":"+itoa(start.Column-1)+"-"+itoa(end.Line-1)+":"+itoa(end.Column-1))
	}
	return keys
}
