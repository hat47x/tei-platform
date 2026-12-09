package reggov

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/concern/commandwrap"
	"tei/internal/concern/notifyoutbox"
	"tei/internal/concern/sinkjsonl"
	"tei/internal/core"
	"tei/internal/ir"
)

// concernContract is the versioned word these contributions implement. It is
// required by concern.Resolve: a contribution with no contract version cannot be
// reopened or verified later.
const concernContract = "tei.concern/v1"

// commandRequest is the command boundary request for one capability, using the
// pattern and input the example declares.
func commandRequest(t *testing.T, capability string) command.Request {
	t.Helper()
	pattern, input, ok := commandFor(capability)
	if !ok {
		t.Fatalf("capability %s is not declared by the example", capability)
	}
	return command.Request{
		Application: effectApplication,
		Pattern:     core.CanonicalID(pattern),
		Capability:  core.CanonicalID(capability),
		Inputs:      map[string]string{input: "EX-1"},
	}
}

// wrapWithConcern applies the cross-cutting concern plan around the existing
// command boundary. The plan declares two after-effect observers and no
// authorization: the command boundary owns that decision.
func wrapWithConcern(t *testing.T, world ir.World, f *effectFixture, record exceptionRecord, journal, outbox string) commandwrap.CommandInvoke {
	t.Helper()
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "governance.audit.after_effect",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    1,
			Required: true,
			Contract: concernContract,
			Handler: concern.HandlerFunc(func(_ context.Context, operation concern.Operation) (concern.Observation, error) {
				// The projection is the operation identity and a count. It is not
				// the exception record: no approver name, dates or payload are
				// copied into the audit record.
				return concern.Observation{
					Code:    "governance.exception.observed",
					Message: "after-effect audit of " + operation.Name,
					Counts:  map[string]int64{"records": 1},
				}, nil
			}),
		},
		{
			ID:       "governance.notification.after_effect",
			Kind:     concern.KindNotification,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    2,
			Required: false,
			Contract: concernContract,
			Handler:  notifyoutbox.Queue{Path: outbox}.Handler("governance.notification.after_effect"),
		},
	})
	if err != nil {
		t.Fatalf("cannot resolve the concern plan: %v", err)
	}
	wrapped, err := commandwrap.WrapInvoker(
		newEffectInvoker(world, f.provider, prepared(t, grantRequest, record, 0), true),
		concern.Engine{Plan: plan, Sink: sinkjsonl.Sink{Path: journal}},
	)
	if err != nil {
		t.Fatalf("cannot wrap the command boundary: %v", err)
	}
	return wrapped
}

// TestRegulationGovernanceConcernAuditAfterEffect applies the merged
// cross-cutting concern chain (PR #8001) around the existing command boundary.
//
// A committed grant is observed after the effect by an audit record and a
// notification intent. A business refusal is recorded as not-reached and queues
// no notification for work that never happened. The audit projection carries no
// business values: the engine does not give a contribution the payload, and the
// handler copies only the operation identity and a count.
func TestRegulationGovernanceConcernAuditAfterEffect(t *testing.T) {
	world := governanceWorld(t)
	ctx := context.Background()
	f := openEffectFixture(t)
	dir := t.TempDir()

	t.Run("committed grant is audited after the effect", func(t *testing.T) {
		journal := filepath.Join(dir, "grant-concern.jsonl")
		outbox := filepath.Join(dir, "grant-outbox.jsonl")
		wrapped := wrapWithConcern(t, world, f, validRecord(), journal, outbox)
		if _, err := wrapped(ctx, commandRequest(t, grantCapability)); err != nil {
			t.Fatalf("the wrapped command failed: %v", err)
		}
		records, err := sinkjsonl.Read(journal)
		if err != nil || len(records) != 2 {
			t.Fatalf("records = %+v err=%v, want two", records, err)
		}
		audit, notification := records[0], records[1]
		if audit.Kind != concern.KindAudit || audit.Join != concern.JoinAfterEffect || audit.Status != concern.StatusApplied {
			t.Fatalf("audit record = %+v", audit)
		}
		if audit.Code != "governance.exception.observed" || audit.Counts["records"] != 1 {
			t.Fatalf("audit projection = %+v", audit)
		}
		if notification.Kind != concern.KindNotification || notification.Status != concern.StatusApplied {
			t.Fatalf("notification record = %+v", notification)
		}
		if notification.Delivery != concern.DeliveryNotAttempted {
			t.Fatalf("notification delivery = %q, want %q", notification.Delivery, concern.DeliveryNotAttempted)
		}
		raw, err := os.ReadFile(journal)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{"sato", "suzuki", "2026-04-01"} {
			if strings.Contains(string(raw), value) {
				t.Fatalf("the audit journal carries the record value %q", value)
			}
		}
		intents, err := notifyoutbox.Read(outbox)
		if err != nil || len(intents) != 1 {
			t.Fatalf("intents = %+v err=%v", intents, err)
		}
		if intents[0].Delivery != concern.DeliveryNotAttempted {
			t.Fatalf("queued intent claims delivery %q", intents[0].Delivery)
		}
	})

	t.Run("business refusal is not audited as applied and queues nothing", func(t *testing.T) {
		journal := filepath.Join(dir, "refusal-concern.jsonl")
		outbox := filepath.Join(dir, "refusal-outbox.jsonl")
		record := validRecord()
		record.ValidTo = "2026-03-31"
		wrapped := wrapWithConcern(t, world, f, record, journal, outbox)
		if _, err := wrapped(ctx, commandRequest(t, grantCapability)); err == nil {
			t.Fatal("a refusal was reported as success")
		}
		records, err := sinkjsonl.Read(journal)
		if err != nil || len(records) != 2 {
			t.Fatalf("records = %+v err=%v, want two", records, err)
		}
		for _, record := range records {
			if record.Status == concern.StatusApplied {
				t.Fatalf("an observer ran after a refusal: %+v", record)
			}
		}
		intents, err := notifyoutbox.Read(outbox)
		if err != nil {
			t.Fatal(err)
		}
		if len(intents) != 0 {
			t.Fatalf("a refusal queued a notification: %+v", intents)
		}
	})
}
