// Command reference-rule-go-generator lowers the Rules of one generation input
// to Go with goemit and writes what happened as one receipt (#2831 M3).
//
// It is the Rule→Go generator a TEI Stage builds and then drives through
// `tei self-build`, so a Stage2 observation shows what the generator *that
// Stage built* does. goemit decides whether a positive Rule has a shape it can
// generate with the package it generated from reference/tei-rule-shape;
// the receipt records that decision and the files emitted, nothing else.
//
//	reference-rule-go-generator -input INPUT.json -artifact-out RECEIPT.json
//
// INPUT.json is a goemit.Input. Standard output is one JSON object naming the
// receipt's digest, the form `tei self-build` cross-checks. Exit 0 means a decision was observed and
// written, whether goemit generated or refused; exit 1 means none was.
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

	"tei/internal/codegen/goemit"
)

// ReceiptSchema names the receipt this command writes.
const ReceiptSchema = "tei.reference.rule-go-generation/v0"

// Receipt is the observation of one goemit generation.
type Receipt struct {
	Schema string `json:"schema"`
	// Outcome is "generated" when goemit emitted files and "refused" when it
	// returned diagnostics instead.
	Outcome     string       `json:"outcome"`
	InputDigest string       `json:"inputDigest"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	// Files maps each emitted path to the SHA-256 of its content.
	Files map[string]string `json:"files,omitempty"`
}

// Diagnostic is one goemit refusal.
type Diagnostic struct {
	Code    string `json:"code"`
	Element string `json:"element,omitempty"`
	Message string `json:"message"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("reference-rule-go-generator", flag.ContinueOnError)
	fs.SetOutput(stderr)
	inputPath := fs.String("input", "", "goemit.Input JSON (required)")
	artifactOut := fs.String("artifact-out", "", "receipt path (required)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *inputPath == "" || *artifactOut == "" {
		fmt.Fprintln(stderr, "-input and -artifact-out are required")
		return 2
	}
	receipt, err := Generate(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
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
	// The report a driver such as `tei self-build` reads: the digest of the
	// bytes this process wrote, which it cross-checks against the disk.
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

// Generate reads one goemit.Input and returns the receipt of lowering it.
func Generate(inputPath string) (Receipt, error) {
	raw, err := os.ReadFile(inputPath)
	if err != nil {
		return Receipt{}, err
	}
	var input goemit.Input
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return Receipt{}, fmt.Errorf("read the generation input: %w", err)
	}
	if len(input.Rules) == 0 {
		return Receipt{}, fmt.Errorf("the generation input names no Rule")
	}
	sum := sha256.Sum256(raw)
	receipt := Receipt{Schema: ReceiptSchema, InputDigest: "sha256:" + hex.EncodeToString(sum[:])}
	out := goemit.Emit(input)
	if len(out.Diagnostics) > 0 {
		receipt.Outcome = "refused"
		for _, d := range out.Diagnostics {
			receipt.Diagnostics = append(receipt.Diagnostics, Diagnostic{Code: d.Code, Element: string(d.Element), Message: d.Message})
		}
		sort.SliceStable(receipt.Diagnostics, func(i, j int) bool { return receipt.Diagnostics[i].Element < receipt.Diagnostics[j].Element })
		return receipt, nil
	}
	receipt.Outcome = "generated"
	receipt.Files = map[string]string{}
	for _, file := range out.Files {
		fileSum := sha256.Sum256(file.Content)
		receipt.Files[file.Path] = "sha256:" + hex.EncodeToString(fileSum[:])
	}
	return receipt, nil
}
