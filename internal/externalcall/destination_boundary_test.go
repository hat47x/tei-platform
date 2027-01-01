package externalcall

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestBoundDestinationRefusesChangedPlan(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	contract := loadFixtureContract(t)
	binding := lookupBindingAt(t, server.URL+"/api")
	for _, tt := range []struct {
		url  string
		code string
	}{
		{"http://127.0.0.1:1/api/v1/orders", "REQUEST_DESTINATION_MISMATCH"},
		{server.URL + "/other/v1/orders", "REQUEST_DESTINATION_MISMATCH"},
		{server.URL + "/api/%2e%2e/other", "REQUEST_URL_INVALID"},
	} {
		plan := buildOrderPlan(t, server.URL+"/api")
		plan.URL = tt.url
		_, err := Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-token"})
		if Code(err) != tt.code || hits.Load() != 0 {
			t.Fatalf("destination refusal: err=%v hits=%d", err, hits.Load())
		}
	}
	plan := buildOrderPlan(t, server.URL+"/api")
	_, err := Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-token"})
	if err != nil || hits.Load() != 1 {
		t.Fatalf("valid destination: err=%v hits=%d", err, hits.Load())
	}
}

func TestInjectedClientDoesNotFollowRedirect(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	contract := loadFixtureContract(t)
	binding := lookupBindingAt(t, redirect.URL)
	client := &http.Client{}
	plan := buildOrderPlan(t, redirect.URL)
	result, err := Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-token", Client: client})
	if err != nil || result.Response == nil || result.Response.Status != http.StatusTemporaryRedirect || hits.Load() != 0 {
		t.Fatalf("send redirect: result=%+v err=%v hits=%d", result, err, hits.Load())
	}
	result, err = PerformLookup(context.Background(), contract, binding, plan, "test-token", client)
	if err != nil || result.Lookup == nil || result.Lookup.Status != http.StatusTemporaryRedirect || hits.Load() != 0 {
		t.Fatalf("lookup redirect: result=%+v err=%v hits=%d", result, err, hits.Load())
	}
	if client.CheckRedirect != nil {
		t.Fatal("shared HTTP client was mutated")
	}
}

func TestLookupRejectsAmbiguousPaths(t *testing.T) {
	for _, path := range []string{"//example.test", "/v1/../other", "/v1/%2e%2e/other", "/v1?q={idempotencyKey}", "/v1#{idempotencyKey}", "/v1/{unknown}"} {
		binding := loadFixtureBinding(t)
		binding.Lookup.Path = path
		if binding.Validate() == nil {
			t.Fatalf("accepted ambiguous lookup path %q", path)
		}
	}
}
