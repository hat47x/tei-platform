package externalcall

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponseHeaderCredentialReflection(t *testing.T) {
	const secret = "test-reflection-token"
	for _, mode := range []string{"send", "lookup"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				auth := r.Header.Get("Authorization")
				if auth != "Bearer "+secret {
					t.Errorf("receiver did not receive the expected test credential")
				}
				w.Header().Set("X-Reflection", auth)
				w.Header().Set("Content-Type", "application/json; note="+secret)
				if mode == "lookup" {
					_, _ = io.WriteString(w, `{"idempotencyKey":"K1","status":"pending"}`)
					return
				}
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{"orderId":"O1","acceptedQuantity":3,"totalAmount":37.50}`)
			}))
			defer server.Close()
			contract := loadFixtureContract(t)
			binding := loadFixtureBinding(t)
			binding.BaseURL = server.URL
			binding.ReplaySignalHeader = "X-Reflection"
			var result Result
			if mode == "send" {
				plan, err := BuildPlan(contract, binding, "createOrder",
					[]string{"customerId=C1", "quantity=3", "unitPrice=12.50", "currency=JPY"},
					nil, nil, nil, "K1")
				if err != nil {
					t.Fatal(err)
				}
				result, err = Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: secret})
				if err != nil {
					t.Fatal(err)
				}
				if result.Response == nil || result.Response.Status != http.StatusCreated || result.Response.MediaType != "" {
					t.Fatal("response observation did not preserve status and omit reflected media type")
				}
			} else {
				plan, err := BuildLookupPlan(contract, binding, "createOrder", "K1")
				if err != nil {
					t.Fatal(err)
				}
				result, err = PerformLookup(context.Background(), contract, binding, plan, secret, nil)
				if err != nil {
					t.Fatal(err)
				}
				if result.Lookup == nil || result.Lookup.Status != http.StatusOK || result.Lookup.MediaType != "" {
					t.Fatal("lookup observation did not preserve status and omit reflected media type")
				}
			}
			body, err := MarshalResult(result)
			if err != nil {
				t.Fatal(err)
			}
			if result.ReplaySignal != "" || strings.Contains(string(body), secret) {
				t.Fatal("credential was reflected into result")
			}
		})
	}
}

func TestSafeResponseHeaderBasicEncodingAndOrdinaryValue(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "http://example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth("test-user", "test-password")
	encoded := strings.TrimPrefix(request.Header.Get("Authorization"), "Basic ")
	if safeResponseHeader(encoded, request, "test-password") != "" {
		t.Fatal("encoded basic credential was not omitted")
	}
	if safeResponseHeader("application/json", request, "test-password") != "application/json" {
		t.Fatal("ordinary header was not preserved")
	}
}
