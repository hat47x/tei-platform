package generatorselection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// findDotNetOrSkip skips a positive test when the machine cannot build a C#
// candidate at all. The skip names what is missing, so a skipped run is
// reported as unmeasured rather than as a pass: an environment without the
// toolchain is not evidence that the candidate works. The toolchain check is
// the same one the candidate's own build runs, so a skip here means the
// candidate would have been rejected as `runtime unavailable` — which
// TestUnavailableDotNetRuntimeIsNotSuccess covers without needing the
// toolchain.
func findDotNetOrSkip(t *testing.T) {
	t.Helper()
	dotnet, version, ok := findDotNet()
	if !ok {
		t.Skip("dotnet is not available")
	}
	if _, err := locateCSharpToolchain(dotnet); err != nil {
		t.Skipf("the dotnet SDK toolchain is incomplete (dotnet %s): %v", version, err)
	}
}

// TestCSharpTemplateIsSelectableは、JavaのTestJavaTemplateIsSelectableと同じ形の
// C#版である: 生成・選択・fixture一致・build証跡を一つの経路で確かめる。
func TestCSharpTemplateIsSelectable(t *testing.T) {
	findDotNetOrSkip(t)
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	generated, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-template"))
	if err != nil {
		t.Fatal(err)
	}
	if generated.Manifest.Language != LanguageCSharp || generated.Manifest.Source != "Program.cs" {
		t.Fatalf("unexpected csharp manifest: %+v", generated.Manifest)
	}
	sourceBytes, err := os.ReadFile(filepath.Join(generated.Path, "Program.cs"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sourceBytes), "TeiFailureKind") {
		t.Fatalf("the failure contract is not beside the candidate source")
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed || len(receipt.Qualified) != 1 || receipt.Qualified[0] != "csharp-template" {
		t.Fatalf("csharp candidate was not selected: %+v", receipt)
	}
	candidate := receipt.Candidates[0]
	if candidate.Language != LanguageCSharp || candidate.BinaryDigest == "" {
		t.Fatalf("csharp candidate was not recorded as a compiled artifact: %+v", candidate)
	}
	if candidate.Runtime == nil || !candidate.Runtime.Available || candidate.Runtime.Language != LanguageCSharp {
		t.Fatalf("csharp runtime evidence is missing: %+v", candidate.Runtime)
	}
	if candidate.BuildEvidence == nil || candidate.BuildEvidence.Reproducibility != "path-independent-twice" ||
		candidate.BuildEvidence.ReproducedDigest != candidate.BinaryDigest {
		t.Fatalf("csharp build reproducibility evidence is missing: %+v", candidate.BuildEvidence)
	}
	for _, result := range candidate.Results {
		if !result.Passed {
			t.Fatalf("csharp candidate failed fixture %s: %+v", result.CaseID, result)
		}
	}
}

// TestGoAndCSharpCandidatesProduceSameFixtureOutputsは、独立Expectedの照合である:
// C#候補の各fixtureの出力がGo候補と1件も違わないことを確かめる。C#だけが
// 通るfixture形を作らない——第二のfixture正本を作らないため。
func TestGoAndCSharpCandidatesProduceSameFixtureOutputs(t *testing.T) {
	findDotNetOrSkip(t)
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := GenerateVersion(contract, "template", "1", filepath.Join(candidates, "template")); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	qualified := map[string]bool{}
	for _, id := range receipt.Qualified {
		qualified[id] = true
	}
	if !qualified["template"] || !qualified["csharp-template"] {
		t.Fatalf("go and csharp candidates were not both qualified: %+v", receipt.Qualified)
	}
	results := map[string]map[string]Result{}
	for _, candidate := range receipt.Candidates {
		results[candidate.ID] = map[string]Result{}
		for _, result := range candidate.Results {
			results[candidate.ID][result.CaseID] = result.Got
		}
	}
	for caseID, goResult := range results["template"] {
		if csharpResult := results["csharp-template"][caseID]; csharpResult != goResult {
			t.Fatalf("case %s differs: go=%+v csharp=%+v", caseID, goResult, csharpResult)
		}
	}
}

// TestUnavailableDotNetRuntimeIsNotSuccessは、toolchain不在の環境で「.NET候補は
// 不合格」と表示することを固定する（java_test.goの同名試験と同じ形）。dotnetが
// 無い環境では、候補は成功へ丸められない。
func TestUnavailableDotNetRuntimeIsNotSuccess(t *testing.T) {
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Passed || len(receipt.Candidates) != 1 {
		t.Fatalf("missing dotnet was treated as success: %+v", receipt)
	}
	if !strings.Contains(receipt.Candidates[0].RejectReason, "runtime unavailable") {
		t.Fatalf("unexpected rejection reason: %q", receipt.Candidates[0].RejectReason)
	}
}

// NET-01の負例: 契約と違う入出力を持つC#実装は、選択で拒否され、拒否理由が
// fixture不一致ではなく契約不一致として読める。
func TestCSharpCandidateWithAWrongContractIsRejected(t *testing.T) {
	findDotNetOrSkip(t)
	workspaceDir, contract, fixtures, _ := paths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	// 正しい候補と、出力を1文字変えた候補を並べる。manifestのIDはstrategyから
	// 来るので、両方とも"csharp-template"になる。IDが衝突すると選抜は受け付け
	// ないため、wrong側は選抜の直前にIDだけを変える（生成自体は同じstrategyで
	// 行い、第二のstrategyを作らない）。
	if _, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-template")); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateVersion(contract, "csharp-template", "1", filepath.Join(candidates, "csharp-wrong")); err != nil {
		t.Fatal(err)
	}
	wrongSource := filepath.Join(candidates, "csharp-wrong", "Program.cs")
	raw, err := os.ReadFile(wrongSource)
	if err != nil {
		t.Fatal(err)
	}
	// state名を変える: 契約の語彙に無い出力は、fixtureの語彙とも合わない。
	// 生成済みsourceの中では state はC#の文字列リテラル（\"state\"）として
	// 書かれているので、エスケープを含む形で置き換える。
	altered := strings.Replace(string(raw), `state\":\"present\"`, `state\":\"ok\"`, 1)
	if altered == string(raw) {
		t.Skip("the template no longer contains the marker")
	}
	if err := os.WriteFile(wrongSource, []byte(altered), 0o644); err != nil {
		t.Fatal(err)
	}
	// NET-01: 出力を変えたsourceに、そのsourceのdigestを載せ直して選抜へ出す。
	// 選抜は「宣言したgeneratorと契約からの再生成」とsourceを比較するので、
	// 改変sourceは生成系不一致で拒否される。fixtureの結果列は空のまま——
	// 契約不一致がfixture不一致として表示されないことを、この形で確かめる。
	restampCSharpManifest(t, filepath.Join(candidates, "csharp-wrong", "candidate.json"), []byte(altered), "csharp-wrong")

	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	// NET-01の実測: 選抜は「宣言したgeneratorと契約からの再生成」と候補sourceを
	// 比較するので、改変sourceはfixture実行の前に生成系不一致で拒否される。
	// 拒否理由はfixtureの語彙を含まず、fixtureの結果列は空のまま——これが
	// 「契約不一致をfixture不一致として表示しない」の形である。receipt全体は
	// 正しい候補が1件だけqualifiedで渡る（wrongが混ざっても選抜は通る）。
	if !receipt.Passed {
		t.Fatalf("the selection itself failed: %+v", receipt)
	}
	if len(receipt.Qualified) != 1 || receipt.Qualified[0] != "csharp-template" {
		t.Fatalf("the correct candidate was not the only qualified one: %+v", receipt.Qualified)
	}
	foundWrong := false
	for _, candidate := range receipt.Candidates {
		if candidate.ID == "csharp-wrong" {
			foundWrong = true
			if candidate.Passed {
				t.Fatalf("the wrong candidate passed: %+v", candidate)
			}
			if candidate.RejectReason == "" {
				t.Fatalf("the wrong candidate carries no reject reason: %+v", candidate)
			}
			if len(candidate.Results) != 0 {
				t.Fatalf("the wrong candidate should be rejected before fixtures ran: %+v", candidate.Results)
			}
			if strings.Contains(candidate.RejectReason, "fixture") {
				t.Fatalf("a contract mismatch was displayed as a fixture mismatch: %q", candidate.RejectReason)
			}
		}
	}
	if !foundWrong {
		t.Fatalf("the wrong candidate is missing from the receipt: %+v", receipt.Candidates)
	}
}

// restampCSharpManifest recomputes the manifest's sourceDigest after a test
// altered the source, and replaces the id so two candidates generated from one
// strategy can sit side by side in a selection. The recomputed digest is what
// makes the rejection a generation-lineage mismatch — the selection compares
// the declared digest with its own regeneration — instead of the test's own
// fingerprint.
func restampCSharpManifest(t *testing.T, manifestPath string, altered []byte, id string) {
	t.Helper()
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["sourceDigest"] = digest(altered)
	if id != "" {
		manifest["id"] = id
	}
	updated, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(updated, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
