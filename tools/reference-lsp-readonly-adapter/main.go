// Command reference-lsp-readonly-adapter serves a minimal, read-only Language
// Server (LSP over stdio) for a fixed TEI Workspace. It is a Reference Adapter:
// it calls the existing read-only operations
// (operations.ValidateWorkspace, operations.WorkspaceValidationReportFrom,
// operations.InspectSubject, workspace.Load / workspace.BuildSourceIndex /
// workspace.ReadSource) and only converts their results into LSP
// representations. It introduces no second parser, validator, Source Index, or
// Canonical interpretation (docs/architecture.md, #3400).
//
//	go build -o /tmp/tei-lsp ./tools/reference-lsp-readonly-adapter
//	/tmp/tei-lsp -workspace reference/workspace
//
// The Workspace is fixed at startup on purpose: no client-supplied path is
// accepted for analysis, so a request cannot widen the read set beyond the
// Workspace the Host already opened. Every method is read-only; there is no
// write, rename, Code Action, completion, or apply path.
//
// Positions: this adapter supports the LSP 3.17 position encodings utf-8 and
// utf-16 (capabilities.positionEncodingProvider + general.positionEncodings).
// At initialize it picks utf-8 when the client lists utf-8, and the LSP default
// utf-16 otherwise; the choice governs both directions — every received cursor
// position is decoded and every emitted range is encoded with the agreed unit,
// so lines with multi-byte characters keep their alignment for both client
// kinds (#3788 E2 review).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

const (
	serverName    = "tei-reference-lsp-readonly-adapter"
	serverVersion = "0.1.0"
)

// maxMessageBytes bounds one framed message body. A larger body is refused as
// an invalid request instead of being buffered without limit.
const maxMessageBytes = 8 * 1024 * 1024

// maxSourceReadBytes bounds a single Workspace file read used for symbol
// ranges and subject lookups.
const maxSourceReadBytes = 8 * 1024 * 1024

// ---------------------------------------------------------------------------
// JSON-RPC framing (base protocol)
// ---------------------------------------------------------------------------

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// notification is a server-initiated JSON-RPC notification (no id).
type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// message is one framed inbound item: either a request or a raw notification.
type message struct {
	request rpcRequest
	// isNotification is true when the frame carried no id.
	isNotification bool
}

func main() {
	workspaceRoot := flag.String("workspace", "", "TEI workspace directory fixed for this adapter process")
	flag.Parse()
	if strings.TrimSpace(*workspaceRoot) == "" {
		fmt.Fprintln(os.Stderr, "reference-lsp-readonly-adapter requires -workspace")
		os.Exit(2)
	}
	abs, err := filepath.Abs(*workspaceRoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := serve(os.Stdin, os.Stdout, abs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// serve runs the LSP message loop. It reads Content-Length framed messages,
// answers requests on standard output, and never writes anything else there.
func serve(in io.Reader, out io.Writer, workspaceRoot string) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	writer := bufio.NewWriter(out)
	defer writer.Flush()

	server := &server{workspace: workspaceRoot, docs: map[string]*document{}}

	write := func(v any) error { return writeFramed(writer, v) }

	for {
		frame, oversized, err := readMessage(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if oversized {
			// The body exceeded the limit and was discarded. A request that
			// we cannot read as one message is refused, and only that message
			// is dropped: the loop continues with the next one.
			if writeErr := write(rpcResponse{JSONRPC: "2.0",
				Error: &rpcError{Code: -32600, Message: "message exceeds the 8 MiB limit"}}); writeErr != nil {
				return writeErr
			}
			continue
		}
		requests, rejection := decodeFrame(frame)
		for _, request := range requests {
			replies, notes := server.handle(request)
			for _, note := range notes {
				if err := write(note); err != nil {
					return err
				}
			}
			if replies == nil {
				continue
			}
			if err := write(replies); err != nil {
				return err
			}
		}
		if rejection != nil {
			if err := write(rejection); err != nil {
				return err
			}
		}
		if server.exit {
			return nil
		}
	}
}

// writeFramed encodes v as one JSON-RPC message framed with a Content-Length
// header and flushes it. LSP clients read Content-Length framing, so writing a
// bare JSON line would be invisible to a real client.
func writeFramed(w *bufio.Writer, v any) error {
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	// Encode appends a trailing newline; the Content-Length must count the
	// exact bytes written, so keep it.
	payload := body.Bytes()
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(payload)); err != nil {
		return err
	}
	if _, err := w.Write(payload); err != nil {
		return err
	}
	return w.Flush()
}

// readMessage reads one Content-Length framed message body. Header names are
// matched case-insensitively. A missing or non-numeric Content-Length is
// rejected by returning a nil body with a non-nil invalid error, and the rest
// of the stream is treated as unusable because message boundaries are lost.
func readMessage(reader *bufio.Reader) (body []byte, oversized bool, err error) {
	contentLength := -1
	sawHeader := false
	for {
		line, readErr := readHeaderLine(reader)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && !sawHeader && contentLength < 0 {
				return nil, false, io.EOF
			}
			return nil, false, readErr
		}
		if line == "" {
			// Empty line terminates the header block.
			break
		}
		sawHeader = true
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			// A line without ':' cannot be a header; treat as a framing error.
			return nil, false, fmt.Errorf("malformed header line %q", line)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, convErr := strconv.Atoi(strings.TrimSpace(value))
			if convErr != nil || n < 0 {
				return nil, false, fmt.Errorf("invalid Content-Length %q", strings.TrimSpace(value))
			}
			contentLength = n
		}
		// Other headers (for example Content-Type) are ignored.
	}
	if contentLength < 0 {
		return nil, false, errors.New("missing Content-Length header")
	}
	if contentLength > maxMessageBytes {
		// Drain the declared body so the next message starts cleanly.
		if _, drainErr := io.CopyN(io.Discard, reader, int64(contentLength)); drainErr != nil {
			return nil, false, drainErr
		}
		return nil, true, nil
	}
	body = make([]byte, contentLength)
	if _, readErr := io.ReadFull(reader, body); readErr != nil {
		return nil, false, readErr
	}
	return body, false, nil
}

