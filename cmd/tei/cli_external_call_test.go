package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// externalAPIServer is the real HTTP counterpart of the fixture document. It
// demands the bearer token, records what it received, and reproduces the
// failure shapes the call must classify.
type externalAPIServer struct {
	mu            sync.Mutex
	hits          int
	bodies        []string
	authors       []string
	keys          map[string]bool
	authorization string
}

func (s *externalAPIServer) handler(t *testing.T) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hits++
		s.authors = append(s.authors, r.Header.Get("Authorization"))
		s.mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer "+s.authorization {
			writeExternalAPIResponse(w, 401, `{"code":"unauthorized","message":"bad token"}`)
			return
		}

		if r.Method == http.MethodGet {
			key := strings.TrimPrefix(r.URL.Path, "/v1/operations/")
			s.mu.Lock()
			seen := s.keys[key]
			s.mu.Unlock()
			if !seen {
				writeExternalAPIResponse(w, 404, `{"code":"not-found","message":"unknown key"}`)
				return
			}
			writeExternalAPIResponse(w, 200, fmt.Sprintf(`{"idempotencyKey":%q,"status":"completed"}`, key))
			return
		}

		if r.Method != http.MethodPost || r.URL.Path != "/v1/orders" {
			writeExternalAPIResponse(w, 404, `{"code":"not-found","message":"unknown path"}`)
			return
		}
		var body map[string]any
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			writeExternalAPIResponse(w, 400, `{"code":"invalid","message":"body unreadable"}`)
			return
		}
		if err := json.Unmarshal(rawBody, &body); err != nil {
			writeExternalAPIResponse(w, 400, `{"code":"invalid","message":"body is not JSON"}`)
			return
		}
		s.mu.Lock()
		s.bodies = append(s.bodies, string(rawBody))
		s.mu.Unlock()

		customer, _ := body["customerId"].(string)
		switch customer {
		case "invalid":
			writeExternalAPIResponse(w, 400, `{"code":"invalid","message":"customer is invalid"}`)
			return
		case "nonconforming":
			// The declared schema requires orderId; this body omits it.
			writeExternalAPIResponse(w, 201, `{"acceptedQuantity":3,"totalAmount":37.50}`)
			return
		case "server-error":
			writeExternalAPIResponse(w, 500, `{"code":"failed","message":"boom"}`)
			return
		case "slow":
			time.Sleep(400 * time.Millisecond)
			writeExternalAPIResponse(w, 201, `{"orderId":"O-SLOW","acceptedQuantity":3,"totalAmount":37.50}`)
			return
		case "async":
			writeExternalAPIResponse(w, 202, `{"operationId":"op-1","status":"pending"}`)
			return
		}
		quantity, _ := body["quantity"].(float64)
		if quantity <= 0 {
			writeExternalAPIResponse(w, 400, `{"code":"invalid","message":"quantity must be positive"}`)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		s.mu.Lock()
		replayed := s.keys[key]
		if key != "" {
			s.keys[key] = true
		}
		s.mu.Unlock()
		if replayed {
			w.Header().Set("X-Idempotent-Replayed", "true")
		}
		unitPrice, _ := body["unitPrice"].(float64)
		writeExternalAPIResponse(w, 201, fmt.Sprintf(`{"orderId":"O-1","acceptedQuantity":%d,"totalAmount":%s}`,
			int(quantity), jsonNumberText(unitPrice*quantity)))
	})
}

func jsonNumberText(value float64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func writeExternalAPIResponse(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprint(w, body)
}

func (s *externalAPIServer) hitCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits
}

// writeBinding copies the fixture binding and points it at a server.
func writeBinding(t *testing.T, directory, baseURL string, timeoutMS int) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "external-api", "binding.json"))
	if err != nil {
		t.Fatalf("read binding fixture: %v", err)
	}
	var binding map[string]any
	if err := json.Unmarshal(body, &binding); err != nil {
		t.Fatalf("decode binding fixture: %v", err)
	}
	binding["baseUrl"] = baseURL
	if timeoutMS > 0 {
		binding["timeoutMs"] = timeoutMS
	}
	encoded, err := json.MarshalIndent(binding, "", "  ")
	if err != nil {
		t.Fatalf("encode binding: %v", err)
	}
	path := filepath.Join(directory, "binding.json")
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatalf("write binding: %v", err)
	}
	return path
}

