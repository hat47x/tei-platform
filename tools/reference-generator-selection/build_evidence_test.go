package generatorselection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGoCandidateRecordsBuildEvidence(t *testing.T) {
	workspaceDir, contract, fixtures, candidates := paths(t)
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, candidate := range receipt.Candidates {
		if candidate.Language != LanguageGo {
			continue
		}
		checked++
		evidence := candidate.BuildEvidence
		if evidence == nil {
			t.Fatalf("%s has no build evidence", candidate.ID)
		}
		if evidence.Language != LanguageGo || evidence.Command == "" || evidence.Toolchain == "" {
			t.Fatalf("%s has incomplete build evidence: %+v", candidate.ID, evidence)
		}
		if evidence.GOOS == "" || evidence.GOARCH == "" {
			t.Fatalf("%s has no GOOS/GOARCH: %+v", candidate.ID, evidence)
		}
		if evidence.SourceDigest != candidate.SourceDigest {
			t.Fatalf("%s source digest does not match build evidence", candidate.ID)
		}
		if evidence.BinaryDigest != candidate.BinaryDigest {
			t.Fatalf("%s binary digest does not match build evidence", candidate.ID)
		}
		if evidence.Reproducibility != "path-independent-twice" {
			t.Fatalf("%s did not record a path-independent build: %+v", candidate.ID, evidence)
		}
		if evidence.ReproducedDigest != evidence.BinaryDigest {
			t.Fatalf("%s reproduced digest does not match: %+v", candidate.ID, evidence)
		}
		source, err := os.ReadFile(filepath.Join(candidates, candidate.ID, "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		want := buildInputDigest(source, evidence.Toolchain, evidence.GOOS, evidence.GOARCH, evidence.CGOEnabled, evidence.GOFLAGS)
		if evidence.BuildInputDigest != want {
			t.Fatalf("%s build input digest mismatch: %q want %q", candidate.ID, evidence.BuildInputDigest, want)
		}
	}
	if checked != len(receipt.Candidates) {
		t.Fatalf("expected %d Go candidates, checked %d", len(receipt.Candidates), checked)
	}
}

func TestGoBuildEvidenceBindsSecondarySource(t *testing.T) {
	workspaceDir, contract, fixtures, candidates := paths(t)
	entry, err := os.ReadFile(filepath.Join(candidates, "template", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "multiple")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest, err := json.Marshal(CandidateManifest{
		Schema: CandidateSchema, ID: "multiple", Origin: "handwritten", Source: "entry.go", SourceDigest: digest(entry),
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"candidate.json": manifest, "entry.go": entry} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	selectWithSupport := func(comment string) CandidateReceipt {
		t.Helper()
		support := []byte("package main\n\n// " + comment + "\n")
		if err := os.WriteFile(filepath.Join(dir, "support.go"), support, 0o600); err != nil {
			t.Fatal(err)
		}
		receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, root)
		if err != nil {
			t.Fatal(err)
		}
		if !receipt.Passed || len(receipt.Candidates) != 1 || receipt.Candidates[0].BuildEvidence == nil {
			t.Fatalf("expected one qualified multi-file candidate, got %+v", receipt)
		}
		candidate := receipt.Candidates[0]
		want := []GoBuildSource{
			{Path: "entry.go", Digest: digest(entry)},
			{Path: "support.go", Digest: digest(support)},
		}
		if !reflect.DeepEqual(candidate.BuildEvidence.GoSourceFiles, want) {
			t.Fatalf("staged Go sources = %+v, want %+v", candidate.BuildEvidence.GoSourceFiles, want)
		}
		return candidate
	}
	first := selectWithSupport("first edition")
	second := selectWithSupport("second edition")
	if first.SourceDigest != second.SourceDigest {
		t.Fatal("test changed the declared source")
	}
	if first.BuildEvidence.BuildInputDigest == second.BuildEvidence.BuildInputDigest {
		t.Fatal("changing a secondary source did not change the build input digest")
	}
}