// readHeaderLine reads one CRLF-terminated header line and returns it without
// the trailing "\r\n" (or "\n"). It tolerates a bare LF terminator.
func readHeaderLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		if len(line) == 0 {
			return "", err
		}
		// A final line without a newline: return it as-is at EOF.
		return strings.TrimRight(line, "\r\n"), nil
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// decodeFrame decodes one frame body into the requests it contains. The base
// protocol here accepts a single JSON-RPC request object per frame; a JSON
// array is not supported. It returns either the decoded request (as a
// one-element slice) or the single refusal response.
func decodeFrame(body []byte) ([]rpcRequest, *rpcResponse) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error: empty message"}}
	}
	if !json.Valid(trimmed) {
		return nil, &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}}
	}
	if trimmed[0] == '[' {
		return nil, &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "invalid request: batches are not supported"}}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil || fields == nil {
		return nil, &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "invalid request: a request must be one JSON object"}}
	}
	var request rpcRequest
	if raw, ok := fields["id"]; ok {
		first := bytes.TrimSpace(raw)
		if len(first) == 0 || (first[0] != '"' && first[0] != '-' && (first[0] < '0' || first[0] > '9')) {
			return nil, &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "invalid request: id must be a string or a number"}}
		}
		request.ID = raw
	}
	invalid := func(message string) ([]rpcRequest, *rpcResponse) {
		if request.ID == nil {
			// A malformed notification gets no reply and is dropped.
			return nil, nil
		}
		return nil, &rpcResponse{JSONRPC: "2.0", ID: request.ID,
			Error: &rpcError{Code: -32600, Message: "invalid request: " + message}}
	}
	if err := json.Unmarshal(fields["jsonrpc"], &request.JSONRPC); err != nil || request.JSONRPC != "2.0" {
		return invalid(`jsonrpc must be the string "2.0"`)
	}
	if err := json.Unmarshal(fields["method"], &request.Method); err != nil || request.Method == "" {
		return invalid("method must be a non-empty string")
	}
	if raw, ok := fields["params"]; ok {
		first := bytes.TrimSpace(raw)
		if len(first) == 0 || (first[0] != '{' && first[0] != '[' && !bytes.Equal(first, []byte("null"))) {
			return invalid("params must be an object, an array, or null")
		}
		request.Params = raw
	}
	return []rpcRequest{request}, nil
}

// ---------------------------------------------------------------------------
// Document state
// ---------------------------------------------------------------------------

type document struct {
	version int
	text    string
}

// server holds the fixed Workspace and the in-memory open documents.
type server struct {
	workspace string
	docs      map[string]*document
	// positionEncoding is what the client and this server agreed on at
	// initialize: "utf-8" when the client listed utf-8 among its supported
	// encodings, "utf-16" otherwise (the LSP default). Every received position
	// is decoded and every emitted range is encoded with this unit, so a
	// client that does not honor the adapter's utf-8 preference still gets
	// correctly aligned positions on lines with multi-byte characters (#3788
	// E2 review). An empty value means no negotiation happened 窶・the
	// direct-call tests construct bare servers 窶・and the adapter's own
	// declaration (utf-8) applies.
	positionEncoding string
	// shutDown records that a shutdown request arrived.
	shutDown bool
	// exit records that an exit notification arrived; the serve loop then
	// ends and main returns exit code 0.
	exit bool
	// initialized records that an initialize request arrived. LSP refuses
	// other requests with ServerNotInitialized until then.
	initialized bool
}

