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
		Key: []string{"order_id"}, FixedInputs: []operations.FixedInput{
			{Name: "status", Attribute: "sales.order.status", Value: "approved"},
		},
		Transition: &application.Transition{
			Attribute: "sales.order.status", From: "draft", To: "approved",
			Requires: []core.CanonicalID{"sales.order.some_guard"},
		},
	}, Revision: "rev"}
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
				Key: []string{"order_id"}, FixedInputs: []operations.FixedInput{
					{Name: "status", Attribute: "sales.order.status", Value: "approved"},
				},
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

func TestDeclaredUpdateRefusesAClientExpectedValueThatDiffersFromTheEvaluatedGuardRead(t *testing.T) {
	stored := "stored-guard-value"
	handler := DeclaredUpdateHandler{Update: operations.DeclaredUpdate{
		Application: "order_entry", Pattern: "order_entry.order_transition_record",
		Capability: "sales.order.cancel_reference", Operation: "order_entry.cancel_order_reference",
		Key: []string{"order_id"}, FixedInputs: []operations.FixedInput{
			{Name: "status", Attribute: "sales.order.status", Value: "cancelled"},
		},
		Mutable: map[string]string{"note": "sales.order.note"},
		Transition: &application.Transition{
			Attribute: "sales.order.status", From: "approved", To: "cancelled",
			Requires: []core.CanonicalID{"sales.order.cancel_without_payment_instruction"},
		},
		TransitionGuardReads: []core.CanonicalID{"sales.order.note"},
	}, Revision: "rev", GuardExpected: map[string]*string{"sales.order.note": &stored}}
	request := httptest.NewRequest(http.MethodPost, "/orders/cancel-reference", bytes.NewBufferString(
		`{"order_id":"1001","note":"changed by caller","expected":{"note":"PI-100"},"workspaceRevision":"rev"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"code":"TRANSITION_GUARD_EXPECTATION_CONFLICT"`)) {
		t.Fatalf("body=%s, want TRANSITION_GUARD_EXPECTATION_CONFLICT", response.Body.String())
	}
}

func TestDeclaredUpdateRefusesANullStringFieldInsteadOfTreatingItAsAnEmptyString(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{
			name: "changed input null",
			body: `{"order_id":"1001","status":null,"expected":{"status":"draft"},"workspaceRevision":"rev"}`,
			code: "INVALID_REQUEST",
		},
		{
			name: "key null",
			body: `{"order_id":null,"status":"approved","expected":{"status":"draft"},"workspaceRevision":"rev"}`,
			code: "KEY_INCOMPLETE",
		},
		{
			name: "expected value null",
			body: `{"order_id":"1001","status":"approved","expected":{"status":null},"workspaceRevision":"rev"}`,
			code: "PRECONDITION_REQUIRED",
		},
		{
			name: "expected object null",
			body: `{"order_id":"1001","status":"approved","expected":null,"workspaceRevision":"rev"}`,
			code: "PRECONDITION_REQUIRED",
		},
		{
			name: "workspace revision null",
			body: `{"order_id":"1001","status":"approved","expected":{"status":"draft"},"workspaceRevision":null}`,
			code: "WORKSPACE_REVISION_REQUIRED",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := DeclaredUpdateHandler{Update: operations.DeclaredUpdate{
				Application: "order_entry", Pattern: "order_entry.line_update_http",
				Capability: "sales.update_line", Operation: "order_entry.update.sales.order_line",
				Key: []string{"order_id"}, Mutable: map[string]string{"status": "sales.order.status"},
			}, Revision: "rev"}
			request := httptest.NewRequest(http.MethodPost, "/orders/update", bytes.NewBufferString(tc.body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d body=%s, want 422", response.Code, response.Body.String())
			}
			if !bytes.Contains(response.Body.Bytes(), []byte(`"code":"`+tc.code+`"`)) {
				t.Fatalf("body=%s, want code %s", response.Body.String(), tc.code)
			}
		})
	}
}
