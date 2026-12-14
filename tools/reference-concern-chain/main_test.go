package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// execute runs the tool in-process and returns the exit code and decoded output.
func execute(t *testing.T, args ...string) (int, outputEnvelope, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(&stdout, &stderr, args)
	var output outputEnvelope
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, stdout.String())
		}
	}
	return code, output, stderr.String()
}

// statuses maps a contribution ID to its recorded status.
func statuses(output outputEnvelope) map[string]string {
	out := make(map[string]string, len(output.Records))
	for _, record := range output.Records {
		out[record.Contribution] = record.Status
	}
	return out
}

// causeCodes walks the failure cause chain and returns every code.
func causeCodes(summary *failureSummary) []string {
	var codes []string
	for current := summary; current != nil; current = current.Cause {
		codes = append(codes, current.Code)
	}
	return codes
}

func containsCode(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

func TestTheSuccessRunAppliesEveryDeclaredContributionOnce(t *testing.T) {
	code, output, stderr := execute(t)
	if code != 0 {
		t.Fatalf("run() exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if output.Failure != nil {
		t.Fatalf("run() reported a failure: %+v", output.Failure)
	}
	if output.Mode != "command" {
		t.Fatalf("mode = %q, want command", output.Mode)
	}
	if output.Operation != "order_entry/order_entry.order_record#sales.submit" {
		t.Fatalf("operation = %q", output.Operation)
	}
	got := statuses(output)
	for _, ID := range []string{"inspection", "prepared-audit", "transaction", "outcome-audit", "metrics", "notification"} {
		if got[ID] != "applied" {
			t.Fatalf("%s status = %q, want applied", ID, got[ID])
		}
	}
	if output.TransactionCommits != 1 || output.TransactionRollbacks != 0 {
		t.Fatalf("transaction commits=%d rollbacks=%d, want 1/0", output.TransactionCommits, output.TransactionRollbacks)
	}
	if !output.EffectReported {
		t.Fatal("the existing executor's reported effect was lost")
	}
	if output.AuthorizationMode != "reference-allow-all" {
		t.Fatalf("authorizationMode = %q, want the existing boundary's own decision", output.AuthorizationMode)
	}
	if len(output.Limits) == 0 {
		t.Fatal("the tool printed no authority limits")
	}
	if len(output.Records) != 6 {
		t.Fatalf("records = %d, want one per declared contribution (6)", len(output.Records))
	}
}

func TestTheToolPrintsDeterministicDurations(t *testing.T) {
	firstCode, first, _ := execute(t)
	secondCode, second, _ := execute(t)
	if firstCode != secondCode {
		t.Fatalf("exit codes differ: %d vs %d", firstCode, secondCode)
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("the tool printed different output on two runs; the clock is not fixed")
	}
}

func TestARefusedGuardStopsBeforeTheEffectAndTheTransaction(t *testing.T) {
	code, output, _ := execute(t, "-refuse")
	if code != 1 {
		t.Fatalf("run(-refuse) exit = %d, want 1", code)
	}
	if output.Failure == nil {
		t.Fatal("run(-refuse) reported no failure")
	}
	// The existing command boundary wraps an executor failure as
	// COMMAND_EXECUTION_FAILED; the guard's own code survives in the cause.
	codes := causeCodes(output.Failure)
	if !containsCode(codes, "CONCERN_GUARD_REFUSED") {
		t.Fatalf("failure cause chain = %v, want CONCERN_GUARD_REFUSED", codes)
	}
	if output.TransactionCommits != 0 || output.TransactionRollbacks != 0 {
		t.Fatalf("transaction commits=%d rollbacks=%d, want 0/0: a refused guard runs before the transaction", output.TransactionCommits, output.TransactionRollbacks)
	}
	if output.EffectReported {
		t.Fatal("a refused guard reported an effect")
	}
	got := statuses(output)
	if got["inspection"] != "refused" {
		t.Fatalf("inspection status = %q, want refused", got["inspection"])
	}
	for _, ID := range []string{"prepared-audit", "transaction", "outcome-audit", "metrics", "notification"} {
		if got[ID] != "not-reached" {
			t.Fatalf("%s status = %q, want not-reached: an unexecuted declaration must be visible", ID, got[ID])
		}
	}
}

func TestAFailedObserverAfterCommitKeepsTheCommitAndItsOwnClassification(t *testing.T) {
	code, output, _ := execute(t, "-fail-observer")
	if code != 1 {
		t.Fatalf("run(-fail-observer) exit = %d, want 1", code)
	}
	if output.Failure == nil {
		t.Fatal("run(-fail-observer) reported no failure")
	}
	codes := causeCodes(output.Failure)
	if !containsCode(codes, "CONCERN_OBSERVER_FAILED") {
		t.Fatalf("failure cause chain = %v, want CONCERN_OBSERVER_FAILED", codes)
	}
	for _, code := range codes {
		if strings.HasPrefix(code, "CONCERN_") {
			// The observer failure is reported with lookup_first: the effect is
			// committed, so a resend would duplicate it.
			found := false
			for current := output.Failure; current != nil; current = current.Cause {
				if current.Code == code && current.Retryable == "lookup_first" {
					found = true
				}
			}
			if !found {
				t.Fatalf("the %s failure did not report lookup_first", code)
			}
			break
		}
	}
	if output.TransactionCommits != 1 || output.TransactionRollbacks != 0 {
		t.Fatalf("transaction commits=%d rollbacks=%d, want 1/0: a failed observer does not undo the commit", output.TransactionCommits, output.TransactionRollbacks)
	}
	// The existing boundary returns no result on a failure, so the tool's
	// effectReported is false here. The committed effect is still visible in the
	// observer's record, which copied the operation's report before the failure.
	if output.EffectReported {
		t.Fatal("the existing boundary returned a result although it reported a failure")
	}
	got := statuses(output)
	if got["outcome-audit"] != "failed" {
		t.Fatalf("outcome-audit status = %q, want failed", got["outcome-audit"])
	}
	if got["metrics"] != "not-reached" {
		t.Fatalf("metrics status = %q, want not-reached after a required observer stopped the chain", got["metrics"])
	}
	observed := false
	for _, record := range output.Records {
		if record.Contribution == "outcome-audit" && record.EffectApplied {
			observed = true
		}
	}
	if !observed {
		t.Fatal("the observer's record did not copy the operation's committed effect report")
	}
}

func TestAnUnknownFlagIsRefused(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(&stdout, &stderr, []string{"-nonesuch"}); code != 2 {
		t.Fatalf("run(-nonesuch) exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("run(-nonesuch) wrote to stdout: %s", stdout.String())
	}
}

func TestTheReadModeAppliesAuthenticationAndObserversWithoutATransaction(t *testing.T) {
	code, output, stderr := execute(t, "-read")
	if code != 0 {
		t.Fatalf("run(-read) exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if output.Mode != "read" {
		t.Fatalf("mode = %q, want read", output.Mode)
	}
	if output.TransactionCommits != 0 || output.TransactionRollbacks != 0 {
		t.Fatalf("read mode opened a transaction: commits=%d rollbacks=%d", output.TransactionCommits, output.TransactionRollbacks)
	}
	if output.ReadRows != 2 {
		t.Fatalf("readRows = %d, want 2", output.ReadRows)
	}
	got := statuses(output)
	for _, ID := range []string{"authentication", "authorization", "read-audit", "read-metrics"} {
		if got[ID] != "applied" {
			t.Fatalf("%s status = %q, want applied", ID, got[ID])
		}
	}
	if len(output.Records) != 4 {
		t.Fatalf("records = %d, want one per declared contribution (4)", len(output.Records))
	}
}

func TestTheReadModeUsesTheExistingAuthenticationAdapterForItsDecision(t *testing.T) {
	code, output, stderr := execute(t, "-read", "-credential", "wrong")
	if code != 1 {
		t.Fatalf("run(-read -credential wrong) exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if output.Failure == nil {
		t.Fatal("run(-read -credential wrong) reported no failure")
	}
	// No existing boundary wraps this read path, so the guard refusal is the
	// reported code; the existing authentication adapter's denial is the cause.
	if output.Failure.Code != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure code = %q, want CONCERN_GUARD_REFUSED", output.Failure.Code)
	}
	if output.Failure.Kind != "business_rejection" {
		t.Fatalf("failure kind = %q, want business_rejection", output.Failure.Kind)
	}
	codes := causeCodes(output.Failure)
	if !containsCode(codes, "CONCERN_AUTHENTICATION_DENIED") {
		t.Fatalf("failure cause chain = %v, want the existing adapter's denial", codes)
	}
	if !strings.Contains(output.Failure.Cause.Message, "credential_mismatch") {
		t.Fatalf("the adapter's denial reason is not in the message: %q", output.Failure.Cause.Message)
	}
	if output.ReadRows != 0 {
		t.Fatalf("readRows = %d, want 0: a refused guard runs before the read", output.ReadRows)
	}
	got := statuses(output)
	if got["authentication"] != "refused" {
		t.Fatalf("authentication status = %q, want refused", got["authentication"])
	}
	if got["read-audit"] != "not-reached" {
		t.Fatalf("read-audit status = %q, want not-reached", got["read-audit"])
	}
}

func TestTheReadModeCarriesTheLockedAccountReasonFromTheAdapter(t *testing.T) {
	code, output, _ := execute(t, "-read", "-login", "legacy-order-locked", "-credential", "locked-secret")
	if code != 1 {
		t.Fatalf("run(-read locked) exit = %d, want 1", code)
	}
	if output.Failure == nil || output.Failure.Cause == nil {
		t.Fatal("run(-read locked) reported no failure cause")
	}
	if !strings.Contains(output.Failure.Cause.Message, "account_locked") {
		t.Fatalf("the adapter's locked-account reason is not in the message: %q", output.Failure.Cause.Message)
	}
}

func TestTheReadModeAppliesTheExistingAuthorizationAdapter(t *testing.T) {
	// The reference viewer may browse the recent orders.
	if code, _, stderr := execute(t, "-read"); code != 0 {
		t.Fatalf("run(-read) exit = %d, want 0 (stderr: %s)", code, stderr)
	}

	// The viewer may not execute of the submit_order resource: the existing
	// authorization adapter refuses, and the read does not run.
	code, output, _ := execute(t, "-read", "-subject", "subject-order-viewer", "-action", "execute", "-resource", "order_entry.submit_order")
	if code != 1 {
		t.Fatalf("run(-read viewer execute) exit = %d, want 1", code)
	}
	if output.Failure == nil {
		t.Fatal("run(-read viewer execute) reported no failure")
	}
	if output.Failure.Code != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure code = %q, want CONCERN_GUARD_REFUSED", output.Failure.Code)
	}
	codes := causeCodes(output.Failure)
	if !containsCode(codes, "CONCERN_AUTHORIZATION_DENIED") {
		t.Fatalf("failure cause chain = %v, want the existing authorization adapter's denial", codes)
	}
	if !strings.Contains(output.Failure.Cause.Message, "not_authorized") {
		t.Fatalf("the adapter's denial reason is not in the message: %q", output.Failure.Cause.Message)
	}
	if output.ReadRows != 0 {
		t.Fatalf("readRows = %d, want 0: the authorization guard runs before the read", output.ReadRows)
	}
	got := statuses(output)
	if got["authentication"] != "applied" {
		t.Fatalf("authentication status = %q, want applied before authorization", got["authentication"])
	}
	if got["authorization"] != "refused" {
		t.Fatalf("authorization status = %q, want refused", got["authorization"])
	}
	if got["read-audit"] != "not-reached" {
		t.Fatalf("read-audit status = %q, want not-reached", got["read-audit"])
	}
}

func TestTheReadModeAllowsTheEditorToExecuteTheSubmitResource(t *testing.T) {
	code, output, stderr := execute(t, "-read", "-subject", "subject-order-editor", "-action", "execute", "-resource", "order_entry.submit_order")
	if code != 0 {
		t.Fatalf("run(-read editor execute) exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	got := statuses(output)
	for _, ID := range []string{"authentication", "authorization", "read-audit", "read-metrics"} {
		if got[ID] != "applied" {
			t.Fatalf("%s status = %q, want applied", ID, got[ID])
		}
	}
	if output.ReadRows != 2 {
		t.Fatalf("readRows = %d, want 2", output.ReadRows)
	}
}
