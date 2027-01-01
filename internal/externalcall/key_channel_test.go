package externalcall

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSendKeyRequiresAConfiguredHeader(t *testing.T) {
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
	binding.Idempotency = nil
	_, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=12.50", "currency=JPY"},
		nil, nil, nil, "K1")
	if Code(err) != "IDEMPOTENCY_KEY_NOT_TRANSMITTED" {
		t.Fatalf("untransmitted key was accepted: %v", err)
	}
	_, err = Execute(context.Background(), contract, binding, plan, ExecuteOptions{Secret: "test-token"})
	if Code(err) != "IDEMPOTENCY_KEY_NOT_TRANSMITTED" || hits.Load() != 0 {
		t.Fatalf("changed binding allowed a send: err=%v hits=%d", err, hits.Load())
	}
}

func TestLookupKeyChannelsReachTheReceiver(t *testing.T) {
	for _, tc := range []struct {
		name       string
		path       string
		header     bool
		wantPath   string
		wantHeader string
	}{
		{"path only", "/v1/operations/{idempotencyKey}", false, "/v1/operations/K1", ""},
		{"header only", "/v1/operations", true, "/v1/operations", "K1"},
		{"neither", "/v1/operations", false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.URL.Path != tc.wantPath || r.Header.Get("Idempotency-Key") != tc.wantHeader {
					http.Error(w, "wrong key channel", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"idempotencyKey":"K1","status":"completed"}`)
			}))
			defer server.Close()
			contract := loadFixtureContract(t)
			binding := lookupBindingAt(t, server.URL)
			binding.Lookup.Path = tc.path
			if !tc.header {
				binding.Idempotency = nil
			}
			validation := binding.Validate()
			plan, err := BuildLookupPlan(contract, binding, "createOrder", "K1")
			if tc.name == "neither" {
				if validation == nil || Code(err) != "IDEMPOTENCY_KEY_NOT_TRANSMITTED" {
					t.Fatalf("untransmitted lookup key accepted: binding=%v plan=%v", validation, err)
				}
				plan = buildOrderPlan(t, server.URL)
				plan.Idempotency.Header = ""
				_, err = PerformLookup(context.Background(), contract, binding, plan, "test-token", nil)
				if Code(err) != "IDEMPOTENCY_KEY_NOT_TRANSMITTED" || hits.Load() != 0 {
					t.Fatalf("untransmitted key reached receiver: err=%v hits=%d", err, hits.Load())
				}
				return
			}
			if validation != nil || err != nil {
				t.Fatalf("valid channel refused: binding=%v plan=%v", validation, err)
			}
			result, err := PerformLookup(context.Background(), contract, binding, plan, "test-token", nil)
			if err != nil || result.Lookup == nil || result.Lookup.Status != 200 ||
				result.Outcome != OutcomeLookupObserved || hits.Load() != 1 {
				t.Fatalf("wrong observed result: %+v err=%v hits=%d", result, err, hits.Load())
			}
		})
	}
}
