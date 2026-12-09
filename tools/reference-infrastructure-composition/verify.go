package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// verifyResult is the answer of one readback. Verified is false when the
// record is readable but one of the files it names is missing or has another
// digest; that is a content observation, not a refusal, and matches the
// repository's plugin-package-verify convention of separating "read the bytes"
// from "accept the content".
type verifyResult struct {
	Verified   bool         `json:"verified"`
	Record     Record       `json:"record"`
	Files      []VerifyFile `json:"files"`
	Mismatches []string     `json:"mismatches"`
	// Importer is the mapped subset read back through the importer for this
	// generator family. It is not a proof that the artifact means what the plan
	// said; it is the same category-only reading the import commands perform.
	Importer *verifyImporter `json:"importer,omitempty"`
}

// VerifyFile is one file the record names, read back from disk.
type VerifyFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Found  bool   `json:"found"`
}

// verifyImporter is the category-only reading of a generated artifact.
type verifyImporter struct {
	Format          string   `json:"format"`
	Assets          int      `json:"assets"`
	UnresolvedCodes []string `json:"unresolvedCodes"`
}

// verifyRecord reads one generation directory and compares it with its record.
func verifyRecord(outDir string) (verifyResult, error) {
	if outDir == "" {
		return verifyResult{}, refuse("VERIFY_OUTPUT_REQUIRED", "verify needs the directory a generate command wrote")
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "record.json"))
	if err != nil {
		return verifyResult{}, refuse("VERIFY_RECORD_UNREADABLE", "read record.json: %v", err)
	}
	var record Record
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&record); err != nil {
		return verifyResult{}, refuse("VERIFY_RECORD_UNREADABLE", "decode record.json: %v", err)
	}
	if record.Schema != RecordSchema {
		return verifyResult{}, refuse("VERIFY_RECORD_SCHEMA_UNKNOWN", "record schema is %q, want %q", record.Schema, RecordSchema)
	}
	result := verifyResult{Verified: true, Record: record, Mismatches: []string{}}
	for _, file := range record.Files {
		read, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(file.Path)))
		entry := VerifyFile{Path: file.Path, SHA256: file.SHA256}
		if err != nil {
			result.Verified = false
			result.Mismatches = append(result.Mismatches, "missing: "+file.Path)
			result.Files = append(result.Files, entry)
			continue
		}
		entry.Found = true
		if got := digestBytes(read); got != file.SHA256 {
			result.Verified = false
			result.Mismatches = append(result.Mismatches, fmt.Sprintf("digest mismatch: %s has %s", file.Path, got))
		}
		result.Files = append(result.Files, entry)
	}
	// Read the generated artifact back through the importer family the
	// generator names. This is the mapped subset only; the record's
	// NotEstablished list still says what the artifact does not establish.
	if importerID, ok := importerForGenerator(record.Generator); ok {
		if !result.Verified {
			// A missing or changed artifact is not re-read: the point of the
			// readback is to read the record's own bytes.
			return result, nil
		}
		importer, err := FindImporter(importerID)
		if err != nil {
			return result, nil
		}
		artifactPath := artifactPathForGenerator(record.Generator)
		read, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(artifactPath)))
		if err != nil {
			result.Mismatches = append(result.Mismatches, "importer artifact missing: "+artifactPath)
			result.Verified = false
			return result, nil
		}
		observation, err := importer.Read(read)
		if err != nil {
			result.Mismatches = append(result.Mismatches, "importer refused: "+err.Error())
			result.Verified = false
			return result, nil
		}
		codes := make([]string, 0, len(observation.Unresolved))
		for _, unresolved := range observation.Unresolved {
			codes = append(codes, unresolved.Code)
		}
		result.Importer = &verifyImporter{Format: importer.Format, Assets: len(observation.Assets), UnresolvedCodes: codes}
	}
	return result, nil
}

// importerForGenerator maps a generator to the importer that reads its artifact
// family. A generator without a matching importer is not read back.
func importerForGenerator(generator string) (string, bool) {
	switch generator {
	case "cloudformation":
		return "cloudformation", true
	case "terraform":
		return "terraform", true
	default:
		return "", false
	}
}

// artifactPathForGenerator names the file an importer reads for a generator.
func artifactPathForGenerator(generator string) string {
	switch generator {
	case "cloudformation":
		return "cloudformation/aws.template.json"
	case "terraform":
		return "terraform/main.tf"
	default:
		return ""
	}
}

// runVerify is the CLI entry for a readback. It writes nothing.
func runVerify(args []string) envelope {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	outDir := fs.String("out", "", "directory a generate command wrote")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("verify", refuse("INVALID_ARGUMENT", "%v", err))
	}
	result, err := verifyRecord(*outDir)
	if err != nil {
		return failEnvelope("verify", err)
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "verify", Result: result}
}
