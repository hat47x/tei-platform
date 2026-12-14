package externalcall

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPerformLookupReportsObservedStatusWithoutBusinessCompletion(t *testing.T) {
	var seenAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthorization = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/operations/K1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"idempotencyKey":"K1","status":"completed"}`)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	result, err := PerformLookup(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		"test-token", nil)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if result.Outcome != OutcomeLookupObserved {
		t.Fatalf("outcome = %s", result.Outcome)
	}
	if result.Lookup == nil || result.Lookup.Status != 200 || result.Lookup.Schema != "OperationStatus" {
		t.Fatalf("lookup = %+v", result.Lookup)
	}
	if result.Lookup.Conformance.Status != Conforms {
		t.Fatalf("lookup conformance = %s (%+v)", result.Lookup.Conformance.Status, result.Lookup.Conformance.Findings)
	}
	if seenAuthorization != "Bearer test-token" {
		t.Fatalf("Authorization = %q", seenAuthorization)
	}
	if result.ExternalEffect != "unknown" {
		t.Fatalf("externalEffect = %s, want unknown", result.ExternalEffect)
	}
}

func TestPerformLookupNamesNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		fmt.Fprint(w, `{"code":"not-found","message":"unknown key"}`)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	result, err := PerformLookup(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		"test-token", nil)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if result.Outcome != OutcomeLookupNotFound {
		t.Fatalf("outcome = %s", result.Outcome)
	}
	if result.Lookup == nil || result.Lookup.Outcome != OutcomeLookupNotFound {
		t.Fatalf("lookup = %+v", result.Lookup)
	}
}

func TestPerformLookupRequiresIdempotencyKey(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:1")
	plan.Idempotency = IdempotencyDescription{}
	_, err := PerformLookup(context.Background(), loadFixtureContract(t), lookupBindingAt(t, "http://127.0.0.1:1"), plan,
		"test-token", nil)
	if Code(err) != "LOOKUP_REQUIRES_IDEMPOTENCY_KEY" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}

func lookupBindingAt(t *testing.T, baseURL string) Binding {
	t.Helper()
	binding := loadFixtureBinding(t)
	binding.BaseURL = baseURL
	return binding
}

func TestPerformLookupRefusesMissingBindingLookup(t *testing.T) {
	binding := loadFixtureBinding(t)
	binding.Lookup = nil
	plan := buildOrderPlan(t, "http://127.0.0.1:1")
	_, err := PerformLookup(context.Background(), loadFixtureContract(t), binding, plan, "test-token", nil)
	if Code(err) != "LOOKUP_NOT_CONFIGURED" {
		t.Fatalf("error code = %q (%v)", Code(err), err)
	}
}
