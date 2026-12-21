//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/operations"
)

func TestDeclaredUpdateRefusesAnUnresolvedTransitionGuardBeforeInvoking(t *testing.T) {
	handler := DeclaredUpdateHandler{Update: operations.DeclaredUpdate{
		Application: "order_entry", Pattern: "order_entry.order_transition_record",
		Capability: "sales.order.approve_reference", Operation: "order_entry.approve_order_reference",
		Key: []string{"order_id"}, Mutable: map[string]string{"status": "sales.order.status"},
		Transition: &application.Transition{
			Attribute: "sales.order.status", From: "draft", To: "approved",
			Requires: []core.CanonicalID{"sales.order.some_guard"},
		},
	}}
	request := httptest.NewRequest(http.MethodPost, "/orders/approve-reference", bytes.NewBufferString(
		`{"order_id":"1001","status":"approved","expected":{"status":"draft"},"workspaceRevision":"rev"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"code":"TRANSITION_GUARD_UNRESOLVED"`)) {
		t.Fatalf("body=%s, want TRANSITION_GUARD_UNRESOLVED", response.Body.String())
	}
}

func TestDeclaredUpdateRefusesAnIncompleteTransitionBeforeInvoking(t *testing.T) {
	for _, tc := range []struct {
		name       string
		transition *application.Transition
	}{
		{name: "missing fixed target", transition: &application.Transition{
			Attribute: "sales.order.status", From: "draft",
		}},
		{name: "attribute is not a changeable input", transition: &application.Transition{
			Attribute: "sales.order.customer_id", From: "draft", To: "approved",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := DeclaredUpdateHandler{Update: operations.DeclaredUpdate{
				Application: "order_entry", Pattern: "order_entry.order_transition_record",
				Capability: "sales.order.approve_reference", Operation: "order_entry.approve_order_reference",
				Key: []string{"order_id"}, Mutable: map[string]string{"status": "sales.order.status"},
				Transition: tc.transition,
			}}
			request := httptest.NewRequest(http.MethodPost, "/orders/approve-reference", bytes.NewBufferString(
				`{"order_id":"1001","status":"approved","expected":{"status":"draft"},"workspaceRevision":"rev"}`))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d body=%s, want 422", response.Code, response.Body.String())
			}
			if !bytes.Contains(response.Body.Bytes(), []byte(`"code":"TRANSITION_UNRESOLVED"`)) {
				t.Fatalf("body=%s, want TRANSITION_UNRESOLVED", response.Body.String())
			}
		})
	}
}
