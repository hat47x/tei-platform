package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeArtifacts writes the generated files and their record under one
// directory. The record is written last, after every file it names has been
// read back and digested, so a record on disk never names a file that is
// missing or different. A refusal before the record leaves a partial directory
// that no record claims; it never leaves a record that over-claims.
func writeArtifacts(outDir string, files []genFile, record Record) error {
	if outDir == "" {
		return refuse("GENERATION_OUTPUT_REQUIRED", "generation needs an output directory")
	}
	for _, f := range files {
		path := filepath.Join(outDir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return refuse("GENERATION_WRITE_FAILED", "create %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, f.Content, 0o644); err != nil {
			return refuse("GENERATION_WRITE_FAILED", "write %s: %v", path, err)
		}
	}
	for _, rf := range record.Files {
		path := filepath.Join(outDir, filepath.FromSlash(rf.Path))
		raw, err := os.ReadFile(path)
		if err != nil {
			return refuse("GENERATION_READBACK_FAILED", "read back %s: %v", rf.Path, err)
		}
		if got := digestBytes(raw); got != rf.SHA256 {
			return refuse("GENERATION_READBACK_MISMATCH",
				"read back %s has digest %s, the record says %s", rf.Path, got, rf.SHA256)
		}
	}
	recordRaw, err := canonicalJSON(record)
	if err != nil {
		return refuse("GENERATION_ENCODE_FAILED", "encode the generation record: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "record.json"), recordRaw, 0o644); err != nil {
		return refuse("GENERATION_WRITE_FAILED", "write record.json: %v", err)
	}
	return nil
}

// writeText writes one text output, creating its directory. An empty path is a
// refusal rather than a silent no-op.
func writeText(path, content string) error {
	if path == "" {
		return refuse("OUTPUT_PATH_REQUIRED", "an output path is required")
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return refuse("OUTPUT_WRITE_FAILED", "create %s: %v", dir, err)
		}
	}
	raw := []byte(content)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return refuse("OUTPUT_WRITE_FAILED", "write %s: %v", path, err)
	}
	return nil
}

// envelope is the CLI's one response shape. A refusal is an envelope with
// ok:false and a closed error code, not a stack trace on stderr.
type envelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Command       string `json:"command"`
	Result        any    `json:"result,omitempty"`
	Error         any    `json:"error,omitempty"`
}

// cliSchemaVersion is the identity of this CLI's response shape.
const cliSchemaVersion = "tei.cli.infrastructure-composition/v0"

// printEnvelope writes one JSON envelope to stdout.
func printEnvelope(env envelope) error {
	raw, err := canonicalJSON(env)
	if err != nil {
		return fmt.Errorf("encode the response envelope: %w", err)
	}
	_, err = os.Stdout.Write(raw)
	return err
}
