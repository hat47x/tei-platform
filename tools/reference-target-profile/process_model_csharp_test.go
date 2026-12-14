package targetprofile

// .NET/C# 候補は one-shot の process model で実行できる。この試験は、その経路が
// 言語非依存の oneshot evidence を通ることと、選抜の10ケースがそのまま
// process model の case として記録されることを固定する。
//
// long-running の process model（probe binding と process_model の言語switch）は
// C# の long-running 候補を必要とする。その候補はこの参照実装に存在せず、設計も
// 要求していないため、この試験では扱わない（C# を long-running として受理しない
// ことも既存の default 分岐が担う）。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	generatorselection "tei/tools/reference-generator-selection"
)

func TestCSharpCandidateRunsUnderTheOneshotProcessModel(t *testing.T) {
	if _, _, available := generatorselection.CSharpRuntime(); !available {
		t.Skip("dotnet is not available")
	}
	workspace, contract, fixtures, _ := selectionPaths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := generatorselection.GenerateVersion(contract, "csharp-template", "1",
		filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}

	// desktop-replace は oneshot。profile の generatorId は Go の template を
	// 指しているので、選ぶ候補に合わせて差し替える（この試験が確かめたいのは
	// process model の経路であり、profile の generator 束縛ではない）。
	var profile Profile
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "tools", "reference-target-profile", "testdata", "desktop-replace.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	profile.GeneratorID = "csharp-template"
	changed, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(t.TempDir(), "desktop-csharp.json")
	if err := os.WriteFile(profilePath, append(changed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	receipt, err := Run(context.Background(), RunOptions{
		WorkspaceDir: workspace, ContractPath: contract, FixturePath: fixtures,
		CandidatesDir: candidates, ProfilePath: profilePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed {
		t.Fatalf("csharp candidate did not pass the oneshot profile: %+v", receipt)
	}
	if receipt.ProcessModel == nil {
		t.Fatalf("no process model evidence was recorded: %+v", receipt)
	}
	if receipt.ProcessModel.Mode != ProcessOneShot {
		t.Fatalf("process model mode=%q; want %q", receipt.ProcessModel.Mode, ProcessOneShot)
	}
	if !receipt.ProcessModel.Passed {
		t.Fatalf("process model evidence did not pass: %+v", receipt.ProcessModel)
	}
	if len(receipt.ProcessModel.Cases) != 10 {
		t.Fatalf("process model cases=%d; the fixed fixture has 10", len(receipt.ProcessModel.Cases))
	}
	for _, c := range receipt.ProcessModel.Cases {
		if !c.Passed {
			t.Fatalf("process model case %s did not pass: %+v", c.CaseID, c)
		}
	}
}
