package externalcall

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func buildOrderPlan(t *testing.T, baseURL string) RequestPlan {
	t.Helper()
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	binding.BaseURL = baseURL
	plan, err := BuildPlan(contract, binding, "createOrder",
		[]string{"customerId=C1", "quantity=3", "unitPrice=12.50", "currency=JPY"},
		nil, nil, nil, "K1")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	return plan
}

func TestExecuteClassifiesResponses(t *testing.T) {
	cases := []struct {
		name            string
		status          int
		body            string
		wantOutcome     string
		wantRetryPolicy string
	}{
		{"created", 201, `{"orderId":"O-1","acceptedQuantity":3,"totalAmount":37.50}`, OutcomeResponseReceived, "not_retryable"},
		{"accepted", 202, `{"operationId":"op-1","status":"pending"}`, OutcomeAcceptedPending, "not_retryable"},
		{"auth rejected", 401, `{"code":"unauthorized","message":"bad token"}`, OutcomeAuthRejected, "not_retryable"},
		{"request rejected", 400, `{"code":"invalid","message":"quantity"}`, OutcomeRequestRejected, "not_retryable"},
		{"endpoint rejected", 409, `{"code":"conflict","message":"duplicate"}`, OutcomeEndpointRejected, "not_retryable"},
		{"server error", 500, `{"code":"failed","message":"boom"}`, OutcomeServerError, "lookup_first"},
		{"unexpected status", 302, ``, OutcomeUnexpectedStatus, "not_retryable"},
		{"nonconforming", 201, `{"acceptedQuantity":3,"totalAmount":37.50}`, OutcomeResponseNonconforming, "not_retryable"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(testCase.status)
				fmt.Fprint(w, testCase.body)
			}))
			defer server.Close()
			plan := buildOrderPlan(t, server.URL)
			result, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
				ExecuteOptions{Secret: "test-token"})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if result.Outcome != testCase.wantOutcome {
				t.Fatalf("outcome = %s, want %s", result.Outcome, testCase.wantOutcome)
			}
			if string(result.Retry.Policy) != testCase.wantRetryPolicy {
				t.Fatalf("retry = %s, want %s", result.Retry.Policy, testCase.wantRetryPolicy)
			}
			if result.ExternalEffect != "unknown" {
				t.Fatalf("externalEffect = %s, want unknown", result.ExternalEffect)
			}
			if result.Response == nil {
				t.Fatal("the result carries no response observation")
			}
			if result.Response.Status != testCase.status {
				t.Fatalf("response status = %d, want %d", result.Response.Status, testCase.status)
			}
		})
	}
}

func TestExecuteRefusesMissingCredentialBeforeSending(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(201)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	_, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		ExecuteOptions{Secret: ""})
	if Code(err) != "CREDENTIAL_ENV_MISSING" {
		t.Fatalf("error code = %q (%v), want CREDENTIAL_ENV_MISSING", Code(err), err)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("the server was contacted %d times without a credential", hits)
	}
}

func TestExecuteSendsCredentialAndIdempotencyButNeverReturnsTheSecret(t *testing.T) {
	var seenAuthorization, seenIdempotency string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthorization = r.Header.Get("Authorization")
		seenIdempotency = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		fmt.Fprint(w, `{"orderId":"O-1","acceptedQuantity":3,"totalAmount":37.50}`)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	result, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		ExecuteOptions{Secret: "secret-token-value"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if seenAuthorization != "Bearer secret-token-value" {
		t.Fatalf("Authorization = %q", seenAuthorization)
	}
	if seenIdempotency != "K1" {
		t.Fatalf("Idempotency-Key = %q", seenIdempotency)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), "secret-token-value") {
		t.Fatalf("the result carries the secret: %s", encoded)
	}
	if !strings.Contains(string(encoded), `"headerNames":["Accept","Authorization","Content-Type","Idempotency-Key"]`) {
		t.Fatalf("the result does not name the sent headers: %s", encoded)
	}
}

func TestExecuteReportsTransportErrorWithLookupFirst(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(201)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	binding := lookupBindingAt(t, server.URL)
	binding.TimeoutMS = 50
	client := &http.Client{Timeout: 50 * time.Millisecond}
	result, err := Execute(context.Background(), loadFixtureContract(t), binding, plan,
		ExecuteOptions{Secret: "test-token", Client: client})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Outcome != OutcomeTransportError {
		t.Fatalf("outcome = %s", result.Outcome)
	}
	if result.Retry.Policy != "lookup_first" {
		t.Fatalf("retry = %s, want lookup_first", result.Retry.Policy)
	}
	if result.TransportError == "" {
		t.Fatal("the result does not name the transport error")
	}
}

