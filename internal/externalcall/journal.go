package externalcall

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// JournalSchemaVersion identifies one appended attempt record.
const JournalSchemaVersion = "tei.external-call-journal/v0"

// Record is one attempt's durable identity. It is what makes a rerun a decision
// about a known prior attempt rather than a second blind send.
type Record struct {
	SchemaVersion string       `json:"schemaVersion"`
	Operation     OperationRef `json:"operation"`
	// RequestHash identifies the request independently of the idempotency key,
	// so a key reused for a different request is detectable.
	RequestHash    string `json:"requestHash"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	Attempt        int    `json:"attempt"`
	Outcome        string `json:"outcome"`
	HTTPStatus     int    `json:"httpStatus,omitempty"`
	ResponseDigest string `json:"responseDigest,omitempty"`
	Replay         string `json:"replay,omitempty"`
	RecordedAt     string `json:"recordedAt"`
}

// RequestHash digests the method, URL and body digest of one plan.
func RequestHash(plan RequestPlan) string {
	bodyDigest := plan.BodyDigest
	if bodyDigest == "" {
		bodyDigest = digestBytes(nil)
	}
	sum := sha256.Sum256([]byte(strings.ToUpper(plan.Method) + "\n" + plan.URL + "\n" + bodyDigest))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ReadJournal reads the JSONL records at path. A missing file is an empty
// journal, not an error: the first attempt has no prior record.
func ReadJournal(path string) ([]Record, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the journal: %w", err)
	}
	defer file.Close()

	var records []Record
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var record Record
		if err := json.Unmarshal([]byte(text), &record); err != nil {
			return nil, fmt.Errorf("journal line %d is not a JSON record: %w", line, err)
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read the journal: %w", err)
	}
	return records, nil
}

// AppendJournal appends one record as a single JSON line.
func AppendJournal(path string, record Record) error {
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode the journal record: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open the journal: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(encoded, byte(10))); err != nil {
		return fmt.Errorf("write the journal record: %w", err)
	}
	return nil
}

// NewRecord builds the record for one result.
func NewRecord(plan RequestPlan, result Result, at time.Time) Record {
	status := 0
	responseDigest := ""
	if result.Response != nil {
		status = result.Response.Status
		responseDigest = result.Response.BodyDigest
	}
	return Record{
		SchemaVersion:  JournalSchemaVersion,
		Operation:      plan.Operation,
		RequestHash:    RequestHash(plan),
		IdempotencyKey: plan.Idempotency.Key,
		Attempt:        result.Attempt.Number,
		Outcome:        result.Outcome,
		HTTPStatus:     status,
		ResponseDigest: responseDigest,
		Replay:         result.Attempt.Replay,
		RecordedAt:     at.UTC().Format(time.RFC3339Nano),
	}
}

// PriorAttempt finds the latest record for the same operation and idempotency
// key. It returns false when the key was never attempted.
func PriorAttempt(records []Record, plan RequestPlan) (Record, bool) {
	var found Record
	ok := false
	for _, record := range records {
		if record.IdempotencyKey != plan.Idempotency.Key || record.IdempotencyKey == "" {
			continue
		}
		if record.Operation.Method != plan.Operation.Method || record.Operation.Path != plan.Operation.Path {
			continue
		}
		found = record
		ok = true
	}
	return found, ok
}

// CheckRerun decides whether a rerun may be sent, before anything leaves the
// process.
//
// The three refusals are separate on purpose: "no prior attempt" is a caller
// mistake; "same key, different request" is a conflict that a resend would hide;
// and "a prior response was already received" may be satisfied by lookup rather
// than by a second send.
func CheckRerun(records []Record, plan RequestPlan) (replay string, err error) {
	if plan.Idempotency.Key == "" {
		return "", newError("RERUN_REQUIRES_IDEMPOTENCY_KEY",
			"a rerun needs -idempotency-key so the prior attempt can be identified")
	}
	prior, ok := PriorAttempt(records, plan)
	if !ok {
		return "", newError("RERUN_WITHOUT_PRIOR_ATTEMPT",
			"no prior attempt for key %q and %s %s exists in the journal",
			plan.Idempotency.Key, upperMethod(plan.Operation.Method), plan.Operation.Path)
	}
	if prior.RequestHash != RequestHash(plan) {
		return "", newError("IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_REQUEST",
			"key %q was used for a different request (%s); reusing it would hide that the two requests differ",
			plan.Idempotency.Key, prior.RequestHash)
	}
	switch prior.Outcome {
	case OutcomeResponseReceived, OutcomeAcceptedPending:
		return "", newError("RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP",
			"the prior attempt for key %q already received a response (status %d); inquire with -lookup before deciding whether another send is needed",
			plan.Idempotency.Key, prior.HTTPStatus)
	}
	return ReplaySameKeyBefore, nil
}

// AttemptNumberFor counts the prior attempts with the same key.
func AttemptNumberFor(records []Record, key string) int {
	number := 0
	for _, record := range records {
		if record.IdempotencyKey == key && key != "" {
			number++
		}
	}
	return number + 1
}
