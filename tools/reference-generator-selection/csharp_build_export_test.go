package generatorselection

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// 下流の消費者（artifact-store・target-profile）は、選抜が記録した BinaryDigest と
// 自分がビルドした assembly のdigestを照合する。したがって公開したビルド入口が
// 選抜と同一byteを再現することを、ここで固定する。ここが崩れると、消費者は
// 正しい候補を「digest不一致」で拒否する。
func TestCompiledCSharpCandidateReproducesTheSelectionDigest(t *testing.T) {
	findDotNetOrSkip(t)
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	generated, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-template"))
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed || len(receipt.Qualified) != 1 || receipt.Qualified[0] != "csharp-template" {
		t.Fatalf("the csharp candidate was not selected: %+v", receipt)
	}
	selected := receipt.Candidates[0]
	if selected.BinaryDigest == "" {
		t.Fatalf("the selection recorded no binary digest: %+v", selected)
	}

	declared := generated.Manifest.Source
	verified, err := os.ReadFile(filepath.Join(candidates, "csharp-template", declared))
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "artifact")
	assemblyPath, err := CompileCSharpCandidate(context.Background(), filepath.Join(candidates, "csharp-template"), declared, verified, outDir)
	if err != nil {
		t.Fatal(err)
	}
	assembly, err := os.ReadFile(assemblyPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := digest(assembly); got != selected.BinaryDigest {
		t.Fatalf("the exported build produced %s; the selection recorded %s", got, selected.BinaryDigest)
	}
	if _, err := os.Stat(filepath.Join(outDir, CSharpRuntimeConfigFileName)); err != nil {
		t.Fatalf("the runtime configuration was not written: %v", err)
	}
}

// toolchainが無い環境では、公開入口は「runtime unavailable」を返す。成功へ丸めて
// 空の assembly を返さないことを固定する。
func TestCompiledCSharpCandidateReportsAMissingRuntime(t *testing.T) {
	t.Setenv("PATH", "")
	if _, err := CompileCSharpCandidate(context.Background(), t.TempDir(), "Program.cs", []byte("x"), t.TempDir()); err == nil {
		t.Fatal("a missing dotnet runtime was treated as success")
	} else if !containsRuntimeUnavailable(err) {
		t.Fatalf("the error does not say the runtime is unavailable: %v", err)
	}
}

func containsRuntimeUnavailable(err error) bool {
	return err != nil && len(err.Error()) >= len("runtime unavailable") &&
		(err.Error()[:len("runtime unavailable")] == "runtime unavailable")
}
