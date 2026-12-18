package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestReplayRejectsStaleSectionBeforeStartingCase(t *testing.T) {
	root := t.TempDir()
	p := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "candidate", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	doc, err := parseREADME(p, root, 60)
	if err != nil {
		t.Fatal(err)
	}
	if report, err := checkREADMECase(context.Background(), p, root, 60, "candidate", doc.SectionSHA256); err != nil || report.Summary.Passed != 1 {
		t.Fatalf("current pin: report=%+v err=%v", report, err)
	}
	contents, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(contents), `"version"`, `"env"`, 1)
	if changed == string(contents) {
		t.Fatal("fixture command did not change")
	}
	if err := os.WriteFile(p, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	if report, err := checkREADMECase(context.Background(), p, root, 60, "candidate", doc.SectionSHA256); report != nil || err == nil || !strings.Contains(err.Error(), "README section changed") {
		t.Fatalf("stale pin: report=%+v err=%v", report, err)
	}
}

func TestReplayRunsOnlyExactCase(t *testing.T) {
	root := t.TempDir()
	example := func(id, want string) string {
		return mustCase(t, map[string]any{
			"format": caseFormat, "caseId": id, "constraint": "C1", "kind": "normal",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{want}},
		})
	}
	p := writeTestReadme(t, root, "C1", example("candidate-extra", "impossible Go version output"), example("candidate", "go version"))
	doc, err := parseREADME(p, root, 60)
	if err != nil {
		t.Fatal(err)
	}
	report, err := checkREADMECase(context.Background(), p, root, 60, "candidate", doc.SectionSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if report.SelectedCase != "candidate" || report.ExcludedCases != 1 || len(report.Cases) != 1 || report.Cases[0].CaseID != "candidate" || report.Summary.Total != 1 || report.Summary.Passed != 1 {
		t.Fatalf("unexpected selected report: %+v", report)
	}
	for _, id := range []string{"cand", "Candidate", "absent"} {
		if report, err := checkREADMECase(context.Background(), p, root, 60, id, doc.SectionSHA256); report != nil || err == nil || !strings.Contains(err.Error(), "was not found") {
			t.Fatalf("%s: report=%+v err=%v", id, report, err)
		}
	}
}