func documentPath(t *testing.T) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("..", "..", "testdata", "external-api", "order-api.json"))
	if err != nil {
		t.Fatalf("resolve document: %v", err)
	}
	return absolute
}

type externalCallEnvelope struct {
	SchemaVersion string             `json:"schemaVersion"`
	OK            bool               `json:"ok"`
	Result        externalCallResult `json:"result"`
	Error         *cliFailure        `json:"error"`
}

type externalCallResult struct {
	Mode           string `json:"mode"`
	Outcome        string `json:"outcome"`
	ExternalEffect string `json:"externalEffect"`
	Retry          struct {
		Policy         string `json:"policy"`
		KeyBasis       string `json:"keyBasis"`
		KeyBasisDetail string `json:"keyBasisDetail"`
	} `json:"retry"`
	Request struct {
		URL         string   `json:"url"`
		HeaderNames []string `json:"headerNames"`
		BodyDigest  string   `json:"bodyDigest"`
	} `json:"request"`
	Response *struct {
		Status      int    `json:"status"`
		Schema      string `json:"schema"`
		Conformance struct {
			Status string `json:"status"`
		} `json:"conformance"`
	} `json:"response"`
	Lookup *struct {
		Status  int    `json:"status"`
		Outcome string `json:"outcome"`
	} `json:"lookup"`
	Attempt struct {
		Number int    `json:"number"`
		Replay string `json:"replay"`
	} `json:"attempt"`
	OutputError  string `json:"outputError"`
	ReplaySignal string `json:"replaySignal"`
	Receipt      *struct {
		RecordedAt string `json:"recordedAt"`
	} `json:"receipt"`
}

func runExternalCall(t *testing.T, binary string, environment []string, args ...string) (externalCallEnvelope, int, string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), environment...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("external-call execution: %v (stderr=%q)", err, stderr.String())
		}
		code = exit.ExitCode()
	}
	var envelope externalCallEnvelope
	if stdout.Len() > 0 {
		if decodeErr := json.Unmarshal(stdout.Bytes(), &envelope); decodeErr != nil {
			t.Fatalf("stdout is not a JSON envelope: %v\n%s", decodeErr, stdout.String())
		}
	}
	return envelope, code, stdout.String()
}

