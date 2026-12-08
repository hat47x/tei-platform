// Command reference-rule-c-generator lowers the Rules of one generation input
// to C99 with cemit, writes the emitted files, and records what happened as
// one receipt.
//
// It is the Rule→C counterpart of reference-rule-go-generator: the same
// authored Rules, a second realization, for targets that cannot run a Go
// binary — a microcontroller, an RTOS task, a gateway next to the sensors.
// cemit decides whether a Rule has a shape it can generate; the receipt
// records that decision, the files emitted, and the bindings that tie each C
// symbol to the Rule it came from.
//
//	reference-rule-c-generator -input INPUT.json -out OUTPUT_DIR -artifact-out RECEIPT.json
//
// Pass either -input with a cemit.Input JSON document or -workspace with the
// directory to load. The emitted .h and .c are written into
// OUTPUT_DIR. Standard output is one JSON object naming the receipt's digest.
// Exit 0 means a decision was observed and written, whether cemit generated
// or refused; exit 1 means none was.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/record"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
	"tei/tools/internal/outputpath"
)

// ReceiptSchema names the receipt this command writes.
const ReceiptSchema = "tei.reference.rule-c-generation/v0"

// Receipt is the observation of one cemit generation.
type Receipt struct {
	Schema string `json:"schema"`
	// Outcome is "generated" when cemit emitted files and "refused" when it
	// returned diagnostics instead.
	Outcome     string       `json:"outcome"`
	InputDigest string       `json:"inputDigest"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	// Files maps each emitted path to the SHA-256 of its content.
	Files map[string]string `json:"files,omitempty"`
	// Trace ties each generated symbol to the Rule it came from.
	Trace []record.TraceLine `json:"trace,omitempty"`
	// Bindings carry the Attribute numbering the reader callback receives.
	Bindings []cemit.Binding `json:"bindings,omitempty"`
	// Attributes are the numbered Attributes the reader is asked about.
	Attributes []cemit.Attribute `json:"attributes,omitempty"`
	// Scale is the decimal scale the bundle was generated at.
	Scale uint8 `json:"scale"`
}

// Diagnostic is one cemit refusal.
type Diagnostic struct {
	Code    string `json:"code"`
	Element string `json:"element,omitempty"`
	Message string `json:"message"`
	Fixer   string `json:"fixer,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("reference-rule-c-generator", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inputPath := fs.String("input", "", "cemit.Input JSON document")
	workspaceDir := fs.String("workspace", "", "Workspace directory to lower")
	outDir := fs.String("out", "", "directory the emitted files are written into (required)")
	artifactOut := fs.String("artifact-out", "", "receipt path (required)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if (*inputPath == "") == (*workspaceDir == "") || *outDir == "" || *artifactOut == "" {
		fmt.Fprintln(stderr, "exactly one of -input and -workspace, plus -out and -artifact-out, is required")
		return 2
	}
	input, raw, err := readGenerationInput(*inputPath, *workspaceDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	receipt, files := generate(input, raw)
	// The files are written before the receipt, so a receipt on disk says the
	// files it names are there too.
	if receipt.Outcome == "generated" {
		for _, file := range files {
			path := filepath.Join(*outDir, filepath.FromSlash(file.Path))
			collision, err := outputpath.SameFile(*artifactOut, path)
			if err != nil {
				fmt.Fprintln(stderr, "resolve receipt and generated file destinations:", err)
				return 1
			}
			if collision {
				fmt.Fprintf(stderr, "receipt path overlaps generated file %q\n", file.Path)
				return 1
			}
		}
		if err := writeFiles(*outDir, files); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	body, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	body = append(body, '\n')
	if err := os.MkdirAll(filepath.Dir(*artifactOut), 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.WriteFile(*artifactOut, body, 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	// The report a driver reads: the digest of the bytes this process wrote,
	// which it cross-checks against the disk.
	sum := sha256.Sum256(body)
	report, err := json.Marshal(struct {
		SchemaVersion  string `json:"schemaVersion"`
		ArtifactDigest string `json:"artifactDigest"`
		Outcome        string `json:"outcome"`
	}{ReceiptSchema, "sha256:" + hex.EncodeToString(sum[:]), receipt.Outcome})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, string(report))
	return 0
}

func readGenerationInput(inputPath, workspaceDir string) (cemit.Input, []byte, error) {
	if workspaceDir != "" {
		loaded, err := workspace.Load(workspaceDir)
		if err != nil {
			return cemit.Input{}, nil, fmt.Errorf("load Workspace: %w", err)
		}
		input, err := workspaceinput.PrepareC(loaded, "", 0)
		if err != nil {
			return cemit.Input{}, nil, fmt.Errorf("prepare Workspace rules: %w", err)
		}
		raw, err := json.Marshal(input)
		return input, raw, err
	}
	raw, err := os.ReadFile(inputPath)
	if err != nil {
		return cemit.Input{}, nil, err
	}
	var input cemit.Input
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return cemit.Input{}, nil, fmt.Errorf("read the generation input: %w", err)
	}
	return input, raw, nil
}

func generate(input cemit.Input, raw []byte) (Receipt, []record.FileContent) {
	sum := sha256.Sum256(raw)
	receipt := Receipt{Schema: ReceiptSchema, InputDigest: "sha256:" + hex.EncodeToString(sum[:]), Scale: input.Scale}
	out := cemit.Emit(input)
	if len(out.Diagnostics) > 0 {
		receipt.Outcome = "refused"
		for _, d := range out.Diagnostics {
			receipt.Diagnostics = append(receipt.Diagnostics, Diagnostic{Code: d.Code, Element: string(d.Element), Message: d.Message, Fixer: d.Fixer})
		}
		sort.SliceStable(receipt.Diagnostics, func(i, j int) bool { return receipt.Diagnostics[i].Element < receipt.Diagnostics[j].Element })
		return receipt, nil
	}
	receipt.Outcome = "generated"
	receipt.Files = map[string]string{}
	files := make([]record.FileContent, 0, len(out.Files))
	for _, file := range out.Files {
		fileSum := sha256.Sum256(file.Content)
		receipt.Files[file.Path] = "sha256:" + hex.EncodeToString(fileSum[:])
		files = append(files, record.FileContent{Path: file.Path, Content: file.Content})
	}
	receipt.Trace = out.Trace
	receipt.Bindings = out.Bindings
	receipt.Attributes = out.Attributes
	return receipt, files
}

// writeFiles writes the emitted files into dir, creating it when needed.
func writeFiles(dir string, files []record.FileContent) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, file := range files {
		path := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}
