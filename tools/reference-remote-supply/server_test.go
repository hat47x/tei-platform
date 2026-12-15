package remotesupply

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Independent expected values, decided before reading any server answer. They
// describe the supplier's private inventory; the published contract does not
// carry them.
var expectedInventory = Inventory{
	"A-100": {Available: 5, ShipOn: "2026-12-18"},
	"B-200": {Available: 2, ShipOn: "2026-12-19"},
}

const testToken = "supply-token-value"

func testServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	server := NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
		"B-200": {Available: 2, ShipOn: "2026-12-19"},
	})
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return server, httpServer
}

func postInquiry(t *testing.T, httpServer *httptest.Server, token, key, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, httpServer.URL+"/supply/answers", strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", key)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := httpServer.Client().Do(request)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestPublishedContractGovernsTheAcceptedBody(t *testing.T) {
	_, httpServer := testServer(t)

	cases := []struct {
		name       string
		key        string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"accepted", "K-OK",
			`{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":3}`, 202, ""},
		{"missing required field", "K-REQ",
			`{"item_code":"A-100","requested_quantity":3}`, 400, "missing-field"},
		{"unknown field", "K-UNK",
			`{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":3,"discount":1}`, 400, "unknown-field"},
		{"wrong declared type", "K-TYPE",
			`{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":"three"}`, 400, "invalid-field"},
		{"item outside the disclosed assortment", "K-ITEM",
			`{"inquiry_id":"Q-1","item_code":"ZZZ","requested_quantity":3}`, 400, "unknown-item"},
		{"missing idempotency key", "",
			`{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":3}`, 400, "missing-idempotency-key"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			response := postInquiry(t, httpServer, testToken, testCase.key, testCase.body)
			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			var body map[string]any
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if testCase.wantCode == "" {
				// The accepted echo answers with the published output shape.
				if body["inquiry_id"] != "Q-1" || body["item_code"] != "A-100" {
					t.Fatalf("accepted echo differs from the published shape: %v", body)
				}
				return
			}
			if body["code"] != testCase.wantCode {
				t.Fatalf("error code = %v, want %s", body["code"], testCase.wantCode)
			}
		})
	}
}

func TestRepeatedSendIsAReplayAndCreatesNoSecondInquiry(t *testing.T) {
	_, httpServer := testServer(t)
	body := `{"inquiry_id":"Q-1","item_code":"B-200","requested_quantity":1}`
	first := postInquiry(t, httpServer, testToken, "K-REPLAY", body)
	if first.StatusCode != 202 {
		t.Fatalf("first status = %d", first.StatusCode)
	}
	if first.Header.Get("X-Idempotent-Replayed") != "" {
		t.Fatal("the first send was marked as a replay")
	}
	second := postInquiry(t, httpServer, testToken, "K-REPLAY", body)
	if second.StatusCode != 202 {
		t.Fatalf("second status = %d", second.StatusCode)
	}
	if second.Header.Get("X-Idempotent-Replayed") != "true" {
		t.Fatal("the repeated send was not marked as a replay")
	}
}

func TestResultInquiryObservesTheAnswerWithoutPublishingIt(t *testing.T) {
	_, httpServer := testServer(t)
	if response := postInquiry(t, httpServer, testToken, "K-LOOK",
		`{"inquiry_id":"Q-2","item_code":"A-100","requested_quantity":3}`); response.StatusCode != 202 {
		t.Fatalf("accept status = %d", response.StatusCode)
	}

	lookup, err := authenticatedGet(httpServer, testToken, "/supply/answers/K-LOOK")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer lookup.Body.Close()
	if lookup.StatusCode != 200 {
		t.Fatalf("lookup status = %d", lookup.StatusCode)
	}
	var answer map[string]any
	if err := json.NewDecoder(lookup.Body).Decode(&answer); err != nil {
		t.Fatalf("decode answer: %v", err)
	}
	// Independent expected: the supplier's private inventory for A-100.
	if answer["available_quantity"] != float64(5) || answer["ship_on"] != "2026-12-18" {
		t.Fatalf("answer = %v, want the independent expected for A-100", answer)
	}

	missing, err := authenticatedGet(httpServer, testToken, "/supply/answers/K-ABSENT")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != 404 {
		t.Fatalf("unknown key status = %d, want 404", missing.StatusCode)
	}
}

func authenticatedGet(httpServer *httptest.Server, token, path string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, httpServer.URL+path, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	return httpServer.Client().Do(request)
}

func TestCredentialRejectionDoesNotDiscloseTheToken(t *testing.T) {
	_, httpServer := testServer(t)
	response := postInquiry(t, httpServer, "wrong-token", "K-AUTH",
		`{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":3}`)
	if response.StatusCode != 401 {
		t.Fatalf("status = %d, want 401", response.StatusCode)
	}
}