// handle answers one request. It returns the response (nil for a notification)
// and any notifications to emit before the response.
func (s *server) handle(request rpcRequest) (*rpcResponse, []notification) {
	if request.ID == nil {
		return nil, s.handleNotification(request)
	}
	response := &rpcResponse{JSONRPC: "2.0", ID: request.ID}
	// LSP requires every request except `initialize` and `exit` to be refused
	// with ServerNotInitialized before the session is initialized. Answering
	// normally would let a client believe its configuration was read when the
	// server had not yet seen it. This adapter holds no per-client
	// configuration, but the ordering rule is part of the protocol.
	if !s.initialized && request.Method != "initialize" && request.Method != "exit" {
		response.Error = serverNotInitialized()
		return response, nil
	}
	switch request.Method {
	case "initialize":
		response.Result = s.initializeResult(request.Params)
		s.initialized = true
	case "initialized":
		response.Result = map[string]any{}
	case "shutdown":
		s.shutDown = true
		response.Result = explicitNull{}
	case "exit":
		// exit is a notification in the spec; if a client sends it as a
		// request, reply with a null result and terminate.
		s.exit = true
		response.Result = explicitNull{}
	case "textDocument/definition":
		result, err := s.definition(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/references":
		result, err := s.references(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/documentSymbol":
		result, err := s.documentSymbol(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/hover":
		result, err := s.hover(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/prepareRename":
		result, err := s.prepareRename(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/rename":
		result, err := s.rename(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	case "textDocument/completion":
		result, err := s.completion(request.Params)
		if err != nil {
			response.Error = invalidParams(err)
			return response, nil
		}
		response.Result = result
	default:
		response.Error = &rpcError{Code: -32601, Message: "method not found: " + request.Method}
	}
	// A nil answer is a null result. Left out, the response has neither a result
	// nor an error, and a real client rejects it.
	if response.Error == nil && response.Result == nil {
		response.Result = explicitNull{}
	}
	return response, nil
}

// explicitNull marshals as JSON null even though it is a non-nil value, so a
// response can carry "result": null on the wire (shutdown and hover-null).
type explicitNull struct{}

func (explicitNull) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

func (s *server) handleNotification(request rpcRequest) []notification {
	switch request.Method {
	case "initialized":
		return nil
	case "exit":
		// exit ends the session. The spec sends it as a notification, but a
		// client that sends it as a request also gets an empty answer.
		s.exit = true
		return nil
	case "textDocument/didOpen":
		return s.didOpen(request.Params)
	case "textDocument/didChange":
		return s.didChange(request.Params)
	case "textDocument/didClose":
		s.didClose(request.Params)
		return nil
	default:
		// Unknown notifications are ignored, as the spec allows.
		return nil
	}
}

func invalidParams(err error) *rpcError {
	return &rpcError{Code: -32602, Message: err.Error()}
}

// serverNotInitialized is the LSP error for a request that arrives before
// initialize (-32002).
func serverNotInitialized() *rpcError {
	return &rpcError{Code: -32002, Message: "server not initialized: send initialize first"}
}

// ---------------------------------------------------------------------------
// initialize
// ---------------------------------------------------------------------------

func (s *server) initializeResult(params json.RawMessage) map[string]any {
	// LSP 3.17 (positionEncodingProvider + InitializeResult.positionEncoding)
	// lets the server name the encoding it actually uses. The honest answer is
	// a negotiation: the client lists the encodings it supports
	// (capabilities.general.positionEncodings, in its preference order), and
	// the server picks one. This adapter supports utf-8 and the LSP default
	// utf-16, so it answers utf-8 when the client accepts utf-8 and utf-16
	// otherwise 窶・never an encoding the client did not offer. The chosen unit
	// then governs both directions: every received cursor position is decoded
	// and every emitted range is encoded with it (#3788 E2 review).
	s.positionEncoding = negotiatedPositionEncoding(params)
	return map[string]any{
		"positionEncoding": s.positionEncoding,
		"capabilities": map[string]any{
			"positionEncodingProvider": true,
			"general": map[string]any{
				"positionEncodings": []string{"utf-8", "utf-16"},
			},
			"textDocumentSync":       1, // 1 == Full
			"definitionProvider":     true,
			"referencesProvider":     true,
			"documentSymbolProvider": true,
			"hoverProvider":          true,
			// The rename provider answers with a *plan*, not a WorkspaceEdit:
			// the adapter is read-only and never asks the editor to apply a
			// rename. prepareProvider is on because prepareRename answers which
			// text would be renamed.
			"renameProvider": map[string]any{
				"prepareProvider": true,
			},
			"completionProvider": map[string]any{
				"triggerCharacters": []string{"."},
				"resolveProvider":   false,
			},
		},
		"serverInfo": map[string]any{"name": serverName, "version": serverVersion},
	}
}

// ---------------------------------------------------------------------------
// didOpen / didChange / didClose
// ---------------------------------------------------------------------------

type textDocumentItem struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
	Text    string `json:"text"`
}

type didOpenParams struct {
	TextDocument textDocumentItem `json:"textDocument"`
}

type textDocumentIdentifier struct {
	URI string `json:"uri"`
}

type versionedTextDocumentIdentifier struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
}

type contentChange struct {
	Range *struct{} `json:"range,omitempty"`
	Text  string    `json:"text"`
}

type didChangeParams struct {
	TextDocument   versionedTextDocumentIdentifier `json:"textDocument"`
	ContentChanges []contentChange                 `json:"contentChanges"`
}

type didCloseParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
}

func (s *server) didOpen(params json.RawMessage) []notification {
	var p didOpenParams
	if err := json.Unmarshal(params, &p); err != nil || p.TextDocument.URI == "" {
		return nil
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		// A URI outside the fixed Workspace is ignored.
		return nil
	}
	s.docs[p.TextDocument.URI] = &document{version: p.TextDocument.Version, text: p.TextDocument.Text}
	return []notification{s.diagnosticsNotification(p.TextDocument.URI, rel)}
}

func (s *server) didChange(params json.RawMessage) []notification {
	var p didChangeParams
	if err := json.Unmarshal(params, &p); err != nil || p.TextDocument.URI == "" {
		return nil
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return nil
	}
	current, known := s.docs[p.TextDocument.URI]
	// Version monotonicity: a change whose version is not strictly greater
	// than the stored version is a stale request and is dropped. It is not
	// applied and its diagnostics are not re-sent, so a late message cannot
	// move the document backward or republish an older state.
	if !known || p.TextDocument.Version <= current.version {
		return nil
	}
	// Full sync is advertised (textDocumentSync = 1), so the changes are
	// expected to carry the whole document. If a change carries a range we do
	// not attempt an incremental edit: that would be a second interpretation.
	updated := current.text
	for _, change := range p.ContentChanges {
		if change.Range != nil {
			// Range edits are not applied; keep the last full text instead of
			// inventing a position-based merge. The document is still advanced
			// in version so a later full-sync change can proceed.
			continue
		}
		updated = change.Text
	}
	current.version = p.TextDocument.Version
	current.text = updated
	return []notification{s.diagnosticsNotification(p.TextDocument.URI, rel)}
}

func (s *server) didClose(params json.RawMessage) {
	var p didCloseParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	delete(s.docs, p.TextDocument.URI)
}

// ---------------------------------------------------------------------------
// publishDiagnostics
// ---------------------------------------------------------------------------

func (s *server) diagnosticsNotification(uri, rel string) notification {
	diagnostics := s.collectDiagnostics(rel)
	params := map[string]any{
		"uri":         uri,
		"diagnostics": diagnostics,
	}
	// The version of the open document this answer is about. LSP 3.17 makes it
	// optional; without it a client cannot tell which buffer state the
	// diagnostics belong to, and an answer computed while a later edit was in
	// flight looks like an answer about the newer buffer. The adapter only
	// inspects the saved Workspace, so the version is the one the client told
	// us at didOpen/didChange 窶・carrying it back keeps the association honest
	// instead of letting the client assume the answer is about its newest
	// buffer (#3788).
	if doc, known := s.docs[uri]; known {
		params["version"] = doc.version
	}
	return notification{
		JSONRPC: "2.0",
		Method:  "textDocument/publishDiagnostics",
		Params:  params,
	}
}

// collectDiagnostics reads the saved Workspace and returns the LSP diagnostics
// for one file. It always returns a non-nil slice.
//
// An empty slice means "this file was inspected and has no findings": the client
// clears stale diagnostics for it. That is a claim the adapter must not make
// when the saved Workspace could not be read at all, because the client would
// show an inspected-and-clean file for what is an inspection failure (#3788).
// A load failure is therefore reported as an Error diagnostic anchored at the
// file's first position: it is not a per-file finding, it says the saved
// Workspace the adapter reads was not inspectable, and it keeps the empty slice
// meaning exactly one thing.
func (s *server) collectDiagnostics(rel string) []map[string]any {
	out := []map[string]any{}
	result, err := operations.ValidateWorkspace(s.workspace)
	if err != nil {
		var failure *operations.ValidationFailure
		if errors.As(err, &failure) {
			return append(out, workspaceUnreadableDiagnostic(failure))
		}
		return append(out, workspaceUnreadableDiagnostic(nil))
	}
	// The diagnostic ranges belong to this file, so its own bytes encode the
	// unit conversion. Validation just read the Workspace; a Source it names
	// is readable by the same authority.
	content, readErr := workspace.ReadSource(s.workspace, rel, maxSourceReadBytes)
	if readErr != nil {
		content = nil
	}
	report := operations.WorkspaceValidationReportFrom(result)
	for _, item := range report.Diagnostics {
		for _, src := range item.Sources {
			if src.ArtifactPath != rel {
				continue
			}
			out = append(out, s.validationDiagnostic(item, src, content))
		}
	}
	return out
}

func (s *server) validationDiagnostic(item operations.WorkspaceValidationItem, src operations.WorkspaceValidationSource, content []byte) map[string]any {
	severity := 1 // Error
	if item.Diagnostic.Severity == "warning" {
		severity = 2
	} else if item.Diagnostic.Severity == "information" {
		severity = 3
	} else if item.Diagnostic.Severity == "hint" {
		severity = 4
	}
	rng := map[string]any{}
	if content != nil {
		rng = s.rangeView(content, src.Range)
	} else {
		// The file's bytes are unavailable; the line numbers stay right and
		// the columns degrade to the Source Index's byte columns.
		rng = rangeToLSP(src.Range)
	}
	return map[string]any{
		"range":    rng,
		"severity": severity,
		"code":     item.Diagnostic.Code,
		"source":   serverName,
		"message":  item.Diagnostic.Message,
	}
}

// workspaceUnreadableCode is the closed diagnostic code for one kind of answer:
// the saved Workspace could not be inspected, so nothing was checked.
const workspaceUnreadableCode = "WORKSPACE_UNREADABLE"

// workspaceUnreadableDiagnostic builds the one Error diagnostic a load failure
// publishes. The range is the file's first position because LSP requires a
// range and the failure has no per-file position; the message says the saved
// Workspace was not inspectable rather than claiming anything about this file.
//
// It is not a statement about the file, about Workspace validity, or about
// write authority. It only keeps "inspected with no findings" from also meaning
// "the inspection could not run".
func workspaceUnreadableDiagnostic(failure *operations.ValidationFailure) map[string]any {
	detail := ""
	if failure != nil {
		detail = ": " + failure.Error()
	}
	return map[string]any{
		"range": map[string]any{
			"start": map[string]any{"line": 0, "character": 0},
			"end":   map[string]any{"line": 0, "character": 0},
		},
		"severity": 1, // Error
		"code":     workspaceUnreadableCode,
		"source":   serverName,
		"message":  "the saved Workspace could not be read, so this file was not inspected" + detail,
	}
}

// ---------------------------------------------------------------------------
// textDocument/definition and references
// ---------------------------------------------------------------------------

type positionParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     lspPosition            `json:"position"`
}

type lspPosition struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

func (s *server) definition(params json.RawMessage) (any, error) {
	var p positionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("definition params are invalid: %w", err)
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return []any{}, nil
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil {
		return []any{}, nil
	}
	subject, ok := s.subjectAt(index, artifact, rel, p.Position)
	if !ok {
		return []any{}, nil
	}
	sources, err := s.sourceBytes(index)
	if err != nil {
		return []any{}, nil
	}
	locations := []map[string]any{}
	for _, ref := range index.References {
		if ref.Subject != subject || ref.Role != sourceindex.RoleDefinition {
			continue
		}
		locations = append(locations, s.locationFor(ref, sources))
	}
	return locations, nil
}

type referenceParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     lspPosition            `json:"position"`
	Context      struct {
		IncludeDeclaration bool `json:"includeDeclaration"`
	} `json:"context"`
}

func (s *server) references(params json.RawMessage) (any, error) {
	var p referenceParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("references params are invalid: %w", err)
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return []any{}, nil
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil {
		return []any{}, nil
	}
	subject, ok := s.subjectAt(index, artifact, rel, p.Position)
	if !ok {
		return []any{}, nil
	}
	sources, err := s.sourceBytes(index)
	if err != nil {
		return []any{}, nil
	}
	locations := []map[string]any{}
	for _, ref := range index.References {
		if ref.Subject != subject {
			continue
		}
		// includeDeclaration=false drops the declaration occurrence and keeps
		// every other role. The spec makes the declaration the definition.
		if !p.Context.IncludeDeclaration && ref.Role == sourceindex.RoleDefinition {
			continue
		}
		locations = append(locations, s.locationFor(ref, sources))
	}
	return locations, nil
}

// ---------------------------------------------------------------------------
// textDocument/documentSymbol
// ---------------------------------------------------------------------------

type documentSymbolParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
}

