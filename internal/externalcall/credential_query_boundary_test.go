package externalcall

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCredentialQueryCollisionAtPlanAndExecution(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	contract := loadFixtureContract(t)
	for i := range contract.Operations {
		if contract.Operations[i].OperationID == "createOrder" {
			contract.Operations[i].QueryParameters = append(contract.Operations[i].QueryParameters, "key")
		}
	}
	binding := loadFixtureBinding(t)
	binding.BaseURL = server.URL
	binding.Credential = &Credential{Scheme: "api-key-query", Env: "TEST_SECRET", Query: "key"}
	inputs := []string{"customerId=C1", "quantity=3", "unitPrice=12.50", "currency=JPY"}
	_, err := BuildPlan(contract, binding, "createOrder", inputs, nil, []string{"key=caller"}, nil, "K1")
	if Code(err) != "CREDENTIAL_QUERY_COLLISION" {
		t.Fatalf("query collision accepted: %v", err)
	}
	plan, err := BuildPlan(contract, binding, "createOrder", inputs, nil, nil, nil, "K1")
	if err != nil {
		t.Fatal(err)
	}
	plan.URL += "?%6bey="
	_, err = Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-secret"})
	if Code(err) != "CREDENTIAL_QUERY_COLLISION" || hits.Load() != 0 {
		t.Fatalf("query collision reached receiver: err=%v hits=%d", err, hits.Load())
	}
}

func TestDirectBindingValidationAtExecution(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	binding.BaseURL = server.URL
	plan := buildOrderPlan(t, server.URL)
	binding.DefaultHeaders = map[string]string{"authorization": "invalid"}
	_, err := Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-secret"})
	if Code(err) != "BINDING_INVALID" || hits.Load() != 0 {
		t.Fatalf("invalid binding reached receiver: err=%v hits=%d", err, hits.Load())
	}
	_, err = PerformLookup(context.Background(), contract, binding, plan, "test-secret", nil)
	if Code(err) != "BINDING_INVALID" || hits.Load() != 0 {
		t.Fatalf("invalid lookup binding reached receiver: err=%v hits=%d", err, hits.Load())
	}
}