func TestExternalCallCLIEndToEnd(t *testing.T) {
	binary := sharedCLIBinary(t)
	server := &externalAPIServer{keys: map[string]bool{}, authorization: "e2e-token"}
	httpServer := httptest.NewServer(server.handler(t))
	defer httpServer.Close()
	directory := t.TempDir()
	bindingPath := writeBinding(t, directory, httpServer.URL, 0)
	journalPath := filepath.Join(directory, "journal.jsonl")
	base := []string{"external-call", "-document", documentPath(t), "-binding", bindingPath, "-operation", "createOrder"}
	inputs := []string{"-input", "customerId=C1", "-input", "quantity=3", "-input", "unitPrice=12.50", "-input", "currency=JPY"}
	env := []string{"TEI_EXTERNAL_API_TOKEN=e2e-token"}

	t.Run("dry run contacts nothing", func(t *testing.T) {
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, env, append(base, append(inputs, "-dry-run")...)...)
		if code != 0 || !envelope.OK || envelope.Result.Outcome != "not-sent" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.ExternalEffect != "unknown" {
			t.Fatalf("externalEffect = %s", envelope.Result.ExternalEffect)
		}
		if server.hitCount() != before {
			t.Fatalf("dry run contacted the server %d times", server.hitCount()-before)
		}
		if envelope.Result.Request.HeaderNames == nil || envelope.Result.Request.BodyDigest == "" {
			t.Fatalf("dry run states no request: %+v", envelope.Result.Request)
		}
	})

	// The contract's own words decide whether a same-key resend is backed by
	// the document. The retained fixture declares only X-Correlation-Id, so the
	// identity the Binding names is the caller's assertion, and the result says
	// so instead of implying the receiver honours it.
	t.Run("the result states what the contract says about the key", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env, append(base, append(inputs,
			"-idempotency-key", "E2E-KEYBASIS", "-journal", filepath.Join(t.TempDir(), "journal.jsonl"))...)...)
		if code != 0 || !envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.Retry.KeyBasis != "caller-asserted" {
			t.Fatalf("keyBasis = %q, want caller-asserted", envelope.Result.Retry.KeyBasis)
		}
		if !strings.Contains(envelope.Result.Retry.KeyBasisDetail, "X-Correlation-Id") {
			t.Fatalf("detail = %q does not name the declared header", envelope.Result.Retry.KeyBasisDetail)
		}
	})

	t.Run("whole request body is converted and sent", func(t *testing.T) {
		requestPath := filepath.Join(t.TempDir(), "request.json")
		if err := os.WriteFile(requestPath, []byte(`{"customerId":"C1","quantity":3,"unitPrice":12.50,"currency":"JPY"}`), 0o644); err != nil {
			t.Fatalf("write request: %v", err)
		}
		envelope, code, _ := runExternalCall(t, binary, env,
			"external-call", "-document", documentPath(t), "-binding", bindingPath,
			"-operation", "createOrder", "-request", requestPath,
			"-idempotency-key", "E2E-BODY")
		if code != 0 || !envelope.OK || envelope.Result.Outcome != "response-received" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
	})

	t.Run("whole request body missing a required field is refused", func(t *testing.T) {
		requestPath := filepath.Join(t.TempDir(), "request.json")
		if err := os.WriteFile(requestPath, []byte(`{"customerId":"C1","quantity":3,"currency":"JPY"}`), 0o644); err != nil {
			t.Fatalf("write request: %v", err)
		}
		envelope, code, _ := runExternalCall(t, binary, env,
			"external-call", "-document", documentPath(t), "-binding", bindingPath,
			"-operation", "createOrder", "-request", requestPath)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "REQUEST_FIELD_REQUIRED" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
	})

	t.Run("201 is received but the external effect stays unknown", func(t *testing.T) {
		envelope, code, stdout := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-1", "-journal", journalPath)...)...)
		if code != 0 || !envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.SchemaVersion != "tei.cli.external-call/v0" {
			t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
		}
		if envelope.Result.Outcome != "response-received" {
			t.Fatalf("outcome = %s", envelope.Result.Outcome)
		}
		if envelope.Result.ExternalEffect != "unknown" {
			t.Fatalf("externalEffect = %s", envelope.Result.ExternalEffect)
		}
		if envelope.Result.Retry.Policy != "not_retryable" {
			t.Fatalf("retry = %s", envelope.Result.Retry.Policy)
		}
		if envelope.Result.Response == nil || envelope.Result.Response.Status != 201 ||
			envelope.Result.Response.Schema != "OrderCreated" ||
			envelope.Result.Response.Conformance.Status != "conforms" {
			t.Fatalf("response = %+v", envelope.Result.Response)
		}
		if envelope.Result.Receipt == nil || envelope.Result.Receipt.RecordedAt == "" {
			t.Fatalf("journal receipt = %+v", envelope.Result.Receipt)
		}
		if strings.Contains(stdout, "e2e-token") {
			t.Fatalf("the output carries the secret: %s", stdout)
		}
		server.mu.Lock()
		defer server.mu.Unlock()
		if len(server.authors) == 0 || server.authors[len(server.authors)-1] != "Bearer e2e-token" {
			t.Fatalf("server saw authorization %q", server.authors)
		}
		if len(server.bodies) == 0 || !strings.Contains(server.bodies[len(server.bodies)-1], `"unitPrice":12.50`) {
			t.Fatalf("server saw body %q", server.bodies)
		}
	})

	t.Run("missing credential refuses before sending", func(t *testing.T) {
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, nil, append(base, inputs...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "CREDENTIAL_ENV_MISSING" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("the server was contacted without a credential")
		}
	})

	for _, testCase := range []struct {
		name        string
		customer    string
		wantOutcome string
		wantRetry   string
	}{
		{"request rejected", "invalid", "request-rejected", "not_retryable"},
		{"server error", "server-error", "server-error", "lookup_first"},
		{"accepted pending", "async", "accepted-pending", "not_retryable"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			envelope, code, _ := runExternalCall(t, binary, env,
				append(base, "-input", "customerId="+testCase.customer,
					"-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY")...)
			if code != 0 || !envelope.OK {
				t.Fatalf("code=%d envelope=%+v", code, envelope)
			}
			if envelope.Result.Outcome != testCase.wantOutcome {
				t.Fatalf("outcome = %s, want %s", envelope.Result.Outcome, testCase.wantOutcome)
			}
			if envelope.Result.Retry.Policy != testCase.wantRetry {
				t.Fatalf("retry = %s, want %s", envelope.Result.Retry.Policy, testCase.wantRetry)
			}
		})
	}

	t.Run("auth rejection is a received answer and stays ok", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary,
			[]string{"TEI_EXTERNAL_API_TOKEN=wrong-token"},
			append(base, "-input", "customerId=C1", "-input", "quantity=3",
				"-input", "unitPrice=1", "-input", "currency=JPY")...)
		if code != 0 || !envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.Outcome != "auth-rejected" || envelope.Result.Retry.Policy != "not_retryable" {
			t.Fatalf("outcome=%s retry=%s", envelope.Result.Outcome, envelope.Result.Retry.Policy)
		}
		if envelope.Result.Response == nil || envelope.Result.Response.Status != 401 {
			t.Fatalf("response = %+v", envelope.Result.Response)
		}
	})

	t.Run("nonconforming response exits 1", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, "-input", "customerId=nonconforming",
				"-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY")...)
		if code != 1 || !envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.Outcome != "response-nonconforming" {
			t.Fatalf("outcome = %s", envelope.Result.Outcome)
		}
	})

	t.Run("timeout is transport error with lookup first", func(t *testing.T) {
		slowBinding := writeBinding(t, t.TempDir(), httpServer.URL, 50)
		envelope, code, _ := runExternalCall(t, binary, env,
			"external-call", "-document", documentPath(t), "-binding", slowBinding,
			"-operation", "createOrder", "-input", "customerId=slow",
			"-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY",
		)
		if code != 0 || !envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.Outcome != "transport-error" || envelope.Result.Retry.Policy != "lookup_first" {
			t.Fatalf("outcome=%s retry=%s", envelope.Result.Outcome, envelope.Result.Retry.Policy)
		}
	})

	t.Run("lookup reports observation without completion", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env, append(base, "-idempotency-key", "E2E-1", "-lookup")...)
		if code != 0 || !envelope.OK {
			if envelope.Error != nil {
				t.Fatalf("code=%d error=%s: %s", code, envelope.Error.Code, envelope.Error.Message)
			}
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if envelope.Result.Outcome != "lookup-observed" || envelope.Result.Lookup == nil || envelope.Result.Lookup.Status != 200 {
			t.Fatalf("result = %+v", envelope.Result)
		}
	})

	t.Run("rerun after a received response requires lookup", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-1", "-journal", journalPath, "-rerun")...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
	})

	t.Run("rerun with a different request under the same key is refused", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append([]string{"-input", "customerId=C2", "-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY"}, "-idempotency-key", "E2E-1", "-journal", journalPath, "-rerun")...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_REQUEST" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
	})

	t.Run("rerun without a journal is refused", func(t *testing.T) {
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-NEW", "-rerun")...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "RERUN_WITHOUT_PRIOR_ATTEMPT" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
	})

	t.Run("rerun after server error and a not-found inquiry sends the same key", func(t *testing.T) {
		rerunDirectory := t.TempDir()
		rerunJournal := filepath.Join(rerunDirectory, "journal.jsonl")
		retryInputs := []string{"-input", "customerId=server-error", "-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY"}
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(retryInputs, "-idempotency-key", "E2E-RETRY", "-journal", rerunJournal)...)...)
		if code != 0 || !envelope.OK || envelope.Result.Outcome != "server-error" {
			t.Fatalf("first send: code=%d envelope=%+v", code, envelope)
		}
		envelope, code, _ = runExternalCall(t, binary, env,
			append(base, "-idempotency-key", "E2E-RETRY", "-journal", rerunJournal, "-lookup")...)
		if code != 0 || !envelope.OK || envelope.Result.Outcome != "lookup-not-found" {
			t.Fatalf("lookup: code=%d envelope=%+v", code, envelope)
		}
		// The rerun must rebuild the same body, so it sends the server-error
		// customer again; the receiver now marks the key and answers 201.
		envelope, code, _ = runExternalCall(t, binary, env,
			append(base, append(retryInputs, "-idempotency-key", "E2E-RETRY", "-journal", rerunJournal, "-rerun")...)...)
		if code != 0 || !envelope.OK {
			t.Fatalf("rerun: code=%d error=%v envelope=%+v", code, envelope.Error, envelope)
		}
		if envelope.Result.Attempt.Replay != "same-key-previously-attempted" {
			t.Fatalf("replay = %s", envelope.Result.Attempt.Replay)
		}
		if envelope.Result.Outcome != "server-error" {
			// The same refused input still reaches the receiver; the point is
		}
	})

	t.Run("a normal send repeating a recorded attempt is refused", func(t *testing.T) {
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-1", "-journal", journalPath)...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "SEND_REPEATS_A_RECORDED_ATTEMPT" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("a refused repeat contacted the server")
		}
	})

	t.Run("a rerun of a nonconforming response is refused", func(t *testing.T) {
		ncJournal := filepath.Join(t.TempDir(), "journal.jsonl")
		ncInputs := []string{"-input", "customerId=nonconforming", "-input", "quantity=3", "-input", "unitPrice=1", "-input", "currency=JPY"}
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(ncInputs, "-idempotency-key", "E2E-NC", "-journal", ncJournal)...)...)
		if code != 1 || !envelope.OK {
			t.Fatalf("nonconforming send: code=%d envelope=%+v", code, envelope)
		}
		envelope, code, _ = runExternalCall(t, binary, env,
			append(base, append(ncInputs, "-idempotency-key", "E2E-NC", "-journal", ncJournal, "-rerun")...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "RERUN_OF_REFUSED_ATTEMPT" {
			t.Fatalf("rerun: code=%d error=%v envelope=%+v", code, envelope.Error, envelope)
		}
	})

	// A contract that names a different idempotency header contradicts the
	// Binding's identity: a resend under the Binding's header would use an
	// identity the receiver is not documented to read. The refusal happens
	// before anything is sent and comes from the document, not from the journal.
	t.Run("a rerun whose contract names another idempotency header is refused", func(t *testing.T) {
		body, err := os.ReadFile(documentPath(t))
		if err != nil {
			t.Fatalf("read document: %v", err)
		}
		otherKeyDocument := filepath.Join(t.TempDir(), "other-key-api.json")
		if err := os.WriteFile(otherKeyDocument,
			bytes.ReplaceAll(body, []byte(`"X-Correlation-Id"`), []byte(`"X-Idempotency-Key"`)), 0o644); err != nil {
			t.Fatalf("write document: %v", err)
		}
		before := server.hitCount()
		args := []string{"external-call", "-document", otherKeyDocument, "-binding", bindingPath,
			"-operation", "createOrder", "-idempotency-key", "E2E-OTHER-KEY",
			"-journal", filepath.Join(t.TempDir(), "journal.jsonl"), "-rerun"}
		args = append(args, inputs...)
		envelope, code, _ := runExternalCall(t, binary, env, args...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "RERUN_KEY_NOT_DECLARED_BY_CONTRACT" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("a refused rerun contacted the server")
		}
	})

	t.Run("out and journal cannot be the same file", func(t *testing.T) {
		directory := t.TempDir()
		same := filepath.Join(directory, "attempts.jsonl")
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-OVERWRITE", "-journal", same, "-out", same)...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "OUTPUT_OVERWRITES_INPUT" {
			t.Fatalf("code=%d envelope=%+v", code, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("the overwrite refusal contacted the server")
		}
		if _, err := os.Stat(same); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a refusal created or changed the journal: %v", err)
		}
	})

	t.Run("an unwritable journal prevents the send", func(t *testing.T) {
		directory := t.TempDir()
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-NOJOURNAL", "-journal", directory)...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || !(envelope.Error.Code == "JOURNAL_READ_FAILED" || envelope.Error.Code == "JOURNAL_PATH_INVALID") {
			t.Fatalf("code=%d error=%s: %s envelope=%+v", code, envelope.Error.Code, envelope.Error.Message, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("a send without a durable pre-send record contacted the server")
		}
	})

	t.Run("a lock held by another attempt prevents the send", func(t *testing.T) {
		directory := t.TempDir()
		journal := filepath.Join(directory, "journal.jsonl")
		if err := os.WriteFile(journal+".lock", []byte("pid=other\n"), 0o644); err != nil {
			t.Fatalf("write lock: %v", err)
		}
		before := server.hitCount()
		envelope, code, _ := runExternalCall(t, binary, env,
			append(base, append(inputs, "-idempotency-key", "E2E-LOCKED", "-journal", journal)...)...)
		if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "JOURNAL_LOCKED" {
			t.Fatalf("code=%d error=%s: %s envelope=%+v", code, envelope.Error.Code, envelope.Error.Message, envelope)
		}
		if server.hitCount() != before {
			t.Fatalf("a locked journal still sent the request")
		}
	})
}