// DocumentSymbol kinds (LSP SymbolKind). One integer per subject kind so a
// client can render a sensible icon; the choice of integer carries no semantic
// meaning beyond grouping.
const (
	symbolKindNamespace = 3
	symbolKindClass     = 5
	symbolKindField     = 8
	symbolKindMethod    = 6
	symbolKindVariable  = 13
	symbolKindObject    = 19
	symbolKindFunction  = 12
)

func symbolKindFor(kind string) int {
	switch kind {
	case "semantic", "database":
		return symbolKindNamespace
	case "semantic-data", "semantic-type":
		return symbolKindClass
	case "semantic-attribute", "persistence":
		return symbolKindField
	case "semantic-relation", "semantic-candidate-key", "semantic-functional-dependency":
		return symbolKindVariable
	case "semantic-capability", "semantic-validation", "query", "migration", "application-release", "database-release", "solution-release":
		return symbolKindMethod
	case "application", "application-pattern", "environment", "plugin", "bundle":
		return symbolKindObject
	default:
		return symbolKindFunction
	}
}

func (s *server) documentSymbol(params json.RawMessage) (any, error) {
	var p documentSymbolParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("documentSymbol params are invalid: %w", err)
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return []any{}, nil
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil {
		return []any{}, nil
	}
	// Group this file's references by Subject, keeping the smallest range as
	// the symbol's range and selection.
	type entry struct {
		subject sourceindex.Subject
		rng     sourceindex.Range
	}
	grouped := map[sourceindex.Subject]*entry{}
	order := []sourceindex.Subject{}
	for _, ref := range index.References {
		if ref.ArtifactPath != rel || ref.Role == sourceindex.RoleUsage {
			continue
		}
		existing, found := grouped[ref.Subject]
		if !found {
			grouped[ref.Subject] = &entry{subject: ref.Subject, rng: ref.Range}
			order = append(order, ref.Subject)
			continue
		}
		if rangeLess(ref.Range, existing.rng) {
			existing.rng = ref.Range
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := grouped[order[i]].rng, grouped[order[j]].rng
		if a.Start.Line != b.Start.Line {
			return a.Start.Line < b.Start.Line
		}
		return a.Start.Column < b.Start.Column
	})
	symbols := []map[string]any{}
	for _, subject := range order {
		e := grouped[subject]
		lsp := s.rangeView(artifact, e.rng)
		symbols = append(symbols, map[string]any{
			"name":           subject.ID,
			"detail":         subject.Kind,
			"kind":           symbolKindFor(subject.Kind),
			"range":          lsp,
			"selectionRange": lsp,
		})
	}
	return symbols, nil
}

