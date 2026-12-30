package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func writePlanReadme(t *testing.T, root, name, provenance, caseID string) string {
	t.Helper()
	var b []byte
	b = append(b, "# Test\n\n"...)
	b = append(b, sectionHeading+"\n\n"...)
	b = append(b, "| 制約ID | 業務上の制約 | 独立Expectedの由来 |\n| --- | --- | --- |\n"...)
	b = append(b, "| C1 | 制約 | ["+provenance+"]("+provenance+") |\n\n"...)
	b = append(b, "```tei-readme-bdd\n"...)
	b = append(b, mustCase(t, map[string]any{
		"format": caseFormat, "caseId": caseID, "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	})+"\n"...)
	b = append(b, "```\n"...)
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// One change can be named by examples of several documents. The plan must keep
// every document's cased side and replay each case against its own section pin.
func TestPlanSpansSeveralDocuments(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "readme-bdd.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "shared"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shared", "input.txt"), []byte("shared input\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writePlanReadme(t, root, "README_A.md", "shared/input.txt", "case-a")
	writePlanReadme(t, root, "README_B.md", "shared/input.txt", "case-b")

	cmd := exec.Command(exe, "-root", root, "-readme", "README_A.md", "-readme", "README_B.md", "-list", "-changed-path", "shared/input.txt")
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
	if len(plan.Documents) != 2 || len(plan.Selection.Candidates) != 2 || len(plan.Selection.Cases) != 2 || len(plan.Selection.NotSelected) != 0 || len(plan.Selection.UnmatchedPaths) != 0 {
		t.Fatalf("plan does not span both documents: %s", listed)
	}
	sections := map[string]string{}
	for _, d := range plan.Documents {
		sections[d.Readme] = d.SectionSHA256
	}
	for _, c := range plan.Selection.Candidates {
		if c.Basis != "provenance-link" || c.ChangedPath != "shared/input.txt" {
			t.Fatalf("candidate is wrong: %+v", c)
		}
	}
	for _, c := range plan.Selection.Cases {
		sha, ok := sections[c.Readme]
		if !ok || sha == "" {
			t.Fatalf("no section pin for %s: %+v", c.Readme, plan.Documents)
		}
		run := exec.Command(exe, "-root", root, "-readme", c.Readme, "-case", c.CaseID, "-expect-section-sha256", sha, "-json")
		run.Dir = root
		observed, err := run.CombinedOutput()
		if err != nil {
			t.Fatalf("replay %s/%s: %v\n%s", c.Readme, c.CaseID, err, observed)
		}
		var result multiReport
		if err := json.Unmarshal(observed, &result); err != nil {
			t.Fatalf("replay JSON: %v\n%s", err, observed)
		}
		if len(result.Reports) != 1 || result.Summary.Passed != 1 || result.Reports[0].SelectedCase != c.CaseID || result.Reports[0].ExcludedCases != 0 || result.Reports[0].SectionSHA256 != sha {
			t.Fatalf("case was not replayed against its own pin: %+v", result)
		}
	}

	strict := exec.Command(exe, "-root", root, "-root", root, "-readme", "README_A.md", "-readme", "README_B.md", "-list", "-changed-path", "shared/input.txt", "-require-match")
	strict.Dir = root
	if out, err := strict.CombinedOutput(); err != nil {
		t.Fatalf("strict match refused a named path: %v\n%s", err, out)
	}
	absent := exec.Command(exe, "-root", root, "-readme", "README_A.md", "-readme", "README_B.md", "-list", "-changed-path", "shared/absent.txt", "-require-match")
	absent.Dir = root
	var out bytes.Buffer
	absent.Stdin = nil
	absent.Stdout = &out
	if err := absent.Run(); err == nil {
		t.Fatalf("strict match accepted an unnamed path")
	}
}
