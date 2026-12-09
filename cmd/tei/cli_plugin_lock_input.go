package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/plugin"
)

// decodePluginLockFile reads a Plugin Lock, accepting both the bare lock object
// (`{"formatVersion": 2, ...}`) and the `tei.cli.plugin-lock/v0` envelope that
// `tei plugin-lock` writes (`{"schemaVersion": ..., "ok": true, "result": {...}}`).
//
// The CLI writes the envelope, so a pipeline must be able to feed that file
// straight back into -plugin-lock without an external `jq`/`python3` step
// (#3183). The shape is selected by the envelope markers `schemaVersion` or
// `result`, not by guessing a format version: a bare lock has neither, and an
// envelope carries its lock in `result`. A file with neither is decoded as a
// bare lock, so the existing "unsupported plugin lock format" message keeps
// naming the value it saw.
func decodePluginLockFile(path string) (plugin.Lock, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return plugin.Lock{}, err
	}
	return decodePluginLockBytes(path, raw)
}

func decodePluginLockBytes(path string, raw []byte) (plugin.Lock, error) {
	// Decode the top level once, both to choose the documented shape and to
	// refuse a second JSON document. json.Unmarshal rejects trailing values,
	// unlike a single Decoder.Decode call.
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return plugin.Lock{}, fmt.Errorf("%s: %w", path, err)
	}
	_, hasSchema := top["schemaVersion"]
	_, hasResult := top["result"]
	if !hasSchema && !hasResult {
		var lock plugin.Lock
		if err := json.Unmarshal(raw, &lock); err != nil {
			return plugin.Lock{}, fmt.Errorf("%s: %w", path, err)
		}
		return lock, nil
	}

	// The producer's envelope is transport metadata, not authority. Validate
	// it before unwrapping: a failed, wrong-version or wrong-mode envelope must
	// not silently become a successful lock (#6413). Unknown top-level fields
	// remain allowed for v0 additive compatibility.
	var envelope struct {
		SchemaVersion string          `json:"schemaVersion"`
		OK            bool            `json:"ok"`
		Mode          string          `json:"mode"`
		Result        json.RawMessage `json:"result"`
		Error         *cliFailure     `json:"error,omitempty"`
		Workspace     json.RawMessage `json:"workspace,omitempty"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return plugin.Lock{}, fmt.Errorf("%s: decode plugin-lock envelope: %w", path, err)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-lock/v0" {
		return plugin.Lock{}, fmt.Errorf("%s: plugin-lock envelope schemaVersion must be tei.cli.plugin-lock/v0", path)
	}
	if !envelope.OK || envelope.Error != nil {
		return plugin.Lock{}, fmt.Errorf("%s: plugin-lock envelope must be successful", path)
	}
	if envelope.Mode != "" && envelope.Mode != "environment" {
		return plugin.Lock{}, fmt.Errorf("%s: plugin-lock envelope mode must be empty or environment", path)
	}
	if len(envelope.Result) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Result), []byte("null")) {
		return plugin.Lock{}, fmt.Errorf("%s: plugin-lock envelope must contain a non-null result", path)
	}
	var lock plugin.Lock
	if err := json.Unmarshal(envelope.Result, &lock); err != nil {
		return plugin.Lock{}, fmt.Errorf("%s: decode lock in result: %w", path, err)
	}
	return lock, nil
}