func TestExecuteKeepsAnAPIKeyQuerySecretOutOfTheResult(t *testing.T) {
	var seenQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQuery = r.URL.RawQuery
		w.WriteHeader(204)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	binding := lookupBindingAt(t, server.URL)
	binding.Credential = &Credential{Scheme: "api-key-query", Env: "TEI_EXTERNAL_API_TOKEN", Query: "api_key"}
	result, err := Execute(context.Background(), loadFixtureContract(t), binding, plan,
		ExecuteOptions{Secret: "query-secret-value"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(seenQuery, "api_key=query-secret-value") {
		t.Fatalf("the server did not receive the api-key query: %q", seenQuery)
	}
	if result.Outcome != OutcomeResponseNonconforming && result.Response != nil && result.Response.Conformance.Status != NotChecked {
		t.Fatalf("a 204 body was graded as a schema failure: %+v", result.Response)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), "query-secret-value") {
		t.Fatalf("the result carries the query secret: %s", encoded)
	}
	if strings.Contains(result.Request.URL, "query-secret-value") {
		t.Fatalf("the request summary carries the query secret: %s", result.Request.URL)
	}
}

func TestExecuteRedactsAQueryCredentialFromATransportError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	serverURL := server.URL
	server.Close()
	plan := buildOrderPlan(t, serverURL)
	binding := lookupBindingAt(t, serverURL)
	binding.Credential = &Credential{Scheme: "api-key-query", Env: "TEI_EXTERNAL_API_TOKEN", Query: "api_key"}
	result, err := Execute(context.Background(), loadFixtureContract(t), binding, plan,
		ExecuteOptions{Secret: "quoted secret/value"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Outcome != OutcomeTransportError {
		t.Fatalf("outcome = %s", result.Outcome)
	}
	if strings.Contains(result.TransportError, "quoted secret/value") ||
		strings.Contains(result.TransportError, "quoted+secret%2Fvalue") ||
		strings.Contains(result.TransportError, "quoted%20secret") {
		t.Fatalf("the transport error carries the secret: %q", result.TransportError)
	}
}

func TestExecuteRedactsASecretReflectedInAResponseHeader(t *testing.T) {
	const secret = "reflected-secret-value"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; echo="+r.Header.Get("Authorization"))
		w.Header().Set("X-Idempotent-Replayed", "true "+r.Header.Get("Authorization"))
		w.WriteHeader(201)
		fmt.Fprint(w, `{"orderId":"O-1","acceptedQuantity":3,"totalAmount":37.50}`)
	}))
	defer server.Close()
	plan := buildOrderPlan(t, server.URL)
	result, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL), plan,
		ExecuteOptions{Secret: secret})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), secret) {
		t.Fatalf("a reflected header carried the secret into the result: %s", encoded)
	}
	if result.Response == nil || strings.Contains(result.Response.MediaType, secret) {
		t.Fatalf("media type carries the secret: %+v", result.Response)
	}
	if strings.Contains(result.ReplaySignal, secret) {
		t.Fatalf("replay signal carries the secret: %q", result.ReplaySignal)
	}
}

func TestExecuteDoesNotFollowRedirects(t *testing.T) {
	var targetHits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&targetHits, 1)
		w.WriteHeader(200)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirect.Close()
	plan := buildOrderPlan(t, redirect.URL)
	result, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, redirect.URL), plan,
		ExecuteOptions{Secret: "test-token"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Response == nil || result.Response.Status != 302 {
		t.Fatalf("the redirect was followed: %+v", result.Response)
	}
	if atomic.LoadInt32(&targetHits) != 0 {
		t.Fatalf("the redirect target was contacted %d times; the credential could leak", targetHits)
	}
}

func TestExecuteObservesOnlyCompleteBoundedResponseBodies(t *testing.T) {
	const limit = 4 * 1024 * 1024
	valid := `{"orderId":"O-1","acceptedQuantity":3,"totalAmount":37.50}`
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
				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			result, err := Execute(context.Background(), loadFixtureContract(t), lookupBindingAt(t, server.URL),
				buildOrderPlan(t, server.URL), ExecuteOptions{Secret: "test-token"})
			if err != nil || result.ExternalEffect != "unknown" {
				t.Fatalf("unexpected result: %+v, error=%v", result, err)
			}
			if tc.over {
				if result.Outcome != OutcomeTransportError || result.Response != nil ||
					result.Retry.Policy != "lookup_first" || !strings.Contains(result.TransportError, "4194304-byte observation limit") {
					t.Fatalf("an incomplete body was treated as a complete response: %+v", result)
				}
				return
			}
			wantDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(tc.body)))
			if result.Outcome != OutcomeResponseReceived || result.Response == nil ||
				result.Response.BodyDigest != wantDigest || result.Response.Conformance.Status != Conforms {
				t.Fatalf("the complete response at the limit was not observed: %+v", result)
			}
		})
	}
}
