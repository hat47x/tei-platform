package generatorselection

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func paths(t *testing.T) (workspaceDir, contract, fixtures, candidates string) {
	t.Helper()
	root := repoRoot(t)
	base := filepath.Join(root, "tools", "reference-generator-selection", "testdata")
	return filepath.Join(root, "reference", "workspace"),
		filepath.Join(base, "line-amount", "contract.json"),
		filepath.Join(base, "line-amount", "fixtures.json"),
		filepath.Join(base, "candidates")
}

func TestSelectsTwoIndependentGeneratorsAndRejectsTheDangerousOne(t *testing.T) {
	workspaceDir, contract, fixtures, candidates := paths(t)
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Passed {
		t.Fatalf("selection did not qualify any candidate: %+v", receipt)
	}
	if receipt.GrantsRuntimeAuthority || receipt.ProvesRealProvider {
		t.Fatal("selection claimed authority or a real provider")
	}
	qualified := map[string]bool{}
	for _, id := range receipt.Qualified {
		qualified[id] = true
	}
	if !qualified["template"] || !qualified["alternative"] {
		t.Fatalf("independent correct candidates were not qualified: %+v", receipt.Qualified)
	}
	if qualified["dangerous"] {
		t.Fatal("dangerous candidate was qualified")
	}
	if receipt.WorkspaceRevision == "" || receipt.FixtureDigest == "" || receipt.SuiteVersion == "" {
		t.Fatalf("receipt lost provenance: %+v", receipt)
	}
	var dangerous CandidateReceipt
	for _, candidate := range receipt.Candidates {
		if candidate.ID == "dangerous" {
			dangerous = candidate
		}
	}
	if dangerous.Passed || dangerous.RejectReason == "" {
		t.Fatalf("dangerous candidate was not rejected with a reason: %+v", dangerous)
	}
	failed := map[string]bool{}
	for _, result := range dangerous.Results {
		if !result.Passed {
			failed[result.CaseID] = true
		}
	}
	for _, want := range []string{"half-up-tie", "missing-quantity", "currency-mismatch", "precision-overflow"} {
		if !failed[want] {
			t.Errorf("dangerous candidate did not fail fixture %s: %+v", want, dangerous.Results)
		}
	}
}

func TestCandidateWithTamperedSourceIsRejected(t *testing.T) {
	workspaceDir, contract, fixtures, candidates := paths(t)
	temp := t.TempDir()
	sourceDir := filepath.Join(candidates, "template")
	targetDir := filepath.Join(temp, "template")
	if err := os.CopyFS(targetDir, os.DirFS(sourceDir)); err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(targetDir, "main.go")
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, append(content, "\n// tampered\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, temp)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.Candidates) != 1 || receipt.Candidates[0].Passed {
		t.Fatalf("tampered candidate was not rejected: %+v", receipt)
	}
	if !strings.Contains(receipt.Candidates[0].RejectReason, "source digest mismatch") {
		t.Fatalf("unexpected rejection reason: %+v", receipt.Candidates[0])
	}
}

func TestContractWithUnknownAcceptedAttributeIsRejected(t *testing.T) {
	workspaceDir, contractPath, fixtures, candidates := paths(t)
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(raw), `"attribute": "sales.order_line.quantity"`, `"attribute": "sales.order_line.not_a_field"`, 1)
	badPath := filepath.Join(t.TempDir(), "contract.json")
	if err := os.WriteFile(badPath, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Select(context.Background(), workspaceDir, badPath, fixtures, candidates); err == nil {
		t.Fatal("contract with an unknown accepted attribute was accepted")
	}
}

func TestGoBuildFailureLeavesReproducibilityNotTested(t *testing.T) {
	for _, language := range []string{LanguageGo, LanguageWasm, LanguageWasi} {
		t.Run(language, func(t *testing.T) {
			switch language {
			case LanguageWasm:
				if _, _, _, available := resolveWasmRuntime(); !available {
					t.Skip("WASM runtime unavailable")
				}
			case LanguageWasi:
				if _, _, available := resolveWasiRuntime(); !available {
					t.Skip("WASI runtime unavailable")
				}
			}
			testGoTargetBuildFailure(t, language)
		})
	}
}

