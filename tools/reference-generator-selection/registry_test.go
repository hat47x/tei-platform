package generatorselection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func registryPaths(t *testing.T) (workspaceDir, contract, fixtures, candidates, registry string) {
	t.Helper()
	workspaceDir, contract, fixtures, candidates = paths(t)
	registry = filepath.Join(repoRoot(t), "tools", "reference-generator-selection", "testdata", "registry.json")
	return
}

func TestRegistryResolvesActiveAndRejectsRevoked(t *testing.T) {
	_, contract, _, _, registryPath := registryPaths(t)
	registry, err := LoadRegistry(registryPath, contract)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := ActiveEntry(registry, "template")
	if err != nil || entry.Version != "1" || entry.Status != RegistryActive {
		t.Fatalf("active entry was not resolved: %+v %v", entry, err)
	}
	if _, err := ActiveEntry(registry, "dangerous"); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("revoked generator was not rejected: %v", err)
	}
	if _, err := ActiveEntry(registry, "missing"); err == nil {
		t.Fatal("missing generator was resolved")
	}
}

func TestSelectionWithRegistryRejectsRevokedCandidate(t *testing.T) {
	workspaceDir, contract, fixtures, candidates, registryPath := registryPaths(t)
	receipt, err := SelectWithRegistry(context.Background(), workspaceDir, contract, fixtures, candidates, registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed {
		t.Fatalf("registry selection did not qualify any candidate: %+v", receipt)
	}
	qualified := map[string]bool{}
	for _, id := range receipt.Qualified {
		qualified[id] = true
	}
	if !qualified["template"] || !qualified["alternative"] || qualified["dangerous"] {
		t.Fatalf("unexpected qualified set: %+v", receipt.Qualified)
	}
	for _, candidate := range receipt.Candidates {
		if candidate.ID == "dangerous" && !strings.Contains(candidate.RejectReason, "revoked") {
			t.Fatalf("revoked candidate was not rejected by the registry: %+v", candidate)
		}
	}
}

func TestRegistrySourceDigestMismatchIsRejected(t *testing.T) {
	workspaceDir, contract, fixtures, candidates, registryPath := registryPaths(t)
	raw, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	var registry Registry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	for i := range registry.Entries {
		if registry.Entries[i].ID == "template" {
			registry.Entries[i].SourceDigest = "sha256:" + strings.Repeat("0", 64)
		}
	}
	changed, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	changedPath := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(changedPath, append(changed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := SelectWithRegistry(context.Background(), workspaceDir, contract, fixtures, candidates, changedPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range receipt.Candidates {
		if candidate.ID == "template" {
			if candidate.Passed || !strings.Contains(candidate.RejectReason, "source digest mismatch") {
				t.Fatalf("registry source digest mismatch was not rejected: %+v", candidate)
			}
			return
		}
	}
	t.Fatal("template candidate was not evaluated")
}

func TestRegistryDuplicateEntryIsRejected(t *testing.T) {
	_, contract, _, _, registryPath := registryPaths(t)
	raw, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	var registry Registry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	registry.Entries = append(registry.Entries, registry.Entries[0])
	changed, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	changedPath := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(changedPath, append(changed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRegistry(changedPath, contract); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate registry entry was accepted: %v", err)
	}
}

func TestRegistryContractDigestMismatchIsRejected(t *testing.T) {
	_, contract, _, _, registryPath := registryPaths(t)
	raw, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	var registry Registry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	registry.ContractDigest = "sha256:" + strings.Repeat("0", 64)
	changed, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	changedPath := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(changedPath, append(changed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRegistry(changedPath, contract); err == nil || !strings.Contains(err.Error(), "contract digest") {
		t.Fatalf("contract digest mismatch was accepted: %v", err)
	}
}

func TestRegistryAndTemplateUseTheAcceptedSelectionContract(t *testing.T) {
	_, contractPath, fixturePath, _ := paths(t)
	var contract Contract
	raw, err := readJSON(contractPath, &contract)
	if err != nil {
		t.Fatal(err)
	}
	var fixture Fixture
	if _, err := readJSON(fixturePath, &fixture); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	candidate, err := Generate(contractPath, "template", filepath.Join(root, "generated"))
	if err != nil {
		t.Fatal(err)
	}
	registryDoc := Registry{
		Schema: RegistrySchemaV0, ContractID: contract.ID, ContractVersion: contract.Version,
		ContractDigest: digest(raw), Entries: []RegistryEntry{{
			ID: candidate.Manifest.ID, Version: "1", Status: RegistryActive, SourceDigest: candidate.SourceDigest,
		}},
	}
	registryBytes, err := json.Marshal(registryDoc)
	if err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(root, "registry.json")
	if err := os.WriteFile(registryPath, registryBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	// Treat the original path as unavailable after loading the contract.
	selection := selectionContract{
		path:     filepath.Join(root, "unavailable-contract.json"),
		contract: contract,
		digest:   digest(raw),
	}
	registry, err := loadRegistryForContract(registryPath, selection.path, selection.contract, selection.digest)
	if err != nil {
		t.Fatalf("cannot resolve registry from the accepted contract: %v", err)
	}
	receipt, err := evaluateCandidate(context.Background(), candidate.Path, fixture, selection, &registry, nil, ExecutionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed || receipt.Generator == nil || receipt.Generator.ContractDigest != selection.digest {
		t.Fatalf("fixed candidate passed=%v, provenance=%+v, reason=%q", receipt.Passed, receipt.Generator, receipt.RejectReason)
	}
}

func TestRegistryV2BindsGoBuildSources(t *testing.T) {
	// This qualification must exercise the actual runtimes in Linux CI.
	// Local environments without optional runtimes can still skip those cases.
	requireRuntimes := os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("RUNNER_OS") == "Linux"
	workspaceDir, contractPath, fixtures, _ := paths(t)
	var contract Contract
	contractBytes, err := readJSON(contractPath, &contract)
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		language string
		strategy string
	}{
		{LanguageGo, "template"},
		{LanguageWasm, "wasm-template"},
		{LanguageWasi, "wasi-template"},
	} {
		t.Run(variant.language, func(t *testing.T) {
			switch variant.language {
			case LanguageWasm:
				if _, _, _, ok := resolveWasmRuntime(); !ok {
					if requireRuntimes {
						t.Fatal("Node or the Go WASM runtime is unavailable")
					}
					t.Skip("Node or the Go WASM runtime is unavailable")
				}
			case LanguageWasi:
				if _, _, ok := resolveWasiRuntime(); !ok {
					if requireRuntimes {
						t.Fatal("Node is unavailable")
					}
					t.Skip("Node is unavailable")
				}
			}

			root := t.TempDir()
			candidates := filepath.Join(root, "candidates")
			dir := filepath.Join(candidates, variant.strategy)
			generated, err := GenerateVersion(contractPath, variant.strategy, "1", dir)
			if err != nil {
				t.Fatal(err)
			}
			manifest := generated.Manifest
			entryPath := filepath.Join(dir, "entry.go")
			if err := os.Rename(filepath.Join(dir, manifest.Source), entryPath); err != nil {
				t.Fatal(err)
			}
			manifest.Source = "entry.go"
			write := func(path string, data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			writeJSON := func(path string, data any) {
				t.Helper()
				raw, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				write(path, raw)
			}
			writeJSON(filepath.Join(dir, "candidate.json"), manifest)
			const support = "package main\n\n// edition A\n"
			pins := []GoBuildSource{
				{Path: "entry.go", Digest: manifest.SourceDigest},
				{Path: "support.go", Digest: digest([]byte(support))},
			}
			supportPath := filepath.Join(dir, "support.go")
			write(supportPath, []byte(support))
			registry := filepath.Join(root, "registry.json")
			writeJSON(registry, Registry{
				Schema: RegistrySchemaV2, ContractID: contract.ID, ContractVersion: contract.Version,
				ContractDigest: digest(contractBytes),
				Entries: []RegistryEntry{{ID: manifest.ID, Version: manifest.Version, Status: RegistryActive,
					Language: variant.language, SourceDigest: manifest.SourceDigest, GoSourceFiles: pins}},
			})
			selectOne := func() CandidateReceipt {
				t.Helper()
				receipt, err := SelectWithRegistry(context.Background(), workspaceDir, contractPath, fixtures, candidates, registry)
				if err != nil {
					t.Fatal(err)
				}
				if len(receipt.Candidates) != 1 {
					t.Fatalf("expected one result, got %+v", receipt)
				}
				return receipt.Candidates[0]
			}
			first := selectOne()
			if !first.Passed || first.BuildEvidence == nil || !slices.Equal(first.BuildEvidence.GoSourceFiles, pins) {
				t.Fatalf("registered sources did not qualify: %+v", first)
			}
			assertStatus := func(status string) {
				t.Helper()
				report, err := Reconcile(registry, contractPath, candidates)
				if err != nil {
					t.Fatal(err)
				}
				if len(report.Candidates) != 1 || report.Candidates[0].Status != status || report.Passed != (status == ReconcileCurrent) {
					t.Fatalf("registry inspection = %+v, want %q", report, status)
				}
			}
			assertStatus(ReconcileCurrent)
			assertMismatch := func() {
				t.Helper()
				assertStatus(ReconcileStaleSource)
				second := selectOne()
				if second.Passed || second.BuildEvidence != nil || second.RejectReason != "registry Go source files do not match the staged build inputs" {
					t.Fatalf("mismatched sources reached build or produced the wrong decision: %+v", second)
				}
			}
			write(supportPath, []byte("package main\n\n// edition B\n"))
			assertMismatch()
			if variant.language == LanguageGo {
				write(supportPath, []byte(support))
				extraPath := filepath.Join(dir, "extra.go")
				write(extraPath, []byte("package main\n"))
				assertMismatch()
				if err := os.Remove(extraPath); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(supportPath, filepath.Join(dir, "renamed.go")); err != nil {
					t.Fatal(err)
				}
				assertMismatch()
				if err := os.Remove(filepath.Join(dir, "renamed.go")); err != nil {
					t.Fatal(err)
				}
				assertMismatch()
			}
			// Registration checks the shape of pins, not a candidate directory.
			// main.go retains the existing single-file precedence even when a
			// support file is present and has a matching registered digest.
			write(supportPath, []byte(support))
			if err := os.Rename(entryPath, filepath.Join(dir, "main.go")); err != nil {
				t.Fatal(err)
			}
			manifest.Source = "main.go"
			writeJSON(filepath.Join(dir, "candidate.json"), manifest)
			mainPin := GoBuildSource{Path: "main.go", Digest: manifest.SourceDigest}
			writePins := func(pins []GoBuildSource) {
				t.Helper()
				writeJSON(registry, Registry{
					Schema: RegistrySchemaV2, ContractID: contract.ID, ContractVersion: contract.Version,
					ContractDigest: digest(contractBytes),
					Entries: []RegistryEntry{{ID: manifest.ID, Version: manifest.Version, Status: RegistryActive,
						Language: variant.language, SourceDigest: manifest.SourceDigest, GoSourceFiles: pins}},
				})
			}
			writePins([]GoBuildSource{mainPin, {Path: "support.go", Digest: digest([]byte(support))}})
			assertMismatch()
			writePins([]GoBuildSource{mainPin})
			assertStatus(ReconcileCurrent)
			legacy := selectOne()
			if !legacy.Passed || legacy.BuildEvidence == nil || !slices.Equal(legacy.BuildEvidence.GoSourceFiles, []GoBuildSource{mainPin}) {
				t.Fatalf("main.go single-file selection did not qualify: %+v", legacy)
			}
		})
	}
}

func TestRegistryV2ChecksSourceListShape(t *testing.T) {
	const goodDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	file := GoBuildSource{Path: "entry.go", Digest: goodDigest}
	for _, tc := range []struct {
		name     string
		schema   string
		language string
		pins     []GoBuildSource
	}{
		{"legacy format", RegistrySchemaV1, LanguageGo, []GoBuildSource{file}},
		{"missing pin", RegistrySchemaV2, LanguageGo, nil},
		{"unsupported language", RegistrySchemaV2, LanguagePython, []GoBuildSource{file}},
		{"nested path", RegistrySchemaV2, LanguageGo, []GoBuildSource{{Path: "pkg/entry.go", Digest: goodDigest}}},
		{"duplicate path", RegistrySchemaV2, LanguageGo, []GoBuildSource{file, file}},
		{"case ambiguity", RegistrySchemaV2, LanguageGo, []GoBuildSource{{Path: "Entry.go", Digest: goodDigest}, file}},
		{"out of order", RegistrySchemaV2, LanguageGo, []GoBuildSource{{Path: "support.go", Digest: goodDigest}, file}},
		{"invalid digest", RegistrySchemaV2, LanguageGo, []GoBuildSource{{Path: "entry.go", Digest: "unknown"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRegistryEntries(Registry{
				Schema: tc.schema,
				Entries: []RegistryEntry{{ID: "example", Version: "1", Status: RegistryActive,
					Language: tc.language, SourceDigest: goodDigest, GoSourceFiles: tc.pins}},
			})
			if err == nil {
				t.Fatal("invalid registration accepted")
			}
		})
	}
}

func TestRegistryV2RequiresTheDeclaredSourceInActiveBuildPins(t *testing.T) {
	declared := GoBuildSource{Path: "entry.go", Digest: digest([]byte("declared source"))}
	support := GoBuildSource{Path: "support.go", Digest: digest([]byte("support source"))}
	for _, language := range []string{LanguageGo, LanguageWasm, LanguageWasi} {
		t.Run(language, func(t *testing.T) {
			entry := RegistryEntry{
				ID: "example", Version: "1", Status: RegistryActive, Language: language,
				SourceDigest: declared.Digest, GoSourceFiles: []GoBuildSource{support},
			}
			registry := Registry{Schema: RegistrySchemaV2, Entries: []RegistryEntry{entry}}
			if err := validateRegistryEntries(registry); err == nil ||
				!strings.Contains(err.Error(), "goSourceFiles must include the declared sourceDigest") {
				t.Fatalf("unbound declared source: %v", err)
			}
			registry.Entries[0].GoSourceFiles = []GoBuildSource{declared, support}
			if err := validateRegistryEntries(registry); err != nil {
				t.Fatalf("declared source and support source: %v", err)
			}
		})
	}
}

func TestRegistryV2RetainsV1HistoryWithoutLanguage(t *testing.T) {
	_, contractPath, _, _, registryPath := registryPaths(t)
	registry, err := LoadRegistry(registryPath, contractPath)
	if err != nil {
		t.Fatal(err)
	}
	registry.Schema = RegistrySchemaV1
	source := digest([]byte("reference source"))
	registry.Entries = []RegistryEntry{
		{ID: "example", Version: "1", Status: RegistrySuperseded, SourceDigest: source},
		{ID: "example", Version: "2", Status: RegistryActive, SourceDigest: source, Supersedes: "1"},
		{ID: "retired", Version: "1", Status: RegistryRevoked, SourceDigest: source, Reason: "retired"},
	}
	if _, err := LoadRegistry(writeRegistry(t, registry), contractPath); err != nil {
		t.Fatalf("legacy registry: %v", err)
	}

	registry.Schema = RegistrySchemaV2
	registry.Entries[1].Language = LanguageGo
	registry.Entries[1].GoSourceFiles = []GoBuildSource{{Path: "entry.go", Digest: source}}
	upgraded, err := LoadRegistry(writeRegistry(t, registry), contractPath)
	if err != nil {
		t.Fatalf("v2 registry with legacy history: %v", err)
	}
	old, ok := Entry(upgraded, "example", "1")
	retired, retiredOK := Entry(upgraded, "retired", "1")
	active, err := ActiveEntry(upgraded, "example")
	if !ok || old.Status != RegistrySuperseded || old.Language != "" || old.GoSourceFiles != nil ||
		!retiredOK || retired.Status != RegistryRevoked || retired.Language != "" || retired.GoSourceFiles != nil ||
		err != nil || active.Version != "2" || active.Supersedes != "1" {
		t.Fatalf("upgrade changed registry history: old=%+v retired=%+v active=%+v err=%v", old, retired, active, err)
	}

	registry.Entries[1].Language = ""
	if _, err := LoadRegistry(writeRegistry(t, registry), contractPath); err == nil {
		t.Fatal("v2 accepted an active entry without its language")
	}
}
