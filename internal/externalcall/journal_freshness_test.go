package externalcall

import "testing"

func TestRerunConsumesNotFoundInquiry(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	at := mustTime(t)
	first := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, at)
	notFound := Result{Outcome: OutcomeLookupNotFound, Lookup: &LookupResult{Status: 404}}
	inquiry := NewLookupRecord(first, true, plan, notFound, at)
	start := NewIntentRecord(plan, ReplaySameKeyBefore, 2, at)
	done := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 2}}, at)
	for _, records := range [][]Record{
		{first, inquiry, start},
		{first, inquiry, start, done},
	} {
		if _, err := CheckRerun(records, plan); Code(err) != "RERUN_REQUIRES_LOOKUP_RESULT" {
			t.Fatalf("earlier inquiry authorized another send: %v", err)
		}
	}
	fresh := NewLookupRecord(done, true, plan, notFound, at)
	if replay, err := CheckRerun([]Record{first, inquiry, start, done, fresh}, plan); err != nil || replay != ReplaySameKeyBefore {
		t.Fatalf("fresh inquiry was not accepted: replay=%q err=%v", replay, err)
	}
}

func TestRerunRejectsUnknownPriorOutcome(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	at := mustTime(t)
	prior := NewRecord(plan, Result{Outcome: "unrecognized", Attempt: Attempt{Number: 1}}, at)
	inquiry := NewLookupRecord(prior, true, plan, Result{Outcome: OutcomeLookupNotFound, Lookup: &LookupResult{Status: 404}}, at)
	if _, err := CheckRerun([]Record{prior, inquiry}, plan); Code(err) != "RERUN_OF_REFUSED_ATTEMPT" {
		t.Fatalf("unknown outcome authorized a resend: %v", err)
	}
}
