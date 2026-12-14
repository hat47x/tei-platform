package targetprofile

// C# の常駐（long-running）候補が、常駐probeの経路（probe binding → process model
// → 多重request）を通ることを固定する。単発経路の試験（process_model_csharp_test.go）
// とは別の過程である: 常駐probeは1 processへ全requestを送り、全responseを比較する。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	generatorselection "tei/tools/reference-generator-selection"
)

func TestCSharpLongRunningCandidatePassesTheLongRunningProbe(t *testing.T) {
	if _, _, available := generatorselection.CSharpRuntime(); !available {
		t.Skip("dotnet is not available")
	}
	workspace, contract, fixtures, _ := selectionPaths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := generatorselection.GenerateVersion(contract, "csharp-long-running-template", "1",
		filepath.Join(candidates, "csharp-long-running-template")); err != nil {
		t.Fatal(err)
	}

	// server profile は long-running。generatorId は Go の常駐候補を指しているので、
	// 選ぶ候補に合わせて差し替える（この試験が確かめるのは常駐probeの経路）。
	var profile Profile
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "tools", "reference-target-profile", "testdata", "server.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	profile.GeneratorID = "csharp-long-running-template"
	changed, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(t.TempDir(), "server-csharp.json")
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
		t.Fatalf("the C# long-running candidate did not pass the long-running profile: %+v", receipt)
	}
	model := receipt.ProcessModel
	if model == nil {
		t.Fatalf("no process model evidence was recorded: %+v", receipt)
	}
	if model.Mode != ProcessLongRunning {
		t.Fatalf("process model mode=%q; want %q", model.Mode, ProcessLongRunning)
	}
	if !model.Passed {
		t.Fatalf("the long-running probe did not pass: %+v", model)
	}
	// 常駐の意味: 1つのprocessへ全requestを送る。
	if model.Processes != 1 {
		t.Fatalf("processes=%d; a long-running probe must use one process", model.Processes)
	}
	if model.Requests != 10 || model.Responses != 10 {
		t.Fatalf("requests=%d responses=%d; the fixture has 10 cases", model.Requests, model.Responses)
	}
	if model.Binding != "source-and-binary-digest" {
		t.Fatalf("binding=%q; the probe must bind both source and assembly digests", model.Binding)
	}
	if model.Runtime == nil || model.Runtime.Language != generatorselection.LanguageCSharp || !model.Runtime.Available {
		t.Fatalf("runtime evidence=%+v; it must record the dotnet runtime", model.Runtime)
	}
	for _, c := range model.Cases {
		if !c.Passed {
			t.Fatalf("long-running case %s did not pass: %+v", c.CaseID, c)
		}
	}
}
