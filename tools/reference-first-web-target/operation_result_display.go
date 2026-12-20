//go:build !tei_repair_only && !tei_api_only

package main

import (
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
	operationresultdisplay "tei/tools/reference-operation-result-display"
)

// customSubmitResultDisplay maps the existing Custom UI Scenario result onto
// the display classification where the user's next action differs from a
// generic Execution error:
//
//   - the Command committed and the later Observation read failed: the write
//     is confirmed, only the display refresh is unconfirmed; the next action is
//     to re-read, never to submit again;
//   - the Commit answer was lost (command-commit-unconfirmed): the outcome is
//     unknown; the next action is the same-operation result lookup.
//
// Other errors keep the existing Execution error rendering. This helper changes
// only the UI classification; it does not change the Scenario runner, the HTTP
// JSON result, or the save path.
func customSubmitResultDisplay(result commandScenarioResult, err error) (operationresultdisplay.View, bool, error) {
	if err == nil {
		return operationresultdisplay.View{}, false, nil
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
