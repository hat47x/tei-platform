package generatorartifactstore

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	generatorselection "tei/tools/reference-generator-selection"
)

// .NET/C# 候補は選抜を通過するが、以前は store の許可言語集合に無く
// 「unsupported candidate language in this reference」で拒否されていた。
// この試験は、選抜 → 保存の経路が C# でも成立することを固定する。
//
// dotnet の toolchainが無い環境では、保存は runtime unavailable として不合格に
// なる（成功へ丸めない）。正例は toolchainのある環境でのみ走る。

func csharpStoreFixture(t *testing.T) (string, Receipt) {
	t.Helper()
	if _, _, available := generatorselection.CSharpRuntime(); !available {
		t.Skip("dotnet is not available")
	}
	workspace, contract, fixturesPath, _ := selectionPaths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := generatorselection.GenerateVersion(contract, "csharp-template", "1",
		filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}
	selection, err := generatorselection.Select(context.Background(), workspace, contract, fixturesPath, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !selection.Passed || len(selection.Candidates) != 1 || !selection.Candidates[0].Passed {
		t.Fatalf("csharp candidate did not pass selection: %+v", selection.Candidates)
	}
	raw, err := json.MarshalIndent(selection, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(t.TempDir(), "selection.json")
	if err := os.WriteFile(receiptPath, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	storeDir := filepath.Join(t.TempDir(), "store")
	put, err := Put(context.Background(), StoreOptions{
		ReceiptPath: receiptPath, CandidateID: selection.Candidates[0].ID,
		CandidatesDir: candidates, StoreDir: storeDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !put.Passed || put.ObjectPath == "" {
		t.Fatalf("csharp candidate was not stored: %+v", put)
	}
	return storeDir, put
}

// TestCSharpCandidateIsStoredは、C# 候補の assembly が保存され、選抜が記録した
// BinaryDigest と一致することを確かめる。
func TestCSharpCandidateIsStored(t *testing.T) {
	_, put := csharpStoreFixture(t)
	object := storedObject(t, put)
	artifactPath := filepath.Join(put.ObjectPath, "artifact")
	artifact, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	if digest(artifact) != object.BinaryDigest {
		t.Fatalf("stored artifact digest=%q; the object records %q", digest(artifact), object.BinaryDigest)
	}
	if object.Language != generatorselection.LanguageCSharp {
		t.Fatalf("stored object language=%q; want %q", object.Language, generatorselection.LanguageCSharp)
	}
}

// TestCSharpCandidateStoreReportsAMissingRuntimeは、dotnet の無い環境で保存が
// 成功として表示されないことを負例で固定する。
func TestCSharpCandidateStoreReportsAMissingRuntime(t *testing.T) {
	workspace, contract, fixturesPath, _ := selectionPaths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := generatorselection.GenerateVersion(contract, "csharp-template", "1",
		filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}
	selection, err := generatorselection.Select(context.Background(), workspace, contract, fixturesPath, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !selection.Passed || len(selection.Candidates) != 1 {
		t.Fatalf("csharp candidate did not pass selection: %+v", selection.Candidates)
	}
	raw, err := json.MarshalIndent(selection, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(t.TempDir(), "selection.json")
	if err := os.WriteFile(receiptPath, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	put, err := Put(context.Background(), StoreOptions{
		ReceiptPath: receiptPath, CandidateID: selection.Candidates[0].ID,
		CandidatesDir: candidates, StoreDir: filepath.Join(t.TempDir(), "store"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if put.Passed {
		t.Fatalf("a missing dotnet runtime was treated as a stored artifact: %+v", put)
	}
	if put.Reason == "" {
		t.Fatalf("the refusal carries no reason: %+v", put)
	}
}

// storedObject is defined by the Java class-set test in this package; keep the
// C# tests from depending on javac by declaring the helper reference here only
// when it is absent would change behaviour, so we rely on the existing one.
var _ = exec.LookPath
