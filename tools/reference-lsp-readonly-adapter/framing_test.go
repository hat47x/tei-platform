package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"
)

// chunkReader returns at most chunk bytes per Read, to exercise split reads.
type chunkReader struct {
	data  []byte
	chunk int
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.chunk
	if n > len(r.data) {
		n = len(r.data)
	}
	if n > len(p) {
		n = len(p)
	}
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

func writeFrame(buf *bytes.Buffer, header string, body []byte) {
	buf.WriteString(header)
	buf.WriteString(": ")
	buf.WriteString(strconv.Itoa(len(body)))
	buf.WriteString("\r\n\r\n")
	buf.Write(body)
}

// TestReadMessageHandlesSplitReads feeds one framed message byte by byte and
// checks the body is reassembled.
func TestReadMessageHandlesSplitReads(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	var wire bytes.Buffer
	writeFrame(&wire, "Content-Length", body)

	reader := bufio.NewReaderSize(&chunkReader{data: wire.Bytes(), chunk: 1}, 8)
	got, oversized, err := readMessage(reader)
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if oversized {
		t.Fatalf("unexpected oversized")
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("body = %q, want %q", got, body)
	}
}

// TestReadMessageMultipleMessages checks two framed messages arrive in order
// from one stream.
func TestReadMessageMultipleMessages(t *testing.T) {
	first := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	second := []byte(`{"jsonrpc":"2.0","id":2,"method":"shutdown"}`)
	var wire bytes.Buffer
	writeFrame(&wire, "Content-Length", first)
	writeFrame(&wire, "Content-Length", second)

	reader := bufio.NewReader(bytes.NewReader(wire.Bytes()))
	for i, want := range [][]byte{first, second} {
		got, _, err := readMessage(reader)
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("message %d = %q, want %q", i, got, want)
		}
	}
	if _, _, err := readMessage(reader); err != io.EOF {
		t.Fatalf("expected EOF after last message, got %v", err)
	}
}

// TestReadMessageHeaderCaseInsensitive checks the Content-Length header name is
// matched regardless of case.
func TestReadMessageHeaderCaseInsensitive(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	for _, name := range []string{"Content-Length", "content-length", "CONTENT-LENGTH", "Content-length"} {
		var wire bytes.Buffer
		writeFrame(&wire, name, body)
		got, _, err := readMessage(bufio.NewReader(bytes.NewReader(wire.Bytes())))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, body) {
			t.Fatalf("%s: body = %q, want %q", name, got, body)
		}
	}
}

// TestReadMessageMissingContentLengthIsRejected checks a header block without a
// Content-Length is refused rather than treated as a zero-length body.
func TestReadMessageMissingContentLengthIsRejected(t *testing.T) {
	wire := []byte("Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n")
	_, _, err := readMessage(bufio.NewReader(bytes.NewReader(wire)))
	if err == nil {
		t.Fatalf("expected an error for a missing Content-Length")
	}
	if !strings.Contains(err.Error(), "Content-Length") {
		t.Fatalf("error = %v, want it to mention Content-Length", err)
	}
}

// TestReadMessageNonNumericContentLengthIsRejected checks a non-numeric length
// is a framing error.
func TestReadMessageNonNumericContentLengthIsRejected(t *testing.T) {
	wire := []byte("Content-Length: abc\r\n\r\n")
	if _, _, err := readMessage(bufio.NewReader(bytes.NewReader(wire))); err == nil {
		t.Fatalf("expected an error for a non-numeric Content-Length")
	}
}

// TestServeKeepsGoingAfterMalformedFrame checks that a bad frame is answered
// once and the loop continues with the next valid message.
func TestServeKeepsGoingAfterMalformedFrame(t *testing.T) {
	var in bytes.Buffer
	in.WriteString("Content-Length: 3\r\n\r\nabc") // "abc" is not valid JSON
	in.Write(frameBytes(t, request(9, "initialize", map[string]any{})))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	if len(frames) != 2 {
		t.Fatalf("frames = %d, want 2: %v", len(frames), frames)
	}
	if errObj, ok := frames[0]["error"].(map[string]any); !ok || errObj["code"].(float64) != -32700 {
		t.Fatalf("first frame = %v, want a -32700 parse error", frames[0])
	}
	if _, ok := frames[1]["result"].(map[string]any); !ok {
		t.Fatalf("second frame = %v, want an initialize result", frames[1])
	}
}

// TestServeAnswersShutdownThenExit checks shutdown returns null and the exit
// notification ends the loop at exit code 0 (serve returns nil).
func TestServeAnswersShutdownThenExit(t *testing.T) {
	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, request(2, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))
	// A message after exit must never be read, so append a would-be method
	// that would otherwise produce a response.
	in.Write(frameBytes(t, request(3, "textDocument/documentSymbol", map[string]any{})))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	if len(frames) != 2 {
		t.Fatalf("frames = %d, want 2 (initialize, shutdown): %v", len(frames), frames)
	}
	shutdown := findResponse(t, frames, 2)
	if shutdown == nil {
		t.Fatalf("no shutdown response")
	}
	if _, present := shutdown["result"]; !present {
		t.Fatalf("shutdown response has no result field: %v", shutdown)
	}
	if shutdown["result"] != nil {
		t.Fatalf("shutdown result = %v, want null", shutdown["result"])
	}
}

// TestDecodeFrameRejectsBatch checks a JSON array body is refused.
func TestDecodeFrameRejectsBatch(t *testing.T) {
	_, rejection := decodeFrame([]byte(`[{"jsonrpc":"2.0","id":1,"method":"initialize"}]`))
	if rejection == nil || rejection.Error == nil || rejection.Error.Code != -32600 {
		t.Fatalf("batch body was not rejected with -32600: %v", rejection)
	}
}

// TestDecodeFrameMalformedNotificationIgnored checks a notification that fails
// the envelope is dropped without a reply.
func TestDecodeFrameMalformedNotificationIgnored(t *testing.T) {
	requests, rejection := decodeFrame([]byte(`{"jsonrpc":"1.0","method":"textDocument/didOpen"}`))
	if rejection != nil {
		t.Fatalf("malformed notification produced a reply: %v", rejection)
	}
	if len(requests) != 0 {
		t.Fatalf("malformed notification produced requests: %v", requests)
	}
}

// TestDecodeFrameRejectsNullID checks an id of null is refused (-32600), as LSP
// forbids a null id.
func TestDecodeFrameRejectsNullID(t *testing.T) {
	_, rejection := decodeFrame([]byte(`{"jsonrpc":"2.0","id":null,"method":"initialize"}`))
	if rejection == nil || rejection.Error == nil || rejection.Error.Code != -32600 {
		t.Fatalf("null id was not rejected: %v", rejection)
	}
}

// TestDecodeFrameValidRequest checks a well-formed request is decoded.
func TestDecodeFrameValidRequest(t *testing.T) {
	requests, rejection := decodeFrame([]byte(`{"jsonrpc":"2.0","id":7,"method":"initialize"}`))
	if rejection != nil {
		t.Fatalf("valid request rejected: %v", rejection)
	}
	if len(requests) != 1 || requests[0].Method != "initialize" {
		t.Fatalf("requests = %v", requests)
	}
	if string(requests[0].ID) != "7" {
		t.Fatalf("id = %s, want 7", requests[0].ID)
	}
}

var _ = json.Marshal
