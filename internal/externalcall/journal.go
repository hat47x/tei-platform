package externalcall

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// JournalSchemaVersion identifies one appended attempt record.
const JournalSchemaVersion = "tei.external-call-journal/v0"

// Record is one attempt's durable identity. It is what makes a rerun a decision
// about a known prior attempt rather than a second blind send.
type Record struct {
	SchemaVersion string `json:"schemaVersion"`
	// Kind is send or lookup. An old record without a kind is a send.
	Kind string `json:"kind,omitempty"`
	// Phase is started or completed. A started record with no completion is a
	// crashed or unreadable outcome, not "nothing was sent".
	Phase     string       `json:"phase,omitempty"`
	Operation OperationRef `json:"operation"`
	// RequestHash identifies the request independently of the idempotency key,
	// so a key reused for a different request is detectable.
	RequestHash string `json:"requestHash"`
	// BindingIdentity binds a lookup to the same receiver configuration as
	// the original send. Legacy records without it cannot authorize a rerun.
	BindingIdentity string `json:"bindingIdentity,omitempty"`
	IdempotencyKey  string `json:"idempotencyKey,omitempty"`
	Attempt         int    `json:"attempt"`
	Outcome         string `json:"outcome"`
	HTTPStatus      int    `json:"httpStatus,omitempty"`
	ResponseDigest  string `json:"responseDigest,omitempty"`
	Replay          string `json:"replay,omitempty"`
	RecordedAt      string `json:"recordedAt"`
}

// Journal record vocabulary.
const (
	recordKindSend   = "send"
	recordKindLookup = "lookup"
	recordPhaseStart = "started"
	recordPhaseDone  = "completed"
	outcomePending   = "pending"
)

// RequestHash digests the method, URL, body digest and binding identity of one
// plan. The binding identity is what keeps two sends with the same URL and body
// but different tenant headers, media type or credential route from sharing a
// hash.
func RequestHash(plan RequestPlan) string {
	bodyDigest := plan.BodyDigest
	if bodyDigest == "" {
		bodyDigest = digestBytes(nil)
	}
	sum := sha256.Sum256([]byte(strings.ToUpper(plan.Method) + "\n" + plan.URL + "\n" + bodyDigest + "\n" + plan.BindingIdentity))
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
		// Unknown record vocabulary must not be silently skipped by the
		// replay decision. Empty kind and phase are supported legacy v0.
		if record.SchemaVersion != JournalSchemaVersion {
			return nil, fmt.Errorf("journal line %d has an unsupported schema version", line)
		}
		if record.Kind != "" && record.Kind != recordKindSend && record.Kind != recordKindLookup {
			return nil, fmt.Errorf("journal line %d has an unsupported record kind", line)
		}
		if record.Phase != "" && record.Phase != recordPhaseStart && record.Phase != recordPhaseDone {
			return nil, fmt.Errorf("journal line %d has an unsupported record phase", line)
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read the journal: %w", err)
	}
	return records, nil
}

// CanonicalJournalPath resolves an existing journal or the directory of a
// journal that has not yet been created. Reject dangling symlinks and
// non-regular files rather than deriving a second lock from an alias.
func CanonicalJournalPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		info, statErr := os.Stat(resolved)
		if statErr != nil {
			return "", statErr
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("journal must be a regular file")
		}
		return resolved, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if _, statErr := os.Lstat(absolute); !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("journal path cannot be resolved")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(absolute)), nil
}

// AcquireJournalLock takes an exclusive journal lock for the duration of one
// attempt. It keeps two processes from both writing an intent and sending with
// the same key. The lock is a sibling file, so the journal itself stays append-
// only. A crashed process can leave the lock behind; the caller sees
// JOURNAL_LOCKED rather than a silently concurrent send.
func AcquireJournalLock(path string) (release func() error, err error) {
	path, err = CanonicalJournalPath(path)
	if err != nil {
		return nil, fmt.Errorf("resolve the journal: %w", err)
	}
	// A sibling lock cannot identify two different hardlink names for the
	// same inode. Reject such journals rather than deriving independent locks.
	existing, openErr := os.Open(path)
	if openErr == nil {
		linkErr := requireSingleJournalLink(existing)
		closeErr := existing.Close()
		if linkErr != nil {
			return nil, newError("JOURNAL_LINK_INVALID", "%v", linkErr)
		}
		if closeErr != nil {
			return nil, closeErr
		}
	} else if !errors.Is(openErr, os.ErrNotExist) {
		return nil, openErr
	}
	lockPath := path + ".lock"
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, newError("JOURNAL_LOCKED",
				"journal %s is locked by another attempt; wait for it or inspect %s", path, lockPath)
		}
		return nil, fmt.Errorf("lock the journal: %w", err)
	}
	fmt.Fprintf(file, "pid=%d\nacquiredAt=%s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano))
	if closeErr := file.Close(); closeErr != nil {
		os.Remove(lockPath)
		return nil, fmt.Errorf("close the journal lock: %w", closeErr)
	}
	return func() error {
		return os.Remove(lockPath)
	}, nil
}

