package generatorselection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C# の常駐（long-running）候補を選抜へ通す試験である。単発候補と同じ契約・同じ
// fixture・同じ独立Expectedを使い、常駐形だけが違う。生成物は NDJSON を EOFまで
// 読み、1 requestごとに1 JSONを返す。
func TestCSharpLongRunningTemplateIsSelectable(t *testing.T) {
	findDotNetOrSkip(t)
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	generated, err := GenerateVersion(contract, "csharp-long-running-template", "1",
		filepath.Join(candidates, "csharp-long-running-template"))
	if err != nil {
		t.Fatal(err)
	}
	if generated.Manifest.Language != LanguageCSharp || generated.Manifest.Source != "Program.cs" {
		t.Fatalf("unexpected csharp long-running manifest: %+v", generated.Manifest)
	}
	// 常駐形は単発形と別の候補identityを持つ（manifest.IDはstrategy名、
	// generator provenanceは別ID）。
	if generated.Manifest.ID != "csharp-long-running-template" {
		t.Fatalf("candidate id=%q; the long-running form must be identified apart from the one-shot form",
			generated.Manifest.ID)
	}
	if generated.Manifest.Generator == nil || generated.Manifest.Generator.ID != "line-amount-csharp-long-running-template" {
		t.Fatalf("generator provenance=%+v; the long-running generator needs its own id", generated.Manifest.Generator)
	}
	sourceBytes, err := os.ReadFile(filepath.Join(generated.Path, "Program.cs"))
	if err != nil {
		t.Fatal(err)
	}
	// 常駐形は読み続ける: 単発形のように一度だけ全部読んで終わらない。
	if !strings.Contains(string(sourceBytes), "while ((line = reader.ReadLine()) != null)") {
		t.Fatalf("the C# long-running source does not read request lines in a loop")
	}
	if strings.Contains(string(sourceBytes), "reader.ReadToEnd()") {
		t.Fatalf("the C# long-running source still suits only one request per process")
	}

	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed || len(receipt.Qualified) != 1 || receipt.Qualified[0] != "csharp-long-running-template" {
		t.Fatalf("the C# long-running candidate was not selected: %+v", receipt)
	}
	candidate := receipt.Candidates[0]
	if candidate.Language != LanguageCSharp || candidate.BinaryDigest == "" {
		t.Fatalf("the C# long-running candidate carries no compiled artifact: %+v", candidate)
	}
	if candidate.BuildEvidence == nil || candidate.BuildEvidence.Reproducibility != "path-independent-twice" ||
		candidate.BuildEvidence.ReproducedDigest != candidate.BinaryDigest {
		t.Fatalf("the C# long-running build evidence is missing: %+v", candidate.BuildEvidence)
	}
	if len(candidate.Results) != 10 {
		t.Fatalf("the C# long-running candidate answered %d cases; the fixture has 10", len(candidate.Results))
	}
	for _, result := range candidate.Results {
		if !result.Passed {
			t.Fatalf("the C# long-running candidate failed fixture %s: %+v", result.CaseID, result)
		}
	}
}
