package notifyoutbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/concern"
	"tei/internal/failure"
)

func fixedNow() time.Time { return time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC) }

func operation() concern.Operation {
	return concern.Operation{Name: "order_entry/order_entry.order_record#sales.submit", RequestID: "req-1"}
}

func TestTheHandlerQueuesAnIntentAndReportsItAsNotAttempted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.jsonl")
	queue := Queue{Path: path, Now: fixedNow}
	observation, err := queue.Handler("notification").Handle(context.Background(), operation())
	if err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}
	if observation.Code != "queued" {
		t.Fatalf("observation code = %q, want queued", observation.Code)
	}
	if observation.Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("delivery = %q, want %q: a queued intent was not attempted, let alone sent", observation.Delivery, concern.DeliveryNotAttempted)
	}
	intents, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(intents) != 1 {
		t.Fatalf("Read() returned %d intents, want 1", len(intents))
	}
	intent := intents[0]
	if intent.Operation != operation().Name || intent.Contribution != "notification" {
		t.Fatalf("intent identity = %+v", intent)
	}
	if intent.Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("queued intent delivery = %q, want %q", intent.Delivery, concern.DeliveryNotAttempted)
	}
	if intent.RequestedAt != "2026-12-09T03:00:00Z" {
		t.Fatalf("requestedAt = %q, want the injected clock", intent.RequestedAt)
	}
	if intent.Message != operation().Name {
		t.Fatalf("default message = %q, want the operation identity", intent.Message)
	}
}

func TestTheMessageBuilderReceivesOnlyTheOperationIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.jsonl")
	queue := Queue{Path: path, Now: fixedNow, Message: func(operation concern.Operation) string {
		return "operation " + operation.Name + " applied"
	}}
	if _, err := queue.Handler("notification").Handle(context.Background(), operation()); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	intents, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if intents[0].Message != "operation order_entry/order_entry.order_record#sales.submit applied" {
		t.Fatalf("message = %q", intents[0].Message)
	}
}

func TestAnUnwritableOutboxIsATechnicalFailureWithAnUnknownIntent(t *testing.T) {
	// A directory path cannot be opened as a file, so the append fails.
	directory := t.TempDir()
	queue := Queue{Path: directory, Now: fixedNow}
	observation, err := queue.Handler("notification").Handle(context.Background(), operation())
	if err == nil {
		t.Fatal("Handle() error = nil, want an append failure")
	}
	if observation.Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("observation delivery = %q, want %q even when the append failed", observation.Delivery, concern.DeliveryNotAttempted)
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_OUTBOX_APPEND_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_OUTBOX_APPEND_FAILED", classified.FailureCode())
	}
	if classified.Kind() != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure", classified.Kind())
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q: the outbox has to be looked at before queueing again", classified.Retryable(), failure.LookupFirst)
	}
	if !classified.HasEffectUnknown() {
		t.Fatal("HasEffectUnknown = false, want true: the append may have written a partial intent")
	}
}

func TestAnOptionalNotificationWhoseQueueWriteMayBeUnknownStopsTheChain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "is-a-directory")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("prepare directory fixture: %v", err)
	}
	queue := Queue{Path: path, Now: fixedNow}
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "notification",
			Kind:     concern.KindNotification,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: false,
			Contract: "tei.concern/v1",
			Handler:  queue.Handler("notification"),
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	engine := concern.Engine{Plan: plan}
	result, runErr := engine.Run(context.Background(), operation(), func(context.Context) (concern.Outcome, error) {
		return concern.Outcome{EffectApplied: true}, nil
	})
	if runErr == nil {
		t.Fatal("Run() error = nil, want a stop: the intent may already be appended")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "CONCERN_OBSERVER_UNRESOLVED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_UNRESOLVED", classified.FailureCode())
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}
	if record, found := records(result, "notification"); !found || record.Status != concern.StatusFailed {
		t.Fatalf("notification record = %+v (found=%v), want failed", record, found)
	}
}

// records finds a record by contribution ID.
func records(result concern.Result, contribution string) (concern.Record, bool) {
	for _, record := range result.Records {
		if record.Contribution == contribution {
			return record, true
		}
	}
	return concern.Record{}, false
}

func TestAMissingOutboxReadsAsEmpty(t *testing.T) {
	intents, err := Read(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil {
		t.Fatalf("Read() error = %v, want nil", err)
	}
	if len(intents) != 0 {
		t.Fatalf("Read() returned %d intents, want 0", len(intents))
	}
}

func TestADamagedLineIsAnErrorAndTheEarlierIntentsAreReturned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.jsonl")
	if err := os.WriteFile(path, []byte("{\"operation\":\"first\",\"delivery\":\"not-attempted\"}\nnot-json\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	intents, err := Read(path)
	if err == nil {
		t.Fatal("Read() error = nil, want a damaged-line error")
	}
	if len(intents) != 1 || intents[0].Operation != "first" {
		t.Fatalf("intents before the damage = %+v", intents)
	}
}

func TestTheEngineRecordsTheQueuedNotificationThroughTheOutbox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.jsonl")
	queue := Queue{Path: path, Now: fixedNow}
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "notification",
			Kind:     concern.KindNotification,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  queue.Handler("notification"),
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	sink := &captureSink{}
	engine := concern.Engine{Plan: plan, Sink: sink}
	result, runErr := engine.Run(context.Background(), operation(), func(context.Context) (concern.Outcome, error) {
		return concern.Outcome{EffectApplied: true}, nil
	})
	if runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if result.Transaction != concern.TransactionNone {
		t.Fatalf("transaction state = %q, want none", result.Transaction)
	}
	if len(sink.records) != 1 {
		t.Fatalf("records = %d, want 1", len(sink.records))
	}
	record := sink.records[0]
	if record.Status != concern.StatusApplied {
		t.Fatalf("record status = %q, want applied", record.Status)
	}
	if record.Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("record delivery = %q, want %q", record.Delivery, concern.DeliveryNotAttempted)
	}
	if !record.EffectApplied {
		t.Fatal("the notification record did not copy the committed effect report")
	}
	intents, readErr := Read(path)
	if readErr != nil {
		t.Fatalf("Read() error = %v", readErr)
	}
	if len(intents) != 1 || intents[0].Contribution != "notification" {
		t.Fatalf("outbox = %+v, want one queued notification", intents)
	}
}

// captureSink records the plan's records.
type captureSink struct{ records []concern.Record }

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}