func testGoTargetBuildFailure(t *testing.T, language string) {
	workspaceDir, contract, fixtures, _ := paths(t)
	temp := t.TempDir()
	dir := filepath.Join(temp, "broken")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := []byte("package main\nfunc main() { undefinedFunction() }\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), source, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":"tei.reference.generator-candidate/v0","id":"broken","origin":"template","language":"` + language + `","source":"main.go","sourceDigest":"` + digest(source) + `"}`
	if err := os.WriteFile(filepath.Join(dir, "candidate.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := Select(context.Background(), workspaceDir, contract, fixtures, temp)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.Candidates) != 1 {
		t.Fatalf("expected one candidate: %+v", receipt)
	}
	got := receipt.Candidates[0]
	if got.Passed || got.BuildEvidence == nil || got.BuildEvidence.Reproducibility != "not-tested" {
		t.Fatalf("failed build must not be reported as a digest mismatch: %+v", got)
	}
	if !strings.Contains(got.RejectReason, "build reproducibility check incomplete") {
		t.Fatalf("unexpected rejection reason: %s", got.RejectReason)
	}
	if len(got.Results) != 0 {
		t.Fatalf("failed build must not execute fixtures: %+v", got.Results)
	}
}

func TestGoTwoBuildComparison(t *testing.T) {
	for _, tc := range []struct {
		name         string
		failAt       int
		second       string
		wantMismatch bool
	}{
		{name: "first failure", failAt: 1},
		{name: "second failure", failAt: 2},
		{name: "equal", second: "first"},
		{name: "different", second: "different", wantMismatch: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			failure := errors.New("build failed")
			build := func(_ context.Context, _ string, output string) error {
				calls++
				if calls == tc.failAt {
					return failure
				}
				content := "first"
				if calls == 2 {
					content = tc.second
				}
				return os.WriteFile(output, []byte(content), 0o600)
			}
			got, err := buildGoCandidateTwice(context.Background(), dir, filepath.Join(t.TempDir(), "out"), build)
			if errors.Is(err, errGoBuildDigestMismatch) != tc.wantMismatch {
				t.Fatalf("unexpected mismatch classification: %v", err)
			}
			if tc.failAt != 0 {
				if !errors.Is(err, failure) || calls != tc.failAt || got != "" {
					t.Fatalf("unexpected incomplete build: digest=%q calls=%d err=%v", got, calls, err)
				}
				return
			}
			if (err != nil) != tc.wantMismatch || calls != 2 || got != digest([]byte(tc.second)) {
				t.Fatalf("unexpected comparison: digest=%q calls=%d err=%v", got, calls, err)
			}
		})
	}
}

func TestGoTwoBuildComparisonRequiresBothArtifacts(t *testing.T) {
	for _, missingAt := range []int{1, 2} {
		t.Run(fmt.Sprintf("missing artifact %d", missingAt), func(t *testing.T) {
			dir := t.TempDir()
			const source = "package main\n"
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			var buildDirs []string
			build := func(_ context.Context, buildDir, output string) error {
				buildDirs = append(buildDirs, buildDir)
				got, err := os.ReadFile(filepath.Join(buildDir, "main.go"))
				if err != nil || string(got) != source {
					t.Fatalf("build %d source = %q, err=%v", len(buildDirs), got, err)
				}
				if buildDir == dir || (len(buildDirs) == 2 && buildDirs[0] == buildDir) {
					t.Fatalf("build directories are not independent: %v (source %s)", buildDirs, dir)
				}
				if len(buildDirs) == missingAt {
					return nil // The builder claimed success without an artifact.
				}
				return os.WriteFile(output, []byte("first"), 0o600)
			}
			got, err := buildGoCandidateTwice(context.Background(), dir, filepath.Join(t.TempDir(), "out"), build)
			if !errors.Is(err, os.ErrNotExist) || errors.Is(err, errGoBuildDigestMismatch) || got != "" {
				t.Fatalf("missing artifact is an incomplete observation: digest=%q err=%v", got, err)
			}
			if len(buildDirs) != missingAt {
				t.Fatalf("built %d time(s), want %d", len(buildDirs), missingAt)
			}
		})
	}
}

func TestGoTwoBuildComparisonRejectsPreexistingArtifacts(t *testing.T) {
	for _, suffix := range []string{"", ".second"} {
		t.Run("existing output"+suffix, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "out")
			const old = "old output"
			if err := os.WriteFile(out+suffix, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			build := func(context.Context, string, string) error {
				t.Fatal("must not build over a preexisting artifact")
				return nil
			}
			got, err := buildGoCandidateTwice(context.Background(), dir, out, build)
			if !errors.Is(err, os.ErrExist) || errors.Is(err, errGoBuildDigestMismatch) || got != "" {
				t.Fatalf("expected incomplete comparison: digest=%q err=%v", got, err)
			}
			content, err := os.ReadFile(out + suffix)
			if err != nil || string(content) != old {
				t.Fatalf("preexisting output changed: %q, %v", content, err)
			}
		})
	}
}

func TestGoTwoBuildComparisonRejectsDanglingOutputLinks(t *testing.T) {
	for _, suffix := range []string{"", ".second"} {
		t.Run("existing link"+suffix, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "out")
			target := filepath.Join(t.TempDir(), "not-created")
			if err := os.Symlink(target, out+suffix); err != nil {
				if runtime.GOOS == "windows" {
					t.Skipf("cannot create symlink: %v", err)
				}
				t.Fatal(err)
			}
			build := func(context.Context, string, string) error {
				t.Fatal("must not build over a dangling output link")
				return nil
			}
			got, err := buildGoCandidateTwice(context.Background(), dir, out, build)
			if !errors.Is(err, os.ErrExist) || errors.Is(err, errGoBuildDigestMismatch) || got != "" {
				t.Fatalf("expected incomplete comparison: digest=%q err=%v", got, err)
			}
			link, err := os.Readlink(out + suffix)
			if err != nil || link != target {
				t.Fatalf("preexisting link changed: %q, %v", link, err)
			}
			if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("link target must remain absent: %v", err)
			}
		})
	}
}

func TestGoBuildPreservesCancelledContext(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := buildCandidate(ctx, dir, filepath.Join(dir, "out"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation cause, got %v", err)
	}
	if errors.Is(err, errGoBuildDigestMismatch) {
		t.Fatalf("cancellation must not be classified as mismatch: %v", err)
	}
}