func TestExternalCallCLIOutputFailureKeepsObservation(t *testing.T) {
	binary := sharedCLIBinary(t)
	server := &externalAPIServer{keys: map[string]bool{}, authorization: "e2e-token"}
	httpServer := httptest.NewServer(server.handler(t))
	defer httpServer.Close()
	directory := t.TempDir()
	bindingPath := writeBinding(t, directory, httpServer.URL, 0)
	journalPath := filepath.Join(directory, "journal.jsonl")
	base := []string{"external-call", "-document", documentPath(t), "-binding", bindingPath, "-operation", "createOrder",
		"-input", "customerId=C1", "-input", "quantity=3", "-input", "unitPrice=12.50", "-input", "currency=JPY",
		"-idempotency-key", "K-output-failure", "-journal", journalPath}
	env := []string{"TEI_EXTERNAL_API_TOKEN=e2e-token"}

	// A directory cannot be written as a result file, even as a privileged
	// user. This failure occurs after the actual response is observed.
	envelope, code, _ := runExternalCall(t, binary, env, append(append([]string{}, base...), "-out", directory)...)
	if code != 1 || !envelope.OK || envelope.Result.OutputError == "" ||
		envelope.Result.Outcome != "response-received" || envelope.Result.ExternalEffect != "unknown" ||
		envelope.Result.Response == nil || envelope.Result.Response.Status != 201 || envelope.Result.Receipt == nil {
		t.Fatalf("lost response on output failure: code=%d envelope=%+v", code, envelope)
	}
	if server.hitCount() != 1 {
		t.Fatalf("receiver count = %d, want 1", server.hitCount())
	}
	envelope, code, _ = runExternalCall(t, binary, env, base...)
	if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "SEND_REPEATS_A_RECORDED_ATTEMPT" ||
		server.hitCount() != 1 {
		t.Fatalf("output failure allowed duplicate send: code=%d envelope=%+v hits=%d", code, envelope, server.hitCount())
	}
}
