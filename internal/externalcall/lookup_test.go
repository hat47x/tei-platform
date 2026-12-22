package externalcall

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestPerformLookupNamesAnInquiryFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(500)
		fmt.Fprint(w, `{"code":"failed","message":"boom"}`)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	result, err := PerformLookup(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		"test-token", nil)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if result.Outcome != OutcomeLookupError {
		t.Fatalf("outcome = %s, want %s", result.Outcome, OutcomeLookupError)
	}
	if result.Lookup == nil || result.Lookup.Status != 500 {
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

func TestLookupObservesOnlyCompleteBoundedResponseBodies(t *testing.T) {
	const limit = 4 * 1024 * 1024
	valid := `{"idempotencyKey":"K1","status":"completed"}`
	exact := valid + strings.Repeat(" ", limit-len(valid))
	for _, tc := range []struct {
		name string
		body string
		over bool
	}{
		{"exact limit", exact, false},
		{"extra byte after valid prefix", exact + "!", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			result, err := PerformLookup(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL),
				buildOrderPlan(t, server.URL), "test-token", nil)
			if err != nil || result.ExternalEffect != "unknown" {
				t.Fatalf("unexpected result: %+v, error=%v", result, err)
			}
			if tc.over {
				if result.Outcome != OutcomeLookupError || result.Lookup != nil ||
					!strings.Contains(result.TransportError, "4194304-byte observation limit") {
					t.Fatalf("an incomplete inquiry body was treated as complete: %+v", result)
				}
				return
			}
			wantDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(tc.body)))
			if result.Outcome != OutcomeLookupObserved || result.Lookup == nil ||
				result.Lookup.BodyDigest != wantDigest || result.Lookup.Conformance.Status != Conforms {
				t.Fatalf("the complete inquiry at the limit was not observed: %+v", result)
			}
		})
	}
}