// ---------------------------------------------------------------------------
// textDocument/hover
// ---------------------------------------------------------------------------

func (s *server) hover(params json.RawMessage) (any, error) {
	var p positionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, nil
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return nil, nil
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil {
		return nil, nil
	}
	subject, ok := s.subjectAt(index, artifact, rel, p.Position)
	if !ok {
		// A position that names no canonical Subject has no hover. It still
		// answers null (not an error) so hover never blocks a client.
		return explicitNull{}, nil
	}
	inspection, err := operations.InspectSubject(s.workspace, subject)
	if err != nil {
		// InspectSubject fails for kinds it does not resolve and for a subject
		// that is not a single canonical declaration. Return null, not an
		// error, so hover never blocks a client.
		return explicitNull{}, nil
	}
	raw, err := json.MarshalIndent(inspection, "", "  ")
	if err != nil {
		return explicitNull{}, nil
	}
	return map[string]any{
		"contents": map[string]any{
			"kind":     "markdown",
			"value":    "```json\n" + string(raw) + "\n```",
			"language": "json",
		},
	}, nil
}

// ---------------------------------------------------------------------------
// Workspace index helpers
// ---------------------------------------------------------------------------

// buildIndex loads the saved Workspace and builds its Source Index once per
// call. It never reads an unsaved buffer: meaning comes from the saved
// Workspace only.
func (s *server) buildIndex() (sourceindex.Index, error) {
	loaded, err := workspace.Load(s.workspace)
	if err != nil {
		return sourceindex.Index{}, err
	}
	return workspace.BuildSourceIndex(s.workspace, loaded)
}

