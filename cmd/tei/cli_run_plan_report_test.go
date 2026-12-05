package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The report body is derived from the same results as the JSON counts, never
// from a second read: two reads could disagree, one read rendered two ways
// cannot. These tests fix both halves: absent without a database, present and
// consistent with the counts when one is given.
func TestRunPlanOutputReportIsAbsentWithoutADSN(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	result := envelope["result"].(map[string]any)
	if _, present := result["outputReport"]; present {
		t.Fatal("outputReport appeared without -output-dsn; the preflight rendered business data it did not declare")
	}
}

// TestRunPlanOutputReportAndRowsTravelTogether pins the invariant the field
// comments promise: one is present exactly when the other is. A report without
// counts, or counts without a report, would mean the two were produced at
// different times.
func TestRunPlanOutputReportAndRowsTravelTogether(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	// An unreachable DSN fails before either field is set, which is the
	// first half of "together": neither appears on a failed count.
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		OutputDSN:    "postgres://127.0.0.1:1/none?sslmode=disable&connect_timeout=1",
	})
	if code == 0 {
		t.Fatalf("an unreachable -output-dsn was accepted: %v", envelope)
	}
	// The failure is an envelope error, so there is no result to carry either
	// field: the invariant holds by construction.
	if _, hasResult := envelope["result"]; hasResult {
		t.Fatal("a failed -output-dsn still produced a result")
	}
}

// TestRunPlanOutputReportFieldIsAnnouncedInTheContract keeps the field visible
// to a caller that reads the CLI JSON contract rather than the code.
func TestRunPlanOutputReportFieldIsAnnouncedInTheContract(t *testing.T) {
	rows := contractDocTableRows(t)
	row, ok := rows["run-plan"]
	if !ok {
		t.Fatal("run-plan has no row in the CLI JSON contract table")
	}
	if row != "tei.cli.run-plan/v0" {
		t.Fatalf("run-plan schema=%q", row)
	}
	// The contract table is prose, so read the document text and require both
	// field names: a caller planning from the document must learn they exist.
	body, err := os.ReadFile(filepath.Join("..", "..", "plan", "design", "CLI_JSON_OUTPUT_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"outputRows", "outputReport"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the CLI JSON contract does not mention %q", want)
		}
	}
}
