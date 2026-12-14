package externalcall

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the actual planning and HTTP entry points, not just the JSON helper.
func TestConformanceBoundaryAtPlanAndHTTP(t *testing.T) {
	contract := loadFixtureContract(t)
	var received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if !strings.Contains(string(body), `"unitPrice":12.50`) {
			t.Errorf("received body = %s; decimal spelling lost", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		// The first value alone would conform; the complete response is not JSON.
		_, _ = io.WriteString(w, `{"orderId":"O1","acceptedQuantity":3,"totalAmount":37.50}{}`)
	}))
	defer server.Close()
	binding := loadFixtureBinding(t)
	binding.BaseURL = server.URL
	for _, tt := range []struct {
		name string
		body string
	}{
		{"trailing-object", `{"customerId":"C1","quantity":3,"unitPrice":12.50,"currency":"JPY"}{}`},
		{"quoted-integer", `{"customerId":"C1","quantity":"3","unitPrice":12.50,"currency":"JPY"}`},
		{"quoted-number", `{"customerId":"C1","quantity":3,"unitPrice":"12.50","currency":"JPY"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil, []byte(tt.body), "K1")
			if err == nil {
				t.Fatal("invalid request was accepted")
			}
			if received.Load() != 0 {
				t.Fatal("invalid request reached receiver")
			}
		})
	}
	plan, err := BuildPlan(contract, binding, "createOrder", nil, nil, nil,
		[]byte(`{"customerId":"C1","quantity":3,"unitPrice":12.50,"currency":"JPY"}`), "K1")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	if received.Load() != 1 {
		t.Fatalf("receiver count = %d, want 1", received.Load())
	}
	if result.Outcome != OutcomeResponseNonconforming || result.Response == nil ||
		result.Response.Conformance.Status != Nonconforming || result.ExternalEffect != "unknown" {
		t.Fatalf("unexpected result: %+v", result)
	}
}