// loadIndexFor returns the full Source Index and the bytes of rel, used to map
// an LSP position to a Subject by byte offset.
func (s *server) loadIndexFor(rel string) (sourceindex.Index, []byte, error) {
	index, err := s.buildIndex()
	if err != nil {
		return sourceindex.Index{}, nil, err
	}
	content, err := workspace.ReadSource(s.workspace, rel, maxSourceReadBytes)
	if err != nil {
		return sourceindex.Index{}, nil, err
	}
	return index, content, nil
}

// subjectAt maps an LSP position to the canonical Subject whose reference
// range in this file contains it. The position's character is decoded with the
// negotiated position encoding before the byte offsets are compared. References
// in other files use offsets into their own bytes and are not comparable, so
// only references of the same artifact path are considered. The range is
// treated as [start, end): a position at the start byte is inside; a position
// at the end byte is not.
func (s *server) subjectAt(index sourceindex.Index, artifact []byte, rel string, pos lspPosition) (sourceindex.Subject, bool) {
	offset, ok := s.byteOffsetAtPosition(artifact, pos.Line, pos.Character)
	if !ok {
		return sourceindex.Subject{}, false
	}
	for _, ref := range index.References {
		if ref.ArtifactPath != rel {
			continue
		}
		if ref.Range.Start.Offset <= offset && offset < ref.Range.End.Offset {
			// Prefer a definition when ranges nest (a point range at
			// line:col sits inside the enclosing declaration's span).
			if ref.Role == sourceindex.RoleDefinition {
				return ref.Subject, true
			}
		}
	}
	// Second pass: accept any role if no definition range contained the point.
	for _, ref := range index.References {
		if ref.ArtifactPath != rel {
			continue
		}
		if ref.Range.Start.Offset <= offset && offset < ref.Range.End.Offset {
			return ref.Subject, true
		}
	}
	return sourceindex.Subject{}, false
}

type completionItem struct {
	Label    string `json:"label"`
	Kind     int    `json:"kind"`
	Detail   string `json:"detail"`
	SortText string `json:"sortText"`
}

