//go:build !tei_repair_only && !tei_api_only

package main

import (
	"errors"
	"strings"

	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
	operationresultdisplay "tei/tools/reference-operation-result-display"
)

// customSubmitResultDisplay maps the existing Custom UI Scenario result onto
// the display classification where the user's next action differs from a
// generic Execution error:
//
//   - known conflict, denial, or replay: the existing submit.Outcome Status is
//     carried through the reference runner as a wrapped sentinel;
//   - the Command committed and the later Observation read failed: the write
//     is confirmed, only the display refresh is unconfirmed; the next action is
//     to re-read, never to submit again;
//   - the Commit answer was lost (command-commit-unconfirmed): the outcome is
//     unknown. This reference UI has no result-lookup entry and the result has
//     no operation ID, so the display says lookup is unavailable and offers no
//     resend instead of pointing at a lookup the person cannot use.
//
// Other errors keep the existing Execution error rendering. This helper changes
// only the UI classification; it does not change the HTTP JSON result or the
// save path.
func customSubmitResultDisplay(result commandScenarioResult, err error) (operationresultdisplay.View, bool, error) {
	if err == nil {
		return operationresultdisplay.View{}, false, nil
	}

	// Specific wrapped sentinels first: each also matches
	// errOrderNotSubmittable.
	switch {
	case errors.Is(err, errOrderVersionConflict):
		return customSubmitDisplayForStatus(effectcommit.StatusConflict)
	case errors.Is(err, errOrderDenied):
		return customSubmitDisplayForStatus(effectcommit.StatusDenied)
	case errors.Is(err, errOrderAlreadySubmitted):
		return customSubmitDisplayForStatus(effectcommit.StatusReplayed)
	case errors.Is(err, errOrderNotSubmittable):
		// A direct Store or an early runner refusal did not state which of the
		// three it was. Show the known no-write refusal without inventing one.
		return customSubmitDisplayForStatus(effectcommit.StatusDenied)
	}

	switch result.Stage {
	case "observation":
		// Only a completed Command whose separate Observation did not run is
		// this class. A missing Command is not a confirmed write.
		if result.Command == nil || result.Observation != nil {
			return operationresultdisplay.View{}, false, nil
		}
		committed := submit.Classify(effectcommit.Result{Status: effectcommit.StatusCommitted}, nil)
		view, classifyErr := operationresultdisplay.Classify(operationresultdisplay.Evidence{
			Outcome: &committed,
			Reread:  operationresultdisplay.ReadOutcome{Attempted: true, Failed: true},
		})
		if classifyErr != nil {
			return operationresultdisplay.View{}, false, classifyErr
		}
		return view, true, nil
	case "command-commit-unconfirmed":
		unknown := submit.Classify(effectcommit.Result{}, &effectcommit.CommitUncertainError{
			Cause: err,
		})
		view, classifyErr := operationresultdisplay.Classify(operationresultdisplay.Evidence{
			Outcome: &unknown,
		})
		if classifyErr != nil {
			return operationresultdisplay.View{}, false, classifyErr
		}
		return view, true, nil
	default:
		return operationresultdisplay.View{}, false, nil
	}
}

// customSubmitCommandWasAttempted reports whether this page is after a
// Command was invoked (or may have been). A validation or authorization denial
// before the Command keeps the input form so the person can correct the
// condition; after a Command, the page must not invite the same operation again.
func customSubmitCommandWasAttempted(result commandScenarioResult) bool {
	if result.Command != nil || result.Stage == "completed" || result.Stage == "observation" {
		return true
	}
	return strings.HasPrefix(result.Stage, "command-")
}

// customSubmitNoResendNotice is the notice shown in place of the input form
// after a Command was attempted. It never invites the same operation again; the
// next action comes from the display classification.
func customSubmitNoResendNotice(result commandScenarioResult, hasNotice bool, view operationresultdisplay.View) string {
	if hasNotice {
		if view.LookupUnavailable {
			return "照会入口が使えないため結果を確認できません。同じ操作を再送しないでください。"
		}
		switch view.Category {
		case operationresultdisplay.CategoryConfirmed:
			return "操作は確定しました。同じ操作を再送しないでください。"
		case operationresultdisplay.CategoryConfirmedRereadFailed:
			return "操作は確定しています。再送せず、一覧を読み直してください。"
		case operationresultdisplay.CategoryConfirmedRecordUnconfirmed:
			return "書込みは確定しています。再送せず、結果を確認してください。"
		case operationresultdisplay.CategoryOutcomeUnknown:
			return "結果を確認する前に再送しないでください。"
		case operationresultdisplay.CategoryKnownConflict:
			return "この競合を確認してから、必要な場合だけ新しい操作を行ってください。"
		case operationresultdisplay.CategoryKnownRejection:
			return "この拒否を確認してから、必要な場合だけ新しい操作を行ってください。"
		case operationresultdisplay.CategoryReplayed:
			return "この操作は既に確定しています。再送しないでください。"
		}
	}
	if result.Stage == "completed" {
		return "操作は完了しました。同じ操作を再送しないでください。"
	}
	return "結果を確認する前に再送しないでください。"
}

// customSubmitDisplayForStatus turns one existing effectcommit status into the
// display view through the same target-neutral submit classifier the runner's
// mapSubmitOutcome uses.
func customSubmitDisplayForStatus(status effectcommit.Status) (operationresultdisplay.View, bool, error) {
	outcome := submit.Classify(effectcommit.Result{Status: status}, nil)
	view, err := operationresultdisplay.Classify(operationresultdisplay.Evidence{Outcome: &outcome})
	if err != nil {
		return operationresultdisplay.View{}, false, err
	}
	return view, true, nil
}
