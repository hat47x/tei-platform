package externalcall

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJournalLockIsExclusiveUntilReleased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	release, err := AcquireJournalLock(path)
	if err != nil {
		t.Fatalf("AcquireJournalLock: %v", err)
	}
	if _, err := AcquireJournalLock(path); Code(err) != "JOURNAL_LOCKED" {
		t.Fatalf("second lock error = %q (%v), want JOURNAL_LOCKED", Code(err), err)
	}
	if err := release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	releaseAgain, err := AcquireJournalLock(path)
	if err != nil {
		t.Fatalf("AcquireJournalLock after release: %v", err)
	}
	if err := releaseAgain(); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func TestJournalRoundTripAndPriorAttempt(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "journal.jsonl")
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	result := Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1, Replay: ReplayFirst}}
	record := NewRecord(plan, result, mustTime(t))
	if err := AppendJournal(path, record); err != nil {
		t.Fatalf("AppendJournal: %v", err)
	}
	records, err := ReadJournal(path)
	if err != nil {
		t.Fatalf("ReadJournal: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	prior, ok := PriorAttempt(records, plan)
	if !ok {
		t.Fatal("PriorAttempt did not find the appended record")
	}
	if prior.RequestHash != RequestHash(plan) {
		t.Fatalf("request hash = %s, want %s", prior.RequestHash, RequestHash(plan))
	}
}

func TestCheckRerunRefusesWithoutPriorAttempt(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	_, err := CheckRerun(nil, plan)
	if Code(err) != "RERUN_WITHOUT_PRIOR_ATTEMPT" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckRerunRefusesKeyReusedForDifferentRequest(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	other := plan
	other.BodyDigest = "sha256:different"
	otherRecord := NewRecord(other, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, mustTime(t))
	_, err := CheckRerun([]Record{otherRecord}, plan)
	if Code(err) != "IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_REQUEST" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckRerunRefusesAfterReceivedResponse(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	record := NewRecord(plan, Result{
		Outcome:  OutcomeResponseReceived,
		Attempt:  Attempt{Number: 1},
		Response: &ResponseObservation{Status: 201},
	}, mustTime(t))
	_, err := CheckRerun([]Record{record}, plan)
	if Code(err) != "RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckRerunRequiresLookupAfterTransportError(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	record := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, mustTime(t))
	_, err := CheckRerun([]Record{record}, plan)
	if Code(err) != "RERUN_REQUIRES_LOOKUP_RESULT" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckRerunAllowsRetryAfterTransportErrorAndNotFoundLookup(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	send := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, mustTime(t))
	lookup := NewLookupRecord(send, true, plan, Result{Outcome: OutcomeLookupNotFound, Lookup: &LookupResult{Status: 404}}, mustTime(t))
	replay, err := CheckRerun([]Record{send, lookup}, plan)
	if err != nil {
		t.Fatalf("CheckRerun: %v", err)
	}
	if replay != ReplaySameKeyBefore {
		t.Fatalf("replay = %s", replay)
	}
}

func TestCheckRerunRefusesObservedLookup(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	send := NewRecord(plan, Result{Outcome: OutcomeServerError, Attempt: Attempt{Number: 1}}, mustTime(t))
	lookup := NewLookupRecord(send, true, plan, Result{Outcome: OutcomeLookupObserved, Lookup: &LookupResult{Status: 200}}, mustTime(t))
	_, err := CheckRerun([]Record{send, lookup}, plan)
	if Code(err) != "RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckRerunRefusesARefusedAttempt(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	record := NewRecord(plan, Result{Outcome: OutcomeAuthRejected, Attempt: Attempt{Number: 1},
		Response: &ResponseObservation{Status: 401}}, mustTime(t))
	_, err := CheckRerun([]Record{record}, plan)
	if Code(err) != "RERUN_OF_REFUSED_ATTEMPT" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckSendRefusesARepeatWithAJournalRecord(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	record := NewRecord(plan, Result{Outcome: OutcomeServerError, Attempt: Attempt{Number: 1}}, mustTime(t))
	err := CheckSend([]Record{record}, plan)
	if Code(err) != "SEND_REPEATS_A_RECORDED_ATTEMPT" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestCheckSendAllowsAKeyWithoutAPriorRecord(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	if err := CheckSend(nil, plan); err != nil {
		t.Fatalf("CheckSend: %v", err)
	}
}

func TestRequestHashIncludesTheNonSecretBindingIdentity(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	planA, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=1", "currency=JPY"}, nil, nil, nil, "K1")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	other := binding
	other.DefaultHeaders = map[string]string{"X-Tenant": "B"}
	planB, err := BuildPlan(contract, other, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=1", "currency=JPY"}, nil, nil, nil, "K1")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if RequestHash(planA) == RequestHash(planB) {
		t.Fatal("a tenant header change did not change the request hash")
	}
}

func TestCheckRerunRequiresIdempotencyKey(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	plan.Idempotency = IdempotencyDescription{}
	_, err := CheckRerun(nil, plan)
	if Code(err) != "RERUN_REQUIRES_IDEMPOTENCY_KEY" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func TestAttemptNumberCountsPriorKeyAttempts(t *testing.T) {
	records := []Record{
		{IdempotencyKey: "K1"},
		{IdempotencyKey: "K1"},
		{IdempotencyKey: "K2"},
	}
	if number := AttemptNumberFor(records, "K1"); number != 3 {
		t.Fatalf("attempt number = %d, want 3", number)
	}
	if number := AttemptNumberFor(records, "K9"); number != 1 {
		t.Fatalf("attempt number for a new key = %d, want 1", number)
	}
}

func TestReadJournalTreatsAMissingFileAsEmpty(t *testing.T) {
	records, err := ReadJournal(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil {
		t.Fatalf("ReadJournal: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("records = %d", len(records))
	}
}

func TestReadJournalRefusesMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.jsonl")
	if err := os.WriteFile(path, []byte("not-json\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := ReadJournal(path); err == nil {
		t.Fatal("a malformed journal line was accepted")
	}
}

func mustTime(t *testing.T) time.Time {
	t.Helper()
	return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
}
