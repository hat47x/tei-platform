package main

import (
	"bytes"
	"testing"
)

// TestServeRefusesRequestsBeforeInitialize checks the LSP ordering rule: every
// request except initialize and exit must be refused with ServerNotInitialized
// (-32002) until the session is initialized. A server that answers normally
// lets a client believe its settings were read before the server saw them.
func TestServeRefusesRequestsBeforeInitialize(t *testing.T) {
	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": "file:///x.tei"},
		"position":     map[string]any{"line": 0, "character": 0},
	})))
	in.Write(frameBytes(t, request(2, "initialize", map[string]any{})))
	in.Write(frameBytes(t, request(3, "shutdown", nil)))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())

	early := findResponse(t, frames, 1)
	if early == nil {
		t.Fatalf("no response for the pre-initialize request: %v", frames)
	}
	errObj, ok := early["error"].(map[string]any)
	if !ok {
		t.Fatalf("pre-initialize request got a result instead of an error: %v", early)
	}
	if code, _ := errObj["code"].(float64); code != -32002 {
		t.Fatalf("pre-initialize error code = %v, want -32002", errObj["code"])
	}
	// initialize itself must still succeed afterwards.
	init := findResponse(t, frames, 2)
	if init == nil {
		t.Fatalf("initialize got no response: %v", frames)
	}
	if _, hasErr := init["error"]; hasErr {
		t.Fatalf("initialize failed: %v", init)
	}
}

// TestServeAnswersUnknownMethodWithMethodNotFound checks an unknown request is
// answered with -32601 instead of a crash or a silent hang.
func TestServeAnswersUnknownMethodWithMethodNotFound(t *testing.T) {
	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, request(2, "textDocument/thisDoesNotExist", map[string]any{})))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	unknown := findResponse(t, frames, 2)
	if unknown == nil {
		t.Fatalf("no response for the unknown method")
	}
	errObj, ok := unknown["error"].(map[string]any)
	if !ok {
		t.Fatalf("unknown method got a result instead of an error: %v", unknown)
	}
	if code, _ := errObj["code"].(float64); code != -32601 {
		t.Fatalf("unknown method error code = %v, want -32601", errObj["code"])
	}
}

// TestServeIgnoresUnknownNotifications checks an unknown notification (for
// example workspace/didChangeConfiguration) produces no reply at all.
func TestServeIgnoresUnknownNotifications(t *testing.T) {
	var in bytes.Buffer
	in.Write(frameBytes(t, request(1, "initialize", map[string]any{})))
	in.Write(frameBytes(t, notify("workspace/didChangeConfiguration", map[string]any{
		"settings": map[string]any{},
	})))
	in.Write(frameBytes(t, notify("$/cancelRequest", map[string]any{"id": 99})))
	in.Write(frameBytes(t, notify("exit", nil)))

	var out bytes.Buffer
	if err := serve(&in, &out, workspaceRoot(t)); err != nil {
		t.Fatalf("serve: %v", err)
	}
	frames := readFrames(t, out.Bytes())
	// Only the initialize response; the two notifications are silent.
	if len(frames) != 1 {
		t.Fatalf("frames = %d, want 1 (initialize only): %v", len(frames), frames)
	}
}
