package operationresultdisplay

import (
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// DeclaredUpdateAnswerEvidence adapts the response fields shared by the Host's
// webcomposition.DeclaredUpdateAnswer and the generated operationAnswer to the
// existing result types this package already reads.
//
// It adds no result or classification vocabulary: an applied answer becomes a
// committed submit.Outcome, a row-version/expected-state refusal becomes a
// not-committed outcome with an effectcommit conflict status, a result unknown
// answer becomes an uncertain outcome. A rejected answer whose code reports a
// failure after the executor was reached does not establish that nothing was
// written: it becomes a failed or uncertain outcome, even beside a conflict
// value. Every other rejected answer is a not-committed outcome without a Runner
// status (the boundary established that nothing was written). The existing
// Classify then supplies display text, actions and resend policy. Message is
// deliberately not part of the input: provider text is not classification
// evidence and is not shown.
//
// reread is the client's separate read observation. A failed reread after a
// committed answer keeps the write confirmed and uses the existing
// confirmed-reread-failed class; it never turns an unknown answer into a
// confirmed one.
//
// The answer carries no per-operation ID or authorized lookup entry, so an
// unknown outcome has lookup-unavailable and resend=never. An unrecognized
// status or an applied answer with a rejection code is treated as uncertain
// rather than guessed successful or rejected. The HTTP status is not read
// here: the generated app already turns transport/read failures and an
// untrusted Host response into status=unknown before this boundary.
func DeclaredUpdateAnswerEvidence(status, code, conflict string, reread ReadOutcome) Evidence {
	var outcome submit.Outcome
	switch status {
	case "applied":
		if code == "" && conflict == "" {
			outcome = submit.Outcome{Disposition: submit.Committed}
		} else {
			outcome = submit.Outcome{Disposition: submit.Uncertain}
		}
	case "rejected":
		switch code {
		case "COMMAND_EXECUTION_FAILED", "TIMEOUT":
			outcome = submit.Outcome{Disposition: submit.Failed}
		case "COMMAND_EFFECT_UNKNOWN", "COMMAND_PARTIAL_SUCCESS", "COMMAND_RECORD_FAILED", "PROVIDER_PARTIAL":
			outcome = submit.Outcome{Disposition: submit.Uncertain}
		default:
			outcome = submit.Outcome{Disposition: submit.NotCommitted}
			if declaredUpdateConflict(code, conflict) {
				outcome.Status = effectcommit.StatusConflict
			}
		}
	case "unknown":
		outcome = submit.Outcome{Disposition: submit.Uncertain}
	default:
		outcome = submit.Outcome{Disposition: submit.Uncertain}
	}
	return Evidence{Outcome: &outcome, Reread: reread}
}

// declaredUpdateConflict recognizes the existing conflict answers. A stale
// Workspace revision is a refusal to run this generated program, not a
// row-version/expected-state conflict: it is shown as a known rejection, not
// as a known conflict of the target row.
func declaredUpdateConflict(code, conflict string) bool {
	if code == "STALE_WORKSPACE_REVISION" || conflict == "workspace-revision" {
		return false
	}
	switch conflict {
	case "row-version", "expected-state", "missing":
		return true
	}
	return isConflictCode(code)
}