// AppendJournal appends one record as a single JSON line.
func AppendJournal(path string, record Record) error {
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode the journal record: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open the journal: %w", err)
	}
	if err := requireSingleJournalLink(file); err != nil {
		_ = file.Close()
		return newError("JOURNAL_LINK_INVALID", "%v", err)
	}
	payload := append(encoded, byte(10))
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("inspect the journal: %w", err)
	}
	if info.Size() > 0 {
		var last [1]byte
		if _, err := file.ReadAt(last[:], info.Size()-1); err != nil {
			_ = file.Close()
			return fmt.Errorf("inspect the journal tail: %w", err)
		}
		if last[0] != '\n' {
			// A complete final record without a newline is readable, but
			// directly appending another object would corrupt both records.
			// Never repair a truncated record by silently appending to it.
			if _, err := ReadJournal(path); err != nil {
				_ = file.Close()
				return fmt.Errorf("refuse to append to an incomplete journal: %w", err)
			}
			payload = append([]byte{'\n'}, payload...)
		}
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		return fmt.Errorf("write the journal record: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync the journal record: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close the journal record: %w", err)
	}
	return nil
}

// NewIntentRecord is the durable pre-send record. It is appended before the
// request leaves the process, so a crash after send leaves a record that says
// the outcome is unknown rather than no attempt at all.
func NewIntentRecord(plan RequestPlan, replay string, attempt int, at time.Time) Record {
	return Record{
		SchemaVersion:   JournalSchemaVersion,
		Kind:            recordKindSend,
		Phase:           recordPhaseStart,
		Operation:       plan.Operation,
		RequestHash:     RequestHash(plan),
		BindingIdentity: plan.BindingIdentity,
		IdempotencyKey:  plan.Idempotency.Key,
		Attempt:         attempt,
		Outcome:         outcomePending,
		Replay:          replay,
		RecordedAt:      at.UTC().Format(time.RFC3339Nano),
	}
}

// NewRecord builds the completion record for one result.
func NewRecord(plan RequestPlan, result Result, at time.Time) Record {
	status := 0
	responseDigest := ""
	if result.Response != nil {
		status = result.Response.Status
		responseDigest = result.Response.BodyDigest
	}
	return Record{
		SchemaVersion:   JournalSchemaVersion,
		Kind:            recordKindSend,
		Phase:           recordPhaseDone,
		Operation:       plan.Operation,
		RequestHash:     RequestHash(plan),
		BindingIdentity: plan.BindingIdentity,
		IdempotencyKey:  plan.Idempotency.Key,
		Attempt:         result.Attempt.Number,
		Outcome:         result.Outcome,
		HTTPStatus:      status,
		ResponseDigest:  responseDigest,
		Replay:          result.Attempt.Replay,
		RecordedAt:      at.UTC().Format(time.RFC3339Nano),
	}
}

// NewLookupRecord builds the record for one result inquiry. It is a separate
// kind so a lookup can permit a later rerun without being mistaken for a send.
func NewLookupRecord(prior Record, priorFound bool, plan RequestPlan, result Result, at time.Time) Record {
	status := 0
	responseDigest := ""
	if result.Lookup != nil {
		status = result.Lookup.Status
		responseDigest = result.Lookup.BodyDigest
	}
	record := Record{
		SchemaVersion:   JournalSchemaVersion,
		Kind:            recordKindLookup,
		Phase:           recordPhaseDone,
		BindingIdentity: plan.BindingIdentity,
		Operation:       plan.Operation,
		IdempotencyKey:  plan.Idempotency.Key,
		Outcome:         result.Outcome,
		HTTPStatus:      status,
		ResponseDigest:  responseDigest,
		RecordedAt:      at.UTC().Format(time.RFC3339Nano),
	}
	if priorFound && sameLookupBinding(prior, plan) {
		record.Operation = prior.Operation
		record.RequestHash = prior.RequestHash
		record.IdempotencyKey = prior.IdempotencyKey
	}
	return record
}

// sameLookupBinding refuses to infer the receiver identity from a legacy
// record or an inquiry made with a different binding.
func sameLookupBinding(prior Record, plan RequestPlan) bool {
	return prior.BindingIdentity != "" && prior.BindingIdentity == plan.BindingIdentity
}

