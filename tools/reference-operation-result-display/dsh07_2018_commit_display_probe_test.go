package operationresultdisplay

import "testing"

// DSH-07 probe for #9512: the answers the Host now returns for a COMMIT that
// the database refused must not be shown as an unknown outcome, and the ones
// whose result is unknown must stay unknown. This checks the display boundary
// only (no database).
func TestDSH07CommitRefusalDisplayClassification(t *testing.T) {
	for _, c := range []struct {
		name, status, code, conflict string
		want                         Category
	}{
		{"commit constraint refusal", "rejected", "COMMAND_BUSINESS_DENIED", "", CategoryKnownRejection},
		{"commit serialization or deadlock", "rejected", "COMMAND_RESOURCE_CONFLICT", "", CategoryKnownConflict},
		{"commit trigger exception", "rejected", "COMMAND_EXECUTION_FAILED", "", CategoryFailed},
		{"commit answer lost", "unknown", "COMMAND_EFFECT_UNKNOWN", "", CategoryOutcomeUnknown},
	} {
		view, err := Classify(DeclaredUpdateAnswerEvidence(c.status, c.code, c.conflict, ReadOutcome{}))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("%s: status=%s code=%s → category=%s write=%s action=%s resendAllowed=%t", c.name, c.status, c.code, view.Category, view.Write, view.Action, view.ResendAllowed)
		if view.Category != c.want {
			t.Errorf("%s: category=%s, want %s", c.name, view.Category, c.want)
		}
		if view.ResendAllowed {
			t.Errorf("%s: display allows a blind resend", c.name)
		}
	}
}
