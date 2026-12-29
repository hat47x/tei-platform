package operationresultdisplay

import (
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// DeclaredUpdateAnswerEvidence adapts the response fields shared by the Host's
// webcomposition.DeclaredUpdateAnswer and the generated operationAnswer to the
// existing result types this package already reads.
//
// It adds no result or classification vocabulary. Only a known and consistent
// answer is treated as an established fact:
//
//   - applied without a code or conflict is a committed outcome,
//   - rejected with a failure after the executor was reached is a failed
//     outcome, whatever the conflict value says,
//   - rejected with a conflict code beside a conflict value that code can carry
//     is a not-committed outcome with an effectcommit conflict status,
//   - rejected with a code known to be returned before any write, and no
//     conflict it cannot carry, is a not-committed outcome without a Runner
//     status.
//
// Every other answer is uncertain: unknown or unrecognized status, a rejection
// with an empty or unlisted code (including the effect-unknown codes), and a
// code that contradicts its conflict value. A code added later therefore reads
// as an unknown result until it is listed here. The existing Classify then
// supplies display text, actions and resend policy. Message is deliberately not
// part of the input: provider text is not classification evidence and is not
// shown.
//
// reread is the client's separate read observation. A failed reread after a
// committed answer keeps the write confirmed and uses the existing
// confirmed-reread-failed class; it never turns an unknown answer into a
// confirmed one.
//
// The answer carries no per-operation ID or authorized lookup entry, so an
// unknown outcome has lookup-unavailable and resend=never. The HTTP status is
// not read here: the generated app already turns transport/read failures and an
// untrusted Host response into status=unknown before this boundary.
func DeclaredUpdateAnswerEvidence(status, code, conflict string, reread ReadOutcome) Evidence {
	outcome := submit.Outcome{Disposition: submit.Uncertain}
	switch status {
	case "applied":
		if code == "" && conflict == "" {
			outcome = submit.Outcome{Disposition: submit.Committed}
		}
	case "rejected":
		switch {
		case code == "COMMAND_EXECUTION_FAILED" || code == "TIMEOUT" || code == "UNDECLARED_COMMAND_EFFECT":
			outcome = submit.Outcome{Disposition: submit.Failed}
		case declaredUpdateConflict(code, conflict):
			outcome = submit.Outcome{Disposition: submit.NotCommitted, Status: effectcommit.StatusConflict}
		case declaredUpdateRefusal(code, conflict):
			outcome = submit.Outcome{Disposition: submit.NotCommitted}
		}
	}
	return Evidence{Outcome: &outcome, Reread: reread}
}

// declaredUpdateConflict recognizes the conflict answers: an existing conflict
// code with a conflict value that code can carry. A conflict value alone does
// not establish a conflict.
func declaredUpdateConflict(code, conflict string) bool {
	if !isConflictCode(code) {
		return false
	}
	if conflict == "" {
		return true
	}
	if code != "SAVE_EXPECTED_STATE_CONFLICT" {
		return false
	}
	switch conflict {
	case "row-version", "expected-state", "missing":
		return true
	}
	return false
}

// declaredUpdateRefusal recognizes the codes confirmed to be returned before
// any write. A stale Workspace revision is a refusal to run this generated
// program, not a row-version/expected-state conflict of the target row.
func declaredUpdateRefusal(code, conflict string) bool {
	if code == "STALE_WORKSPACE_REVISION" {
		return conflict == "" || conflict == "workspace-revision"
	}
	if conflict != "" {
		return false
	}
	switch code {
	case // generated app
		"METHOD_NOT_ALLOWED", "HOST_NOT_CONFIGURED", "HOST_REFUSED", "OPERATION_INTERNAL_ERROR",
		"INVALID_REQUEST", "KEY_INCOMPLETE", "NOTHING_TO_SET", "PRECONDITION_REQUIRED", "TRANSITION_TARGET_FIXED",
		// Host
		"TRANSITION_UNRESOLVED", "TRANSITION_GUARD_UNRESOLVED", "TRANSITION_GUARD_NOT_SATISFIED",
		"TRANSITION_GUARD_UNDECIDED", "TRANSITION_GUARD_UNAVAILABLE", "TRANSITION_GUARD_EXPECTATION_CONFLICT",
		"TRANSITION_SOURCE_MISMATCH", "WORKSPACE_REVISION_REQUIRED", "TARGET_OUT_OF_SCOPE",
		"TARGET_PERMISSION_DENIED", "TARGET_PERMISSION_UNAVAILABLE", "ENVIRONMENT_PREREQUISITE_MISMATCH",
		"WRITER_MISMATCH", "INVALID_ATTEMPT", "ATTEMPT_UNAVAILABLE", "RECEIPT_UNAVAILABLE",
		// Command
		"COMMAND_NOT_DECLARED", "INVALID_COMMAND_INPUT", "COMMAND_BUSINESS_DENIED", "COMMAND_EXECUTOR_UNAVAILABLE",
		"COMMAND_AUTHORIZER_UNAVAILABLE", "COMMAND_UNAUTHORIZED", "COMMAND_TRANSACTION_BEGIN_FAILED",
		"COMMAND_PERIOD_STATE_UNAVAILABLE", "COMMAND_PERIOD_SCOPE_UNKNOWN", "COMMAND_PERIOD_STATE_FAILED",
		"COMMAND_PERIOD_SCOPE_UNAVAILABLE", "COMMAND_PERIOD_CORRECTION_REQUIRED", "COMMAND_PERIOD_CLOSED",
		"COMMAND_DATASOURCE_READ_ONLY":
		return true
	}
	return false
}
