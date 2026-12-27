//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/concern/commandwrap"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
)

type committedUnrecorded struct{}

func (committedUnrecorded) Error() string                  { return "RECORD_FAILED: the save is committed" }
func (committedUnrecorded) FailureCode() string            { return "RECORD_FAILED" }
func (committedUnrecorded) FailureMessage() string         { return "the save is committed" }
func (committedUnrecorded) FailureCause() error            { return nil }
func (committedUnrecorded) Kind() failure.Kind             { return failure.TechnicalFailure }
func (committedUnrecorded) Retryable() failure.RetryPolicy { return failure.LookupFirst }
func (committedUnrecorded) HasEffectUnknown() bool         { return false }

type failing struct{ calls *int }

func (f failing) Execute(context.Context, command.Request) (command.Result, error) {
	*f.calls++
	return command.Result{}, committedUnrecorded{}
}

func hostWith(executor command.Executor) DeclaredUpdateHandler {
	world := ir.World{
		Semantics: []semantic.Namespace{{ID: "sales",
			Data: []semantic.Data{{ID: "sales.order", Attributes: []semantic.Attribute{{ID: "sales.order.order_id", TypeRef: "std.identifier"}, {ID: "sales.order.status", TypeRef: "std.string"}}}},
			Capabilities: []semantic.Capability{{ID: "sales.submit", Symbol: "submit",
				Inputs:   []semantic.Parameter{{Name: "order_id", Type: "std.identifier"}, {Name: "status", Type: "std.string"}},
				Outcomes: []semantic.Outcome{{Name: "submitted", Payload: "sales.order"}},
				Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"}}}}},
		Applications: []application.Application{{ID: "order_entry", SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order",
				Interaction: &application.Interaction{Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}, {Attribute: "sales.order.status"}},
					Commands: []application.InteractionCommand{{Capability: "sales.submit", Inputs: []application.CommandInputBinding{{Name: "order_id", Attribute: "sales.order.order_id"}, {Name: "status", Attribute: "sales.order.status"}}}}}}}}},
	}
	return DeclaredUpdateHandler{Update: operations.DeclaredUpdate{Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.submit", Operation: "order_entry.update",
		Key: []string{"order_id"}, Mutable: map[string]string{"status": "sales.order.status"}}, Revision: "rev",
		Invoker: command.Invoker{World: world, Authorizer: command.ReferenceAuthorizer{}, Executor: executor}}
}

func postUpdate(h http.Handler) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders/update", bytes.NewBufferString(`{"order_id":"1001","status":"approved","expected":{"status":"draft"},"workspaceRevision":"rev"}`)))
	return w
}

// A save that is committed but lacks its required record is not a refusal.
func TestTheHostNeverCallsACommittedSaveRefused(t *testing.T) {
	calls := 0
	w := postUpdate(hostWith(failing{&calls}))
	if calls != 1 || w.Code != http.StatusBadGateway || !bytes.Contains(w.Body.Bytes(), []byte(`"status":"unknown","code":"COMMAND_EFFECT_UNKNOWN"`)) {
		t.Fatalf("calls=%d status=%d body=%s", calls, w.Code, w.Body)
	}
}

type committed struct{}

func (committed) Execute(context.Context, command.Request) (command.Result, error) {
	return command.Result{Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"}}, nil
}

type auditing struct{}

func (auditing) Handle(context.Context, concern.Operation) (concern.Observation, error) {
	return concern.Observation{Code: "record-value", Message: "record-value"}, nil
}

// The records and the store's own text reach the Host inside the error, and
// neither the caller nor the log is shown them.
func TestTheHostKeepsAnUnstoredRecordInside(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{{ID: "audit", Kind: concern.KindAudit, Join: concern.JoinAfterEffect, Role: concern.RoleObserver, Required: true, Contract: "tei.concern/v1", Handler: auditing{}}})
	if err != nil {
		t.Fatal(err)
	}
	h := hostWith(commandwrap.Executor{Next: committed{}, Engine: concern.Engine{Plan: plan, Sink: concern.SinkFunc(func(context.Context, []concern.Record) error {
		return errors.New("store-value")
	})}})
	_, err = h.Invoker.Invoke(context.Background(), command.Request{Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.submit", Inputs: map[string]string{"order_id": "1001", "status": "approved"}})
	var unstored *concern.Error
	if !errors.As(err, &unstored) || len(unstored.Records) != 1 || unstored.Records[0].Message != "record-value" {
		t.Fatalf("the Host cannot reach the record: %v", err)
	}
	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	defer log.SetOutput(previous)
	w := postUpdate(h)
	if w.Code != http.StatusBadGateway || !strings.Contains(logged.String(), "CONCERN_RECORD_FAILED") {
		t.Fatalf("status=%d body=%s log=%s", w.Code, w.Body, logged.String())
	}
	for _, value := range []string{"record-value", "store-value"} {
		if strings.Contains(w.Body.String(), value) || strings.Contains(logged.String(), value) {
			t.Errorf("%q is shown: body=%s log=%s", value, w.Body, logged.String())
		}
	}
}
