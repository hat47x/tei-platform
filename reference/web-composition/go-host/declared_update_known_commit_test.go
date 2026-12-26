//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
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

// A save that is committed but lacks its required record is not a refusal.
func TestTheHostNeverCallsACommittedSaveRefused(t *testing.T) {
	calls := 0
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
	h := DeclaredUpdateHandler{Update: operations.DeclaredUpdate{Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.submit", Operation: "order_entry.update",
		Key: []string{"order_id"}, Mutable: map[string]string{"status": "sales.order.status"}}, Revision: "rev",
		Invoker: command.Invoker{World: world, Authorizer: command.ReferenceAuthorizer{}, Executor: failing{&calls}}}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders/update", bytes.NewBufferString(`{"order_id":"1001","status":"approved","expected":{"status":"draft"},"workspaceRevision":"rev"}`)))
	if calls != 1 || w.Code != http.StatusBadGateway || !bytes.Contains(w.Body.Bytes(), []byte(`"status":"unknown","code":"COMMAND_EFFECT_UNKNOWN"`)) {
		t.Fatalf("calls=%d status=%d body=%s", calls, w.Code, w.Body)
	}
}
