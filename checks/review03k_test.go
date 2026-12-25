package operationresultdisplay

// Review only (not for merge). The answers the Host gives to a lookup (#9433), read
// through the display's own adapter with FromLookup set (#9372).

import "testing"

func TestReview03KHostLookupAnswers(t *testing.T) {
	for _, c := range []struct{ status, code, want string }{
		{"applied", "LOOKUP_CONFIRMED", "confirmed"},
		{"unknown", "LOOKUP_NOT_RECORDED", "unknown"},
		{"unknown", "LOOKUP_UNAVAILABLE", "unknown"},
		{"rejected", "TARGET_PERMISSION_DENIED", "unknown"},
		{"rejected", "TARGET_PERMISSION_UNAVAILABLE", "unknown"},
		{"rejected", "TARGET_OUT_OF_SCOPE", "unknown"},
		{"rejected", "STALE_WORKSPACE_REVISION", "unknown"},
		{"rejected", "INVALID_REQUEST", "unknown"},
		{"rejected", "WRITER_MISMATCH", "unknown"},
		{"rejected", "INVALID_ATTEMPT", "unknown"},
		{"rejected", "ATTEMPT_MODE_MISMATCH", "unknown"},
		{"rejected", "ATTEMPT_UNAVAILABLE", "unknown"},
		{"rejected", "RECEIPT_UNAVAILABLE", "unknown"},
	} {
		t.Run(c.code, func(t *testing.T) {
			ev := DeclaredUpdateAnswerEvidence(c.status, c.code, "", ReadOutcome{})
			ev.FromLookup, ev.OperationID = true, "attempt"
			view, err := Classify(ev)
			t.Logf("RESULT %s %s: %s write=%s resendAllowed=%v err=%v", c.status, c.code, view.Category, view.Write, view.ResendAllowed, err)
			if view.ResendAllowed {
				t.Error("a lookup answer allows a resend")
			}
			if c.want == "confirmed" && view.Write != "applied-confirmed" {
				t.Error("a confirmed lookup is not shown as confirmed")
			}
			if c.want == "unknown" && view.Write != "unknown" && view.Write != "not-established" {
				t.Error("a refused lookup is shown as proof that nothing was written")
			}
		})
	}
}
