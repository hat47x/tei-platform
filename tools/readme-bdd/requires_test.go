package main

import (
	"context"
	"strings"
	"testing"
)

func TestRequiredEnvironmentDoesNotCountAsPass(t *testing.T) {
	const key = "TEI_README_BDD_TEST_PREREQUISITE"
	t.Setenv(key, " \t")
	root := t.TempDir()
	readme := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "gated", "constraint": "C1", "kind": "normal",
		"argv":     []string{"go", "version"},
		"requires": map[string]any{"env": []string{key}, "reason": "fixture is required"},
		"expect":   map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	report, err := checkREADME(context.Background(), readme, root, 60)
	if err != nil {
		t.Fatal(err)
	}
	c := report.Cases[0]
	if c.Status != "NOT RUN" || c.Executed || c.Actual != nil || !strings.Contains(c.NotRunReason, key) || !strings.Contains(c.NotRunReason, "fixture is required") {
		t.Fatalf("unexpected unexecuted case: %+v", c)
	}
	if want := (Summary{Total: 1, NotRun: 1}); report.Summary != want || aggregateStatus(report.Summary, false) != "NOT RUN" {
		t.Fatalf("unexpected unexecuted summary: %+v", report.Summary)
	}
	t.Setenv(key, "configured")
	ran, err := checkREADME(context.Background(), readme, root, 60)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Summary{Total: 1, Passed: 1, Executed: 1}); ran.Summary != want {
		t.Fatalf("unexpected executed summary: %+v", ran.Summary)
	}
	mixed := mergeSummaries([]Summary{report.Summary, ran.Summary})
	if want := (Summary{Total: 2, Passed: 1, Executed: 1, NotRun: 1}); mixed != want || aggregateStatus(mixed, false) != "PARTIAL" || aggregateStatus(mixed, true) != "FAIL" {
		t.Fatalf("unexpected mixed summary: %+v", mixed)
	}
}

func TestRequiredEnvironmentWithholdsChildOutput(t *testing.T) {
	const key = "TEI_README_BDD_TEST_PREREQUISITE"
	t.Setenv(key, "configured")
	zero := 0
	c := runCase(context.Background(), ParsedCase{Case: Case{
		Argv: []string{"go", "version"}, Requires: Requires{Env: []string{key}, Reason: "fixture"},
		Expect: Expect{ExitCode: &zero, StdoutEndsWith: "unmatched"},
	}, CwdAbs: t.TempDir()})
	if c.Status != "FAIL" || !c.Executed || c.Actual == nil || c.Actual.StdoutBytes == 0 || c.Actual.StdoutTail != "" || c.Actual.StderrTail != "" || len(c.Failures) != 1 || strings.Contains(c.Failures[0], "go version") {
		t.Fatalf("unexpected result: %+v", c)
	}
}

func TestProcessStartErrorDoesNotCountAsExecuted(t *testing.T) {
	c := runCase(context.Background(), ParsedCase{Case: Case{Argv: []string{"go", "version"}}, CwdAbs: t.TempDir() + "/absent"})
	if c.Status != "ERROR" || c.Executed || summarize([]CaseResult{c}).Executed != 0 {
		t.Fatalf("unexpected start failure: %+v", c)
	}
}