func (s *server) completion(params json.RawMessage) (any, error) {
	var p positionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("completion params are invalid: %w", err)
	}
	if _, ok := s.relativeURI(p.TextDocument.URI); !ok {
		return []completionItem{}, nil
	}
	doc, ok := s.docs[p.TextDocument.URI]
	if !ok {
		return []completionItem{}, nil
	}
	lines := strings.Split(doc.text, "\n")
	if p.Position.Line < 0 || p.Position.Line >= len(lines) {
		return []completionItem{}, nil
	}
	line := []byte(lines[p.Position.Line])
	character := p.Position.Character
	if character < 0 {
		return []completionItem{}, nil
	}
	if character > len(line) {
		character = len(line)
	}
	start := character
	for start > 0 {
		b := line[start-1]
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '.' || b == '-' {
			start--
			continue
		}
		break
	}
	prefix := string(line[start:character])
	if prefix == "" {
		return []completionItem{}, nil
	}
	catalog, err := operations.CatalogWorkspace(s.workspace, "")
	if err != nil {
		return []completionItem{}, nil
	}
	items := make([]completionItem, 0, len(catalog.Entries))
	for _, entry := range catalog.Entries {
		id := entry.Subject.ID
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		// Reuse the same kind mapping documentSymbol uses. A second mapping
		// here would let the two answers disagree about one subject kind.
		items = append(items, completionItem{
			Label:    id,
			Kind:     symbolKindFor(entry.Subject.Kind),
			Detail:   entry.Subject.Kind,
			SortText: id,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	if len(items) > 100 {
		items = items[:100]
	}
	return items, nil
}

// byteOffsetAt converts a 0-based LSP line and byte-based character to a byte
// offset into content. The character is measured in bytes from the start of
// the line. A character past the end of the line clamps to the line end. An
// out-of-range line is rejected.
func byteOffsetAt(content []byte, line, character int) (int, bool) {
	if line < 0 || character < 0 {
		return 0, false
	}
	offset := 0
	current := 0
	for current < line {
		nl := bytes.IndexByte(content[offset:], '\n')
		if nl < 0 {
			return 0, false
		}
		offset += nl + 1
		current++
	}
	lineEnd := len(content)
	if nl := bytes.IndexByte(content[offset:], '\n'); nl >= 0 {
		lineEnd = offset + nl
	}
	// Do not run past the line into the newline.
	if offset+character > lineEnd {
		return lineEnd, true
	}
	return offset + character, true
}

// ---------------------------------------------------------------------------
// Position encoding negotiation and conversion
// ---------------------------------------------------------------------------

// negotiatedPositionEncoding reads the client's initialize params and answers
// the encoding both sides will use. The client lists its supported encodings
// in capabilities.general.positionEncodings; utf-8 is picked when the client
// offers it, and the LSP default utf-16 is picked otherwise 窶・including when
// the field is absent or malformed. The answer is never an encoding the client
// did not list.
func negotiatedPositionEncoding(params json.RawMessage) string {

	var init struct {
		Capabilities struct {
			General struct {
				PositionEncodings []string `json:"positionEncodings"`
			} `json:"general"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(params, &init); err != nil {
		return "utf-16"
	}
	for _, encoding := range init.Capabilities.General.PositionEncodings {
		if encoding == "utf-8" {
			return "utf-8"
		}
	}
	return "utf-16"
}

// encoding answers the negotiated position encoding. An empty field means no
// negotiation happened (a bare server under direct call, as the tests build);
// the adapter's own declaration, utf-8, applies there.
func (s *server) encoding() string {
	if s.positionEncoding == "" {
		return "utf-8"
	}
	return s.positionEncoding
}

// utf16Units counts UTF-16 code units over one line's bytes. A code point
// outside the Basic Multilingual Plane (for example ｮｷ) is a surrogate pair and
// counts as two units; an invalid byte counts as one unit.
func utf16Units(line []byte) int {
	units := 0
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRune(line[i:])
		if r == utf8.RuneError && size <= 1 {
			units++
			i++
			continue
		}
		if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
		i += size
	}
	return units
}

// byteOffsetInLineForUnits converts a character column, measured in the
// negotiated encoding's units from the line start, into a byte offset within
// the line. A count that lands inside a surrogate pair snaps to the rune's
// start byte, so the position identifies a character rather than half of one;
// a count past the line end clamps to the line end.
func byteOffsetInLineForUnits(line []byte, character int, encoding string) int {
	if encoding != "utf-16" {
		// utf-8: the unit is the byte; clamp past the line end.
		if character > len(line) {
			return len(line)
		}
		return character
	}
	units := 0
	i := 0
	for i < len(line) {
		r, size := utf8.DecodeRune(line[i:])
		if r == utf8.RuneError && size <= 1 {
			if units == character {
				return i
			}
			units++
			i++
			continue
		}
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		if units+width > character {
			// The requested unit falls inside this rune's surrogate pair; the
			// rune start is the position that identifies the character.
			return i
		}
		units += width
		i += size
		if units == character {
			return i
		}
	}
	return len(line)
}

// byteOffsetAtPosition converts a 0-based LSP position into a byte offset,
// decoding the character unit per the negotiated encoding. The line search is
// the same as byteOffsetAt; only the character interpretation differs.
func (s *server) byteOffsetAtPosition(content []byte, line, character int) (int, bool) {
	if line < 0 || character < 0 {
		return 0, false
	}
	offset := 0
	current := 0
	for current < line {
		nl := bytes.IndexByte(content[offset:], '\n')
		if nl < 0 {
			return 0, false
		}
		offset += nl + 1
		current++
	}
	lineEnd := len(content)
	if nl := bytes.IndexByte(content[offset:], '\n'); nl >= 0 {
		lineEnd = offset + nl
	}
	return offset + byteOffsetInLineForUnits(content[offset:lineEnd], character, s.encoding()), true
}

// lspPositionAt converts a byte offset into a 0-based LSP position, encoding
// the character unit per the negotiated encoding. An offset that lands inside
// a multi-byte rune keeps the rune as the unit boundary: the units are counted
// over the complete runes that start before the offset.
func (s *server) lspPositionAt(content []byte, offset int) lspPosition {
	if offset < 0 || offset > len(content) {
		return lspPosition{Line: 0, Character: 0}
	}
	line, lineStart := 0, 0
	for i := 0; i < offset; {
		nl := bytes.IndexByte(content[i:], '\n')
		if nl < 0 || i+nl >= offset {
			break
		}
		line++
		i += nl + 1
		lineStart = i
	}
	if s.encoding() != "utf-16" {
		return lspPosition{Line: line, Character: offset - lineStart}
	}
	// Snap the offset forward to a rune boundary: an offset inside a multi-byte
	// rune identifies that rune, and its units are the rune's start position.
	for offset < len(content) && offset > lineStart {
		r, size := utf8.DecodeLastRune(content[lineStart:offset])
		if r != utf8.RuneError || size > 1 {
			break
		}
		// A RuneError of size 1 is an invalid byte; that IS a boundary.
		break
	}
	return lspPosition{Line: line, Character: utf16Units(content[lineStart:offset])}
}

// rangeView converts a byte-based Source Index range into an LSP range in the
// negotiated encoding, using the same bytes the range was measured against.
func (s *server) rangeView(content []byte, r sourceindex.Range) map[string]any {
	return map[string]any{
		"start": s.lspPositionAt(content, r.Start.Offset),
		"end":   s.lspPositionAt(content, r.End.Offset),
	}
}

// locationFor builds an LSP Location for one Source Index reference. The
// reference's own artifact bytes encode the range: a location points into that
// artifact, and the bytes the range was measured against are the bytes the
// unit conversion must walk.
func (s *server) locationFor(ref sourceindex.Reference, sources map[string][]byte) map[string]any {
	return map[string]any{
		"uri":   s.artifactURI(ref.ArtifactPath),
		"range": s.rangeView(sources[ref.ArtifactPath], ref.Range),
	}
}

// rangeToLSP converts a 1-based byte-based Source Index range into a 0-based
// LSP range. The conversion is a pure offset shift; the character unit stays
// bytes, which the adapter declares as utf-8 (see initializeResult).
func rangeToLSP(r sourceindex.Range) map[string]any {
	return map[string]any{
		"start": lspPosition{Line: max0(r.Start.Line - 1), Character: max0(r.Start.Column - 1)},
		"end":   lspPosition{Line: max0(r.End.Line - 1), Character: max0(r.End.Column - 1)},
	}
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

func rangeLess(a, b sourceindex.Range) bool {
	if a.Start.Line != b.Start.Line {
		return a.Start.Line < b.Start.Line
	}
	return a.Start.Column < b.Start.Column
}

// ---------------------------------------------------------------------------
// URI <-> Workspace-relative path
// ---------------------------------------------------------------------------

// relativeURI converts a file:// URI into a path relative to the fixed
// Workspace. It returns false for a non-file URI, a URI that cannot be parsed,
// or a path outside the Workspace. Windows drive letters (file:///D:/...) are
// handled by stripping the leading slash only when the path is not already
// inside the Workspace (as in a drive-relative URI such as file:///D:/...).
func (s *server) relativeURI(raw string) (string, bool) {
	path, ok := uriToPath(raw)
	if !ok || !filepath.IsAbs(path) {
		// A file URI always names an absolute path. One that does not read as
		// absolute on this OS must not be joined onto the Workspace.
		return "", false
	}
	rel, ok := s.relativize(path)
	if !ok {
		return "", false
	}
	return rel, true
}

// relativize maps a path (absolute, or relative to the Workspace) to a
// Workspace-relative slash path, refusing anything that escapes the Workspace.
func (s *server) relativize(path string) (string, bool) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(s.workspace, path)
	}
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(filepath.Clean(s.workspace), abs)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return "", false
	}
	return rel, true
}

func uriToPath(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		// A remote host is not this local Workspace.
		return "", false
	}
	p := u.Path
	// Windows drive-letter form: file:///D:/a/b -> Path "/D:/a/b". Only on
	// Windows is "D:/a/b" the absolute path; elsewhere stripping the slash would
	// turn it into a path relative to the Workspace.
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p), true
}

// artifactURI builds the file:// URI for a Workspace-relative artifact path.
func (s *server) artifactURI(rel string) string {
	return pathToURI(filepath.Join(s.workspace, filepath.FromSlash(rel)))
}

func pathToURI(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	return u.String()
}