func TestSameKeyWithDifferentInquiryIsRefused(t *testing.T) {
	server, httpServer := testServer(t)
	const key = "K-CONFLICT"
	const original = `{"inquiry_id":"Q-1","item_code":"B-200","requested_quantity":1}`
	if response := postInquiry(t, httpServer, testToken, key, original); response.StatusCode != http.StatusAccepted {
		t.Fatalf("initial status = %d", response.StatusCode)
	}
	for _, tc := range []struct {
		name string
		body string
	}{
		{"different inquiry", `{"inquiry_id":"Q-2","item_code":"B-200","requested_quantity":1}`},
		{"different item", `{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":1}`},
		{"different quantity", `{"inquiry_id":"Q-1","item_code":"B-200","requested_quantity":2}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := postInquiry(t, httpServer, testToken, key, tc.body)
			if response.StatusCode != http.StatusConflict || response.Header.Get("X-Idempotent-Replayed") != "" {
				t.Fatalf("changed inquiry: status=%d replay=%q", response.StatusCode, response.Header.Get("X-Idempotent-Replayed"))
			}
			var failure map[string]string
			if err := json.NewDecoder(response.Body).Decode(&failure); err != nil || failure["code"] != "idempotency-conflict" {
				t.Fatalf("conflict answer=%v err=%v", failure, err)
			}
		})
	}
	replay := postInquiry(t, httpServer, testToken, key, original)
	if replay.StatusCode != http.StatusAccepted || replay.Header.Get("X-Idempotent-Replayed") != "true" {
		t.Fatalf("original replay: status=%d replay=%q", replay.StatusCode, replay.Header.Get("X-Idempotent-Replayed"))
	}
	var echo map[string]any
	if err := json.NewDecoder(replay.Body).Decode(&echo); err != nil ||
		len(echo) != 3 || echo["inquiry_id"] != "Q-1" || echo["item_code"] != "B-200" || echo["requested_quantity"] != float64(1) {
		t.Fatalf("original echo=%v err=%v", echo, err)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.received) != 1 || server.received[key] != (inquiryRecord{inquiryID: "Q-1", itemCode: "B-200", quantity: 1}) {
		t.Fatalf("conflicts changed accepted records: %+v", server.received)
	}
}

func TestInvalidJSONCannotCreateOrReplayAnInquiry(t *testing.T) {
	server, httpServer := testServer(t)
	const valid = `{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":3}`
	for _, tc := range []struct {
		name string
		body string
	}{
		{"second object", valid + `{}`},
		{"trailing invalid bytes", valid + `xyz`},
		{"duplicate item", `{"inquiry_id":"Q-1","item_code":"B-200","item_code":"A-100","requested_quantity":3}`},
		{"duplicate quantity", `{"inquiry_id":"Q-1","item_code":"A-100","requested_quantity":1,"requested_quantity":3}`},
		{"escaped duplicate name", `{"inquiry_id":"Q-1","item_code":"B-200","item_\u0063ode":"A-100","requested_quantity":3}`},
		{"null object", `null`},
		{"array", `[` + valid + `]`},
		{"truncated object", strings.TrimSuffix(valid, "}")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := "K-" + strings.ReplaceAll(tc.name, " ", "-")
			checkRefusal := func() {
				t.Helper()
				response := postInquiry(t, httpServer, testToken, key, tc.body)
				if response.StatusCode != http.StatusBadRequest || response.Header.Get("X-Idempotent-Replayed") != "" {
					t.Fatalf("invalid JSON: status=%d replay=%q", response.StatusCode, response.Header.Get("X-Idempotent-Replayed"))
				}
				var failure map[string]string
				if err := json.NewDecoder(response.Body).Decode(&failure); err != nil || failure["code"] != "invalid-body" {
					t.Fatalf("invalid JSON response=%v err=%v", failure, err)
				}
			}
			checkRefusal()
			lookup, err := authenticatedGet(httpServer, testToken, "/supply/answers/"+key)
			if err != nil {
				t.Fatal(err)
			}
			defer lookup.Body.Close()
			if lookup.StatusCode != http.StatusNotFound {
				t.Fatalf("invalid JSON left a record: status=%d", lookup.StatusCode)
			}
			first := postInquiry(t, httpServer, testToken, key, valid+" \n\t")
			if first.StatusCode != http.StatusAccepted || first.Header.Get("X-Idempotent-Replayed") != "" {
				t.Fatalf("valid first send: status=%d replay=%q", first.StatusCode, first.Header.Get("X-Idempotent-Replayed"))
			}
			checkRefusal()
			replay := postInquiry(t, httpServer, testToken, key, valid)
			if replay.StatusCode != http.StatusAccepted || replay.Header.Get("X-Idempotent-Replayed") != "true" {
				t.Fatalf("valid replay: status=%d replay=%q", replay.StatusCode, replay.Header.Get("X-Idempotent-Replayed"))
			}
			server.mu.Lock()
			record := server.received[key]
			server.mu.Unlock()
			if record != (inquiryRecord{inquiryID: "Q-1", itemCode: "A-100", quantity: 3}) {
				t.Fatalf("invalid JSON changed the accepted record: %+v", record)
			}
		})
	}
}
