package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This test connects the README's I5 impact candidate to an actual one-case
// replay guarded by the section digest returned by list, and then replays one
// notSelected case of the same document as the existing-behaviour side.
func TestImpactListFeedsPinnedReplay(t *testing.T) {
	binDir := t.TempDir()
	exe := filepath.Join(binDir, "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	root := repoRoot(t)
	readme := "examples/project-index/README.md"
	changed := "examples/project-index/nested/semantic/sales/capability.tei"
	cmd := exec.Command(exe, "-list", "-readme", readme, "-changed-path", changed)
	cmd.Dir = root
	listed, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list candidates: %v\n%s", err, listed)
	}
	var catalog struct {
		Documents []struct{ Readme, SectionSHA256 string }
		Selection struct {
			Candidates     []pathCandidate
			Cases          []selectedCase
			UnmatchedPaths []string
			NotSelected    []notSelectedCase
		}
	}
	if err := json.Unmarshal(listed, &catalog); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, listed)
	}
	if len(catalog.Documents) != 1 || catalog.Documents[0].Readme != readme || len(catalog.Selection.UnmatchedPaths) != 0 {
		t.Fatalf("unexpected candidate catalog: %s", listed)
	}
	var candidate *pathCandidate
	for i, c := range catalog.Selection.Candidates {
		if c.CaseID == "I5-customer-impact-source-location" && c.Basis == "provenance-link" && c.ChangedPath == changed {
			candidate = &catalog.Selection.Candidates[i]
		}
	}
	if candidate == nil {
		t.Fatalf("the provenance link did not select I5: %+v", catalog.Selection.Candidates)
	}
	// A consumer iterates selection.cases, not candidates: the same case can be
	// named by several hints, but it must be re-verified once.
	if len(catalog.Selection.Cases) != 3 {
		t.Fatalf("cases=%+v", catalog.Selection.Cases)
	}
	var result multiReport
	var observed []byte
	var run *exec.Cmd
	for _, c := range catalog.Selection.Cases {
		run = exec.Command(exe, "-readme", c.Readme, "-case", c.CaseID, "-expect-section-sha256", catalog.Documents[0].SectionSHA256, "-json")
		run.Dir = root
		observed, err = run.CombinedOutput()
		if err != nil {
			t.Fatalf("pinned case %s: %v\n%s", c.CaseID, err, observed)
		}
		if err := json.Unmarshal(observed, &result); err != nil {
			t.Fatalf("replay JSON %s: %v\n%s", c.CaseID, err, observed)
		}
		if len(result.Reports) != 1 || result.Summary.Total != 1 || result.Summary.Passed != 1 || result.Reports[0].SelectedCase != c.CaseID || result.Reports[0].ExcludedCases != 4 || result.Reports[0].SectionSHA256 != catalog.Documents[0].SectionSHA256 {
			t.Fatalf("case-to-replay mismatch for %s: %+v", c.CaseID, result)
		}
	}

	existing := ""
	for _, c := range catalog.Selection.NotSelected {
		if c.Readme == readme && c.CaseID == "I1-unindexed-is-not-a-failure" {
			existing = c.CaseID
		}
	}
	if existing == "" {
		t.Fatalf("the plan has no existing-side case for %s: %+v", readme, catalog.Selection.NotSelected)
	}
	run = exec.Command(exe, "-readme", readme, "-case", existing, "-expect-section-sha256", catalog.Documents[0].SectionSHA256, "-json")
	run.Dir = root
	observed, err = run.CombinedOutput()
	if err != nil {
		t.Fatalf("existing side %s: %v\n%s", existing, err, observed)
	}
	if err := json.Unmarshal(observed, &result); err != nil {
		t.Fatalf("existing side JSON: %v\n%s", err, observed)
	}
	if len(result.Reports) != 1 || result.Summary.Passed != 1 || result.Reports[0].SelectedCase != existing {
		t.Fatalf("existing side did not replay exactly its case: %+v", result)
	}
}

