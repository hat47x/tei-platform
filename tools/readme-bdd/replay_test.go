package main

import (
	"context"
	"strings"
	"testing"
)

func TestReplayRunsOnlyExactCase(t *testing.T) {
	root := t.TempDir()
	example := func(id, want string) string {
		return mustCase(t, map[string]any{
			"format": caseFormat, "caseId": id, "constraint": "C1", "kind": "normal",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{want}},
		})
	}
	p := writeTestReadme(t, root, "C1", example("candidate-extra", "impossible Go version output"), example("candidate", "go version"))
	report, err := checkREADMECase(context.Background(), p, root, 60, "candidate")
	if err != nil {
		t.Fatal(err)
	}
	if report.SelectedCase != "candidate" || report.ExcludedCases != 1 || len(report.Cases) != 1 || report.Cases[0].CaseID != "candidate" || report.Summary.Total != 1 || report.Summary.Passed != 1 {
		t.Fatalf("unexpected selected report: %+v", report)
	}
	for _, id := range []string{"cand", "Candidate", "absent"} {
		if report, err := checkREADMECase(context.Background(), p, root, 60, id); report != nil || err == nil || !strings.Contains(err.Error(), "was not found") {
			t.Fatalf("%s: report=%+v err=%v", id, report, err)
		}
	}
}
