package generatorselection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func metaOptions(t *testing.T, out string) MetaOptions {
	t.Helper()
	_, contract, _, _ := paths(t)
	base := filepath.Join(repoRoot(t), "tools", "reference-generator-selection", "testdata")
	return MetaOptions{
		ID: "meta-template", Provider: "recorded-fixture", Model: "meta-fixture-v0",
		ContractPath:        contract,
		GeneratorSourcePath: filepath.Join(base, "meta", "generator.go"),
		PromptPath:          filepath.Join(base, "generation", "prompt.txt"),
		ContextPath:         filepath.Join(base, "generation", "context.json"),
		OutDir:              out, Timeout: 2 * time.Minute,
	}
}

func TestMetaGeneratorCreatesSelectableCandidate(t *testing.T) {
	workspaceDir, contract, fixtures, _ := paths(t)
	root := t.TempDir()
	out := filepath.Join(root, "meta-template")
	manifest, err := GenerateWithMetaGenerator(context.Background(), metaOptions(t, out))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Lineage == nil || manifest.Lineage.Depth != 1 || manifest.Lineage.GeneratorSource != "generator.go" {
		t.Fatalf("unexpected lineage: %+v", manifest.Lineage)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, root)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed || len(receipt.Qualified) != 1 || receipt.Qualified[0] != "meta-template" {
		t.Fatalf("meta candidate was not selected: %+v", receipt)
	}
	if receipt.Candidates[0].Lineage == nil || receipt.Candidates[0].Lineage.Depth != 1 {
		t.Fatalf("receipt lost lineage: %+v", receipt.Candidates[0])
	}
}

func TestMetaCandidateWithTamperedGeneratorSourceIsRejected(t *testing.T) {
	workspaceDir, contract, fixtures, _ := paths(t)
	root := t.TempDir()
	out := filepath.Join(root, "meta-template")
	if _, err := GenerateWithMetaGenerator(context.Background(), metaOptions(t, out)); err != nil {
		t.Fatal(err)
	}
	generatorPath := filepath.Join(out, "generator.go")
	content, err := os.ReadFile(generatorPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generatorPath, append(content, "\n// tampered\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, root)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Passed {
		t.Fatal("tampered generator source was accepted")
	}
	if !strings.Contains(receipt.Candidates[0].RejectReason, "generator source digest mismatch") {
		t.Fatalf("unexpected rejection reason: %q", receipt.Candidates[0].RejectReason)
	}
}

func TestMetaDepthTwoIsRejected(t *testing.T) {
	workspaceDir, contract, fixtures, _ := paths(t)
	root := t.TempDir()
	out := filepath.Join(root, "meta-template")
	if _, err := GenerateWithMetaGenerator(context.Background(), metaOptions(t, out)); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(out, "candidate.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest CandidateManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Lineage == nil {
		t.Fatal("manifest has no lineage")
	}
	manifest.Lineage.Depth = 2
	changed, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(changed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, root)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Passed || !strings.Contains(receipt.Candidates[0].RejectReason, "depth 2") {
		t.Fatalf("depth 2 was not rejected: %+v", receipt.Candidates[0])
	}
}

func TestMetaGeneratorAndReplayUseTheRecordedContractBytes(t *testing.T) {
	root := t.TempDir()
	opts := metaOptions(t, filepath.Join(root, "candidate"))
	contract, err := os.ReadFile(opts.ContractPath)
	if err != nil {
		t.Fatal(err)
	}
	// Deliberate whitespace verifies that the bytes were not re-encoded.
	contract = append(contract, ' ', '\n')
	opts.ContractPath = filepath.Join(root, "caller-contract.json")
	if err := os.WriteFile(opts.ContractPath, contract, 0o600); err != nil {
		t.Fatal(err)
	}
	opts.GeneratorSourcePath = filepath.Join(root, "digest-generator.go")
	const generator = `package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	path := flag.String("contract", "", "")
	flag.Parse()
	if filepath.Base(*path) != "contract.json" {
		panic("generator must receive its staged contract")
	}
	raw, err := os.ReadFile(*path)
	if err != nil {
		panic(err)
	}
	fmt.Printf("package main\n\n// contract sha256:%x\n", sha256.Sum256(raw))
}
`
	if err := os.WriteFile(opts.GeneratorSourcePath, []byte(generator), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, err := GenerateWithMetaGenerator(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.ReadFile(filepath.Join(opts.OutDir, manifest.Source))
	if err != nil {
		t.Fatal(err)
	}
	want := digest(contract)
	if manifest.Generation.ContractDigest != want || !strings.Contains(string(target), "// contract "+want) {
		t.Fatalf("recorded contract=%s, generated source=%s", manifest.Generation.ContractDigest, target)
	}
	if err := os.WriteFile(opts.ContractPath, []byte("later content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyLineage(context.Background(), opts.OutDir, manifest.Lineage, contract, target); err != nil {
		t.Fatalf("replay could not use the captured contract bytes: %v", err)
	}
}
