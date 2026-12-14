package targetprofile

// C# の常駐probeが、dotnet の無い環境で「runtime unavailable」を報告し、成功へ
// 丸めないことを固定する。常駐probeの経路は、選抜receiptを読んでから toolchain を
// 引くので、receipt と候補directoryだけ用意して probe を直接呼ぶ。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	generatorselection "tei/tools/reference-generator-selection"
)

func TestCSharpLongRunningProbeReportsAMissingRuntime(t *testing.T) {
	_, contract, fixtures, _ := selectionPaths(t)
	candidates := filepath.Join(t.TempDir(), "candidates")
	if _, err := generatorselection.GenerateVersion(contract, "csharp-long-running-template", "1",
		filepath.Join(candidates, "csharp-long-running-template")); err != nil {
		t.Fatal(err)
	}
	rawManifest, err := os.ReadFile(filepath.Join(candidates, "csharp-long-running-template", "candidate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest generatorselection.CandidateManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}

	profile := Profile{
		Schema: "tei.reference.target-profile/v0", ID: "server", Version: "1",
		ProcessModel: ProcessLongRunning, Storage: "filesystem", Network: "allowed", Update: "rolling",
		MemoryLimitBytes: 67108864, Observability: []string{"stdout", "exit-code"},
		GeneratorID: "csharp-long-running-template",
	}
	selection := generatorselection.Receipt{
		Passed:    true,
		Qualified: []string{"csharp-long-running-template"},
		Candidates: []generatorselection.CandidateReceipt{{
			ID:           "csharp-long-running-template",
			Language:     generatorselection.LanguageCSharp,
			SourceDigest: manifest.SourceDigest,
			BinaryDigest: "sha256:placeholder",
			Passed:       true,
		}},
	}

	t.Setenv("PATH", "")
	evidence := enforceProcessModel(context.Background(), profile, RunOptions{CandidatesDir: candidates, FixturePath: fixtures}, selection)
	if evidence == nil {
		t.Fatal("no process model evidence was returned")
	}
	if evidence.Passed {
		t.Fatalf("a missing dotnet runtime was treated as a passing probe: %+v", evidence)
	}
	if !strings.Contains(evidence.Reason, "runtime unavailable") {
		t.Fatalf("the refusal does not say the runtime is unavailable: %q", evidence.Reason)
	}
	if evidence.BinaryDigest != "" {
		t.Fatalf("a refused probe must not carry a binary digest: %+v", evidence)
	}
}