// The plan is not specific to one example: a change inside a second shipped
// Workspace selects that Workspace's cases by their arguments, and every
// selected case replays under the section pin.
func TestImpactPlanReplaysEveryCaseOfASecondWorkspace(t *testing.T) {
	binDir := t.TempDir()
	exe := filepath.Join(binDir, "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	root := repoRoot(t)
	readme := "examples/stock-ledger/README.md"
	changed := "examples/stock-ledger/applications/stock-ledger/application.tei"
	cmd := exec.Command(exe, "-list", "-readme", readme, "-changed-path", changed)
	cmd.Dir = root
	listed, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list plan: %v\n%s", err, listed)
	}
	var plan struct {
		Documents []struct{ Readme, SectionSHA256 string }
		Selection struct {
			Candidates     []pathCandidate
			Cases          []selectedCase
			UnmatchedPaths []string
			NotSelected    []notSelectedCase
		}
	}
	if err := json.Unmarshal(listed, &plan); err != nil {
		t.Fatalf("plan JSON: %v\n%s", err, listed)
	}
	if len(plan.Documents) != 1 || plan.Documents[0].Readme != readme || len(plan.Selection.Candidates) != 4 || len(plan.Selection.Cases) != 4 || len(plan.Selection.UnmatchedPaths) != 0 {
		t.Fatalf("plan did not cover the workspace cases: %+v", plan)
	}
	if len(plan.Selection.NotSelected) != 1 || plan.Selection.NotSelected[0].CaseID != "S5-postgres-warehouse-movements" {
		t.Fatalf("the gated real-DB case must stay on the existing side: %+v", plan.Selection.NotSelected)
	}
	for _, c := range plan.Selection.Candidates {
		if c.Readme != readme || c.Basis != "argv-dir" || c.ChangedPath != changed {
			t.Fatalf("unexpected candidate: %+v", c)
		}
	}
	for _, c := range plan.Selection.Candidates {
		run := exec.Command(exe, "-readme", readme, "-case", c.CaseID, "-expect-section-sha256", plan.Documents[0].SectionSHA256, "-json")
		run.Dir = root
		observed, err := run.CombinedOutput()
		if err != nil {
			t.Fatalf("replay %s: %v\n%s", c.CaseID, err, observed)
		}
		var result multiReport
		if err := json.Unmarshal(observed, &result); err != nil {
			t.Fatalf("replay JSON %s: %v\n%s", c.CaseID, err, observed)
		}
		if len(result.Reports) != 1 || result.Summary.Passed != 1 || result.Reports[0].SelectedCase != c.CaseID || result.Reports[0].ExcludedCases != 4 {
			t.Fatalf("case %s was not replayed alone and distinct: %+v", c.CaseID, result)
		}
	}

	// The existing side may be gated: replaying it without the environment
	// reports NOT RUN, not PASS, and stays distinguishable from execution.
	gated := plan.Selection.NotSelected[0]
	gate := exec.Command(exe, "-readme", gated.Readme, "-case", gated.CaseID, "-expect-section-sha256", plan.Documents[0].SectionSHA256, "-json")
	gate.Dir = root
	gateObserved, err := gate.CombinedOutput()
	if err != nil {
		t.Fatalf("gated case replay: %v\n%s", err, gateObserved)
	}
	var gateReport multiReport
	if err := json.Unmarshal(gateObserved, &gateReport); err != nil {
		t.Fatalf("gated replay JSON: %v\n%s", err, gateObserved)
	}
	if len(gateReport.Reports) != 1 || len(gateReport.Reports[0].Cases) != 1 {
		t.Fatalf("gated replay report is wrong: %+v", gateReport)
	}
	gateCase := gateReport.Reports[0].Cases[0]
	if gateCase.Status != "NOT RUN" || gateCase.Executed || gateCase.NotRunReason == "" || gateCase.Actual != nil {
		t.Fatalf("gated case was not reported as NOT RUN: %+v", gateCase)
	}
}

func TestReplayCLIEmitsValidJSON(t *testing.T) {
	binDir := t.TempDir()
	exe := filepath.Join(binDir, "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	readme := filepath.Join(repoRoot(t), "examples", "project-index", "README.md")
	doc, err := parseREADME(readme, repoRoot(t), 300)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-readme", readme, "-case", "I5-customer-impact-source-location", "-expect-section-sha256", doc.SectionSHA256, "-json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CLI: %v\n%s", err, out)
	}
	var result multiReport
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(result.Reports) != 1 || result.Summary.Total != 1 || result.Summary.Passed != 1 || result.Reports[0].SelectedCase != "I5-customer-impact-source-location" || result.Reports[0].ExcludedCases != 4 {
		t.Fatalf("unexpected replay envelope: %+v", result)
	}
}

func TestReplayStaleSectionPinFailsBeforeExecution(t *testing.T) {
	root := t.TempDir()
	p := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "probe", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	doc, err := parseREADME(p, root, 60)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = checkREADMECase(context.Background(), p, root, 60, "probe", doc.SectionSHA256); err != nil {
		t.Fatalf("current pin: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(b), `"version"`, `"env"`, 1)
	if changed == string(b) {
		t.Fatal("did not mutate selected argv")
	}
	if err = os.WriteFile(p, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	if report, err := checkREADMECase(context.Background(), p, root, 60, "probe", doc.SectionSHA256); report != nil || err == nil || !strings.Contains(err.Error(), "README section changed") {
		t.Fatalf("stale pin started or accepted: report=%+v err=%v", report, err)
	}
}
