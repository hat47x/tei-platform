package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDecideRecordDerivesTheTruthInput checks the product entry for a decision
// whose truth input is derived from a record the caller wrote.
//
// The expected answers are written from the example's decision table and rules,
// not read back from the command: approved and in period and in scope is
// exception-covers; a rule that is not satisfied is control-required; a value
// the record does not hold keeps the answer undecided.
func TestDecideRecordDerivesTheTruthInput(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "examples", "regulation-governance")
	recordDir := t.TempDir()

	writeRecord := func(name string, attributes map[string]string) string {
		t.Helper()
		path := filepath.Join(recordDir, name)
		encoded, err := json.Marshal(attributes)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	decide := func(t *testing.T, recordPath string) decisionReport {
		t.Helper()
		var out strings.Builder
		code, err := runDecideCommandLine([]string{
			"-workspace", workspacePath,
			"-operator", "governance.exception_coverage",
			"-record", recordPath,
			"-values", "exception_scope_matches=true",
			"-format", "json",
		}, &out)
		if err != nil || code != 0 {
			t.Fatalf("decide failed: code=%d err=%v out=%s", code, err, out.String())
		}
		response := decodeV1Response(t, []byte(out.String()))
		var report decisionReport
		if err := json.Unmarshal(response.Result, &report); err != nil {
			t.Fatalf("result is not a decide report: %v", err)
		}
		return report
	}

	t.Run("approved record inside the period covers the obligation", func(t *testing.T) {
		report := decide(t, writeRecord("approved.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-05-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "exception-covers" {
			t.Fatalf("answer = %q, want exception-covers", got)
		}
	})

	t.Run("approval on the first day of the period covers", func(t *testing.T) {
		report := decide(t, writeRecord("approvalday.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-04-01",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-04-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "exception-covers" {
			t.Fatalf("answer = %q, want exception-covers", got)
		}
	})

	t.Run("approval after the period start requires the control", func(t *testing.T) {
		report := decide(t, writeRecord("lateapproval.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-04-02",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-05-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "control-required" {
			t.Fatalf("answer = %q, want control-required", got)
		}
	})

	t.Run("the last day of the period still covers", func(t *testing.T) {
		report := decide(t, writeRecord("lastday.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-06-30",
		}))
		if got := unquoteDecisionText(report.Answer); got != "exception-covers" {
			t.Fatalf("answer = %q, want exception-covers", got)
		}
	})

	t.Run("an evaluation point after the period requires the control", func(t *testing.T) {
		report := decide(t, writeRecord("afterperiod.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-07-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "control-required" {
			t.Fatalf("answer = %q, want control-required", got)
		}
	})

	t.Run("an unread evaluation point keeps the answer undecided", func(t *testing.T) {
		report := decide(t, writeRecord("noasof.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
		}))
		if report.Outcome != "undecided" || report.Answer != "" {
			t.Fatalf("outcome=%q answer=%q, want undecided with no answer", report.Outcome, report.Answer)
		}
		if len(report.Missing) == 0 && len(report.Unread) == 0 {
			t.Fatal("the undecided answer does not name the unread input")
		}
	})

	t.Run("a mixed refusal and unread evaluation point stays undecided at the table", func(t *testing.T) {
		// exception_granted derives false (the same person requested and
		// approved) while exception_in_period derives undecided (no evaluation
		// point). The table writes a condition for every input, so it cannot
		// match a row on an undecided input: the answer stays undecided instead
		// of being read as the false-side row.
		report := decide(t, writeRecord("mixed.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "suzuki",
		}))
		if report.Outcome != "undecided" || report.Answer != "" {
			t.Fatalf("outcome=%q answer=%q, want undecided with no answer", report.Outcome, report.Answer)
		}
	})

	t.Run("an empty approval makes the derived input false", func(t *testing.T) {
		report := decide(t, writeRecord("null.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-05-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "control-required" {
			t.Fatalf("answer = %q, want control-required", got)
		}
	})

	t.Run("an unread approval keeps the answer undecided", func(t *testing.T) {
		report := decide(t, writeRecord("unread.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "sato",
			"governance.exception.evaluated_on":  "2026-05-01",
		}))
		if report.Outcome != "undecided" || report.Answer != "" {
			t.Fatalf("outcome=%q answer=%q, want undecided with no answer", report.Outcome, report.Answer)
		}
	})

	t.Run("the same person deriving and approving is refused by the rule", func(t *testing.T) {
		report := decide(t, writeRecord("sod.json", map[string]string{
			"governance.exception.valid_from":    "2026-04-01",
			"governance.exception.valid_to":      "2026-06-30",
			"governance.exception.revoked_on":    "",
			"governance.exception.approved_on":   "2026-03-15",
			"governance.exception.approved_by":   "suzuki",
			"governance.exception.approver_role": "sales-manager",
			"governance.exception.required_role": "sales-manager",
			"governance.exception.requested_by":  "suzuki",
			"governance.exception.evaluated_on":  "2026-05-01",
		}))
		if got := unquoteDecisionText(report.Answer); got != "control-required" {
			t.Fatalf("answer = %q, want control-required", got)
		}
	})
	for _, tc := range []struct {
		name, revoked, answer, outcome string
		unread                         bool
	}{
		{"revocation-before-approval", "2026-03-14", "control-required", "matched", false},
		{"revocation-day", "2026-05-01", "control-required", "matched", false},
		{"after-revocation", "2026-04-30", "control-required", "matched", false},
		{"before-revocation", "2026-05-02", "exception-covers", "matched", false},
		{"unread-revocation", "", "", "undecided", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := map[string]string{
				"governance.exception.valid_from":    "2026-04-01",
				"governance.exception.valid_to":      "2026-06-30",
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.requested_by":  "sato",
				"governance.exception.evaluated_on":  "2026-05-01",
			}
			if !tc.unread {
				record["governance.exception.revoked_on"] = tc.revoked
			}
			report := decide(t, writeRecord(tc.name+".json", record))
			if report.Outcome != tc.outcome || unquoteDecisionText(report.Answer) != tc.answer {
				t.Fatalf("outcome=%q answer=%q, want %q %q", report.Outcome, report.Answer, tc.outcome, tc.answer)
			}
		})
	}
	for _, tc := range []struct {
		name, answer, outcome string
		unread                bool
	}{
		{"null-requester", "control-required", "matched", false},
		{"unread-requester", "", "undecided", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := map[string]string{
				"governance.exception.valid_from":    "2026-04-01",
				"governance.exception.valid_to":      "2026-06-30",
				"governance.exception.revoked_on":    "",
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.evaluated_on":  "2026-05-01",
			}
			if !tc.unread {
				record["governance.exception.requested_by"] = ""
			}
			report := decide(t, writeRecord(tc.name+".json", record))
			if report.Outcome != tc.outcome || unquoteDecisionText(report.Answer) != tc.answer {
				t.Fatalf("outcome=%q answer=%q, want %q %q", report.Outcome, report.Answer, tc.outcome, tc.answer)
			}
		})
	}
}

// TestDecideRefusesTwoSourcesForOneInput checks that an input supplied by
// -values and derived from the record is refused: one input has one source.
func TestDecideRefusesTwoSourcesForOneInput(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "examples", "regulation-governance")
	recordPath := filepath.Join(t.TempDir(), "approved.json")
	if err := os.WriteFile(recordPath, []byte(`{"governance.exception.approved_on":"2026-03-15","governance.exception.approved_by":"suzuki","governance.exception.requested_by":"sato"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	code, err := runDecideCommandLine([]string{
		"-workspace", workspacePath,
		"-operator", "governance.exception_coverage",
		"-record", recordPath,
		"-values", "exception_granted=true",
		"-format", "json",
	}, &out)
	if err == nil && code == 0 {
		t.Fatalf("two sources for exception_granted were accepted: %s", out.String())
	}
	if !strings.Contains(out.String(), "one source") {
		t.Fatalf("the refusal does not say the input has one source: %s", out.String())
	}
}