// CheckLookupBinding validates a recorded attempt before making its inquiry.
// A standalone inquiry with no prior attempt remains an observation only.
func CheckLookupBinding(prior Record, priorFound bool, plan RequestPlan) error {
	if priorFound && !sameLookupBinding(prior, plan) {
		return newError("LOOKUP_BINDING_MISMATCH", "the inquiry binding differs from the recorded send or its identity is unavailable")
	}
	return nil
}

// PriorAttempt finds the latest send record for the same operation, key and
// request hash. A lookup record never answers this question.
func PriorAttempt(records []Record, plan RequestPlan) (Record, bool) {
	var found Record
	ok := false
	for _, record := range records {
		if record.Kind != "" && record.Kind != recordKindSend {
			continue
		}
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

// LatestLookup finds an inquiry after the most recent send record for this
// operation and key. A new send consumes any earlier not-found observation.
func LatestLookup(records []Record, plan RequestPlan) (Record, bool) {
	for i := len(records) - 1; i >= 0; i-- {
		record := records[i]
		if record.IdempotencyKey != plan.Idempotency.Key || record.IdempotencyKey == "" ||
			record.Operation.Method != plan.Operation.Method || record.Operation.Path != plan.Operation.Path {
			continue
		}
		if record.Kind == "" || record.Kind == recordKindSend {
			break
		}
		if record.Kind == recordKindLookup && record.RequestHash == RequestHash(plan) &&
			sameLookupBinding(record, plan) {
			return record, true
		}
	}
	return Record{}, false
}

// CheckSend refuses a normal send that would repeat a recorded attempt. The
// caller who intends a repeat must say -rerun, and that path is checked against
// the prior outcome and inquiry separately.
func CheckSend(records []Record, plan RequestPlan) error {
	if plan.Idempotency.Key == "" {
		return nil
	}
	prior, ok := PriorAttempt(records, plan)
	if !ok {
		return nil
	}
	if prior.RequestHash != RequestHash(plan) {
		return newError("IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_REQUEST",
			"key %q was used for a different request (%s); reusing it would hide that the two requests differ",
			plan.Idempotency.Key, prior.RequestHash)
	}
	return newError("SEND_REPEATS_A_RECORDED_ATTEMPT",
		"key %q already has a recorded attempt (outcome %s); use -rerun after -lookup, or choose a new key",
		plan.Idempotency.Key, prior.Outcome)
}

// CheckRerun decides whether a rerun may be sent, before anything leaves the
// process.
//
// A refusal that could be answered by inquiry asks for it first. Only a lookup
// that reports not-found permits the resend; an observed inquiry is not a
// licence to send again.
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
	case OutcomeAuthRejected, OutcomeRequestRejected, OutcomeEndpointRejected,
		OutcomeResponseNonconforming, OutcomeUnexpectedStatus:
		return "", newError("RERUN_OF_REFUSED_ATTEMPT",
			"the prior attempt for key %q was refused (outcome %s); a resend of the same request would be refused for the same reason",
			plan.Idempotency.Key, prior.Outcome)
	case OutcomeTransportError, OutcomeServerError, outcomePending:
		// These outcomes require a new inquiry before any resend.
	default:
		return "", newError("RERUN_OF_REFUSED_ATTEMPT", "the prior outcome does not authorize a resend")
	}
	lookup, ok := LatestLookup(records, plan)
	if !ok {
		return "", newError("RERUN_REQUIRES_LOOKUP_RESULT",
			"the prior attempt for key %q has outcome %s; inquire with -lookup and record the inquiry before resending",
			plan.Idempotency.Key, prior.Outcome)
	}
	switch lookup.Outcome {
	case OutcomeLookupNotFound:
		return ReplaySameKeyBefore, nil
	case OutcomeLookupObserved:
		return "", newError("RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP",
			"the inquiry for key %q already observed a response (status %d); do not resend",
			plan.Idempotency.Key, lookup.HTTPStatus)
	default:
		return "", newError("RERUN_REQUIRES_LOOKUP_RESULT",
			"the inquiry for key %q did not report not-found (outcome %s); resending is not authorized by it",
			plan.Idempotency.Key, lookup.Outcome)
	}
}

// AttemptNumberFor counts the prior sends with the same key. Started intents
// count; completion records do not double-count them.
func AttemptNumberFor(records []Record, key string) int {
	number := 0
	for _, record := range records {
		if record.IdempotencyKey != key || key == "" {
			continue
		}
		if record.Kind == recordKindLookup || record.Phase == recordPhaseDone {
			continue
		}
		number++
	}
	return number + 1
}
