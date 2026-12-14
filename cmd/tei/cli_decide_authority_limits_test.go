package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// decodeDecisionReportForLimits reads the production decision report from the
// v1 envelope. The test-local decideReport in cli_decide_test.go keeps the shape
// the older tests assert; this test reads the fields the command writes now.
func decodeDecisionReportForLimits(t *testing.T, body []byte) decisionReport {
	t.Helper()
	response := decodeV1Response(t, body)
	if !response.OK || response.Error != nil || len(response.Result) == 0 {
		t.Fatalf("response = %+v, want a successful envelope with a result", response)
	}
	var report decisionReport
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is not a decide report: %v\n%s", err, response.Result)
	}
	return report
}

// TestDecideReportsAuthorityLimits checks that a decision answer carries the
// non-claims the command states: the answer is a judgement, not permission to
// execute, and an undecided record is not "no obligation". The limits ride in
// the existing v1 envelope; no new envelope was added for regulation governance.
func TestDecideReportsAuthorityLimits(t *testing.T) {
	workspace := filepath.Join("..", "..", "examples", "regulation-governance")
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", workspace,
		"-operator", "governance.exception_coverage",
		"-values", "exception_granted=true,exception_in_period=true,exception_scope_matches=true",
		"-format", "json",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("decide failed: code=%d err=%v out=%s", code, err, out.String())
	}
	report := decodeDecisionReportForLimits(t, out.Bytes())
	// The expected answer is the model's own table row 1, not the command's
	// report: exception granted, in period and in scope means the exception
	// covers the obligation.
	if got := unquoteDecisionText(report.Answer); got != "exception-covers" {
		t.Fatalf("answer = %q, want %q", got, "exception-covers")
	}
	if len(report.AuthorityLimits) != len(decisionAuthorityLimits) {
		t.Fatalf("authorityLimits = %v, want %v", report.AuthorityLimits, decisionAuthorityLimits)
	}
	joined := strings.Join(report.AuthorityLimits, " ")
	for _, want := range []string{"isApproval=false", "undecided"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("authorityLimits does not state %q: %v", want, report.AuthorityLimits)
		}
	}
}

// TestDecideKeepsUndecidedWhenAFactIsUnread checks that a record the inference
// cannot decide is not shown as a decision: the outcome stays undecided and no
// answer is invented.
func TestDecideKeepsUndecidedWhenAFactIsUnread(t *testing.T) {
	workspace := filepath.Join("..", "..", "examples", "regulation-governance")
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", workspace,
		"-operator", "governance.exception_coverage",
		"-values", "exception_granted=true",
		"-format", "json",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("decide failed: code=%d err=%v out=%s", code, err, out.String())
	}
	report := decodeDecisionReportForLimits(t, out.Bytes())
	if report.Outcome != "undecided" {
		t.Fatalf("outcome = %q, want undecided", report.Outcome)
	}
	if report.Answer != "" {
		t.Fatalf("undecided record was answered with %q", report.Answer)
	}
	if len(report.Missing) == 0 && len(report.Unread) == 0 {
		t.Fatal("undecided record does not name the inputs it could not read")
	}
}

// TestDecideBatchReportsAuthorityLimits checks the batch form carries the same
// limits, so a caller that answers many records sees the same non-claims.
func TestDecideBatchReportsAuthorityLimits(t *testing.T) {
	workspace := filepath.Join("..", "..", "examples", "regulation-governance")
	recordsPath := filepath.Join(t.TempDir(), "records.json")
	records := []map[string]string{
		{"exception_granted": "true", "exception_in_period": "true", "exception_scope_matches": "true"},
		{"exception_granted": "false", "exception_in_period": "true", "exception_scope_matches": "true"},
	}
	encoded, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordsPath, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", workspace,
		"-operator", "governance.exception_coverage",
		"-records", recordsPath,
		"-format", "json",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("decide -records failed: code=%d err=%v out=%s", code, err, out.String())
	}
	response := decodeV1Response(t, out.Bytes())
	var result map[string]json.RawMessage
	if err := json.Unmarshal(response.Result, &result); err != nil {
		t.Fatalf("result is not a batch report: %v", err)
	}
	var limits []string
	if err := json.Unmarshal(result["authorityLimits"], &limits); err != nil || len(limits) == 0 {
		t.Fatalf("batch authorityLimits = %v err=%v", limits, err)
	}
}
