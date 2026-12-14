package execution

import (
	"testing"
)

// TestStepStatusVocabularyIsStated pins the step-status words the run and the
// preflight share. The two callers read the same four words, and C3's
// separation is the point: "settled" is an earlier attempt's finished step,
// "resolved" is this attempt's success, and folding them would make "already
// done" and "it ran" read the same (#6962).
func TestStepStatusVocabularyIsStated(t *testing.T) {
	if StepSettled != "settled" {
		t.Fatalf("StepSettled=%q", StepSettled)
	}
	if StepReady != "ready" {
		t.Fatalf("StepReady=%q", StepReady)
	}
	if StepBlocked != "blocked" {
		t.Fatalf("StepBlocked=%q", StepBlocked)
	}
	if StepNotReached != "not-reached" {
		t.Fatalf("StepNotReached=%q", StepNotReached)
	}
	if StepResolved != "resolved" {
		t.Fatalf("StepResolved=%q", StepResolved)
	}
}
