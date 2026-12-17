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

func TestReplayPinMustMatchSectionBeforeExecution(t *testing.T) {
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
