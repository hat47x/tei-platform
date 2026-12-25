package remotesupply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"tei/internal/operations"
)

// publishedDocumentFromDerivation runs the shipped CLI and returns the
// operation-api document it derives for the supplier's published operation.
func publishedDocumentFromDerivation(t *testing.T, binary string) []byte {
	t.Helper()
	workspace, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply"))
	if err != nil {
		t.Fatalf("resolve workspace: %v", err)
	}
	command := exec.Command(binary, "operation-api",
		"-workspace", workspace,
		"-application", "remote_supply",
		"-operation", "remote_supply.create.supply.inquiry")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("operation-api: %v (stderr=%q)", err, stderr.String())
	}
	return stdout.Bytes()
}

func runExternalCall(t *testing.T, binary string, environment []string, args ...string) (externalCallRun, int) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Env = append(os.Environ(), environment...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	runErr := command.Run()
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			t.Fatalf("external-call: %v (stderr=%q)", runErr, stderr.String())
		}
		code = exit.ExitCode()
	}
	run := externalCallRun{stdout: stdout.String()}
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &run.envelope); err != nil {
			t.Fatalf("stdout is not a JSON envelope: %v\n%s", err, stdout.String())
		}
	}
	return run, code
}

type externalCallRun struct {
	stdout   string
	envelope struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		Result        struct {
			Mode           string `json:"mode"`
			Outcome        string `json:"outcome"`
			ExternalEffect string `json:"externalEffect"`
			Retry          struct {
				Policy string `json:"policy"`
			} `json:"retry"`
			Request struct {
				URL         string   `json:"url"`
				HeaderNames []string `json:"headerNames"`
				Credential  struct {
					Scheme  string `json:"scheme"`
					Env     string `json:"env"`
					Present bool   `json:"present"`
				} `json:"credential"`
				Conformance struct {
					Status string `json:"status"`
				} `json:"conformance"`
			} `json:"request"`
			Response *struct {
				Status      int `json:"status"`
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
			ReplaySignal string `json:"replaySignal"`
			Receipt      *struct {
				Journal string `json:"journal"`
			} `json:"receipt"`
		} `json:"result"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
}

var cliBinary struct {
	once sync.Once
	path string
	err  error
}

// buildCLIBinary builds the shipped CLI once per test binary. The vertical
// chain must run the product's own argv/exit boundary, not in-process helpers.
func buildCLIBinary(t *testing.T) string {
	t.Helper()
	cliBinary.once.Do(func() {
		directory, err := os.MkdirTemp("", "tei-cli-build")
		if err != nil {
			cliBinary.err = err
			return
		}
		target := filepath.Join(directory, "tei.exe")
		if runtime.GOOS == "windows" {
			target = filepath.Join(directory, "tei.exe")
		} else {
			target = filepath.Join(directory, "tei")
		}
		command := exec.Command("go", "build", "-o", target, "../../cmd/tei")
		var stderr bytes.Buffer
		command.Stderr = &stderr
		if err := command.Run(); err != nil {
			cliBinary.err = fmt.Errorf("build the CLI: %v (stderr=%q)", err, stderr.String())
			return
		}
		cliBinary.path = target
	})
	if cliBinary.err != nil {
		t.Fatalf("%v", cliBinary.err)
	}
	return cliBinary.path
}

// writeBinding materializes the caller-supplied Binding: the base URL, a
// credential environment NAME (never a value), timeout, idempotency header and
// the result-inquiry path.
func writeBinding(t *testing.T, directory, baseURL string) string {
	t.Helper()
	binding := map[string]any{
		"schemaVersion":      "tei.external-binding/v0",
		"baseUrl":            baseURL,
		"credential":         map[string]any{"scheme": "bearer", "env": callerCredentialEnv},
		"timeoutMs":          5000,
		"idempotency":        map[string]any{"header": "Idempotency-Key"},
		"lookup":             map[string]any{"method": "GET", "path": "/supply/answers/{idempotencyKey}"},
		"replaySignalHeader": "X-Idempotent-Replayed",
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

const callerCredentialEnv = "TEI_REMOTE_SUPPLY_TOKEN"

func publishedDisclosurePath(t *testing.T) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply", "published", "supply-answers.openapi.json"))
	if err != nil {
		t.Fatalf("resolve published document: %v", err)
	}
	return absolute
}

// TestPublishedDocumentMatchesTheDerivation pins the disclosure: what the
// supplier publishes is exactly what the TEI business operation derives. A
// document edited by hand without changing the operation (or the reverse) fails
// here, so the published shape and the meaning cannot drift apart.
func TestPublishedDocumentMatchesTheDerivation(t *testing.T) {
	binary := buildCLIBinary(t)
	derived := publishedDocumentFromDerivation(t, binary)
	committed, err := os.ReadFile(publishedDisclosurePath(t))
	if err != nil {
		t.Fatalf("read the committed disclosure: %v", err)
	}
	trimmed := func(body []byte) string {
		return strings.TrimRight(string(body), "\r\n")
	}
	if trimmed(derived) != trimmed(committed) {
		t.Fatalf("the committed disclosure differs from what the operation derives;\n--- derived ---\n%s\n--- committed ---\n%s",
			trimmed(derived), trimmed(committed))
	}
}

// TestTheDisclosureNamesWhatItDoesNotSupply reads the published document the
// way a counterparty does and states the structural facts and the gaps.
func TestTheDisclosureNamesWhatItDoesNotSupply(t *testing.T) {
	binary := buildCLIBinary(t)
	document := publishedDisclosurePath(t)

	importRun := func(args ...string) []byte {
		command := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("%v: %v (stderr=%q)", args[0], err, stderr.String())
		}
		return stdout.Bytes()
	}

	var contract operations.ExternalContract
	if err := json.Unmarshal(importRun("external-contract", "-document", document), &contract); err != nil {
		t.Fatalf("decode external-contract: %v", err)
	}
	if len(contract.Operations) != 1 ||
		contract.Operations[0].Method != "post" ||
		contract.Operations[0].Path != "/supply/answers" {
		t.Fatalf("imported operations = %+v", contract.Operations)
	}
	// The derived document states the scheme name in its x-tei-transport
	// extension, not in the OpenAPI security fields, so the import carries no
	// security requirement. The gap is a fact of the current chain: the caller
	// learns the credential need from the utilization projection (below), not
	// from an imported security list. Recording it keeps the disclosure and the
	// import honest about what crossed the boundary.
	if len(contract.Operations[0].Security) != 0 {
		t.Fatalf("security = %v, want an empty list (the scheme name travels only in x-tei-transport)", contract.Operations[0].Security)
	}

	var utilization struct {
		Operations []struct {
			Requirements []struct {
				Kind     string `json:"kind"`
				Blocking bool   `json:"blocking"`
			} `json:"requirements"`
		} `json:"operations"`
		Declarations struct {
			BlockingGaps int `json:"blockingGaps"`
		} `json:"declarations"`
	}
	if err := json.Unmarshal(importRun("external-utilization", "-document", document), &utilization); err != nil {
		t.Fatalf("decode external-utilization: %v", err)
	}
	// Independent expected: the disclosed structure never supplies a base URL
	// or a credential value; the utilization projection names both as blocking.
	blocking := map[string]bool{}
	for _, requirement := range utilization.Operations[0].Requirements {
		if requirement.Blocking {
			blocking[requirement.Kind] = true
		}
	}
	if !blocking["base-url"] || !blocking["credential"] {
		t.Fatalf("blocking gaps = %v, want base-url and credential", blocking)
	}
}

// TestExternalCallVertical drives the whole buyer flow with the shipped CLI
// against a real supplier server: dry run, acceptance, result inquiry, and the
// rerun decisions the journal makes.
func TestExternalCallVertical(t *testing.T) {
	binary := buildCLIBinary(t)
	server := NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
		"B-200": {Available: 2, ShipOn: "2026-12-19"},
	})
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	directory := t.TempDir()
	bindingPath := writeBinding(t, directory, httpServer.URL)
	journal := filepath.Join(directory, "journal.jsonl")
	document := publishedDisclosurePath(t)
	base := []string{"external-call", "-document", document, "-binding", bindingPath, "-operation", "POST:/supply/answers"}
	inputs := []string{"-input", "inquiry_id=Q-1", "-input", "item_code=A-100", "-input", "requested_quantity=3"}
	goodEnv := []string{callerCredentialEnv + "=" + testToken}

	t.Run("dry run builds the request and contacts nothing", func(t *testing.T) {
		before := server.Hits()
		run, code := runExternalCall(t, binary, goodEnv, append(base, append(inputs, "-dry-run")...)...)
		if code != 0 || !run.envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if run.envelope.Result.Outcome != "not-sent" || run.envelope.Result.ExternalEffect != "unknown" {
			t.Fatalf("outcome=%s effect=%s", run.envelope.Result.Outcome, run.envelope.Result.ExternalEffect)
		}
		if run.envelope.Result.Request.Conformance.Status != "conforms" {
			t.Fatalf("request conformance = %+v", run.envelope.Result.Request)
		}
		if run.envelope.Result.Request.Credential.Present != true {
			t.Fatalf("credential presence = %+v", run.envelope.Result.Request.Credential)
		}
		if server.Hits() != before {
			t.Fatalf("the dry run contacted the server %d times", server.Hits()-before)
		}
	})

	t.Run("acceptance is observed but is not the business answer", func(t *testing.T) {
		before := server.Hits()
		outPath := filepath.Join(directory, "accept.json")
		run, code := runExternalCall(t, binary, goodEnv, append(base, append(inputs,
			"-idempotency-key", "K1", "-journal", journal, "-out", outPath)...)...)
		if code != 0 || !run.envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if run.envelope.Result.Outcome != "accepted-pending" {
			t.Fatalf("outcome = %s", run.envelope.Result.Outcome)
		}
		if run.envelope.Result.ExternalEffect != "unknown" {
			t.Fatalf("externalEffect = %s", run.envelope.Result.ExternalEffect)
		}
		if run.envelope.Result.Retry.Policy != "not_retryable" {
			t.Fatalf("retry = %s", run.envelope.Result.Retry.Policy)
		}
		if run.envelope.Result.Response == nil || run.envelope.Result.Response.Status != 202 ||
			run.envelope.Result.Response.Conformance.Status != "conforms" {
			t.Fatalf("response = %+v", run.envelope.Result.Response)
		}
		if run.envelope.Result.Receipt == nil {
			t.Fatal("the journal receipt is missing")
		}
		if server.Hits() != before+1 {
			t.Fatalf("server hits = %d, want exactly one new request", server.Hits()-before)
		}
		// The secret value never reaches the caller's outputs.
		if strings.Contains(run.stdout, testToken) {
			t.Fatal("the stdout carries the credential value")
		}
		written, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read -out: %v", err)
		}
		if strings.Contains(string(written), testToken) {
			t.Fatal("the result document carries the credential value")
		}
	})

	t.Run("the result inquiry observes the supplier answer", func(t *testing.T) {
		run, code := runExternalCall(t, binary, goodEnv, append(base, "-idempotency-key", "K1", "-lookup")...)
		if code != 0 || !run.envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if run.envelope.Result.Outcome != "lookup-observed" || run.envelope.Result.Lookup == nil ||
			run.envelope.Result.Lookup.Status != 200 {
			t.Fatalf("lookup = %+v", run.envelope.Result)
		}
		if run.envelope.Result.ExternalEffect != "unknown" {
			t.Fatalf("an inquiry observation claimed the external effect: %+v", run.envelope.Result)
		}
	})

	t.Run("a rerun after a received response is refused in favour of the inquiry", func(t *testing.T) {
		before := server.Hits()
		run, code := runExternalCall(t, binary, goodEnv, append(base, append(inputs,
			"-idempotency-key", "K1", "-journal", journal, "-rerun")...)...)
		if code != 2 || run.envelope.OK || run.envelope.Error == nil ||
			run.envelope.Error.Code != "RERUN_OF_RECEIVED_RESPONSE_REQUIRES_LOOKUP" {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if server.Hits() != before {
			t.Fatal("a refused rerun contacted the supplier")
		}
	})

	t.Run("a normal send does not silently repeat a recorded attempt", func(t *testing.T) {
		before := server.Hits()
		run, code := runExternalCall(t, binary, goodEnv, append(base, append(inputs,
			"-idempotency-key", "K1", "-journal", journal)...)...)
		if code != 2 || run.envelope.OK || run.envelope.Error == nil ||
			run.envelope.Error.Code != "SEND_REPEATS_A_RECORDED_ATTEMPT" {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if server.Hits() != before {
			t.Fatal("a refused repeat contacted the supplier")
		}
	})

	t.Run("credential refusal is an answer, not a process failure", func(t *testing.T) {
		run, code := runExternalCall(t, binary,
			[]string{callerCredentialEnv + "=wrong-token"},
			append(base, append(inputs, "-idempotency-key", "K-AUTH")...)...)
		if code != 0 || !run.envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if run.envelope.Result.Outcome != "auth-rejected" || run.envelope.Result.Retry.Policy != "not_retryable" {
			t.Fatalf("outcome=%s retry=%s", run.envelope.Result.Outcome, run.envelope.Result.Retry.Policy)
		}
	})

	t.Run("an item outside the disclosed assortment is refused by the supplier", func(t *testing.T) {
		run, code := runExternalCall(t, binary, goodEnv, append(base,
			"-input", "inquiry_id=Q-3", "-input", "item_code=ZZZ", "-input", "requested_quantity=1",
			"-idempotency-key", "K-ITEM")...)
		if code != 0 || !run.envelope.OK {
			t.Fatalf("code=%d envelope=%+v", code, run.envelope)
		}
		if run.envelope.Result.Outcome != "request-rejected" || run.envelope.Result.Retry.Policy != "not_retryable" {
			t.Fatalf("outcome=%s retry=%s", run.envelope.Result.Outcome, run.envelope.Result.Retry.Policy)
		}
	})
}

// TestRerunAfterUnknownFollowsTheJournal drives the result-unknown path: a send
// the supplier answered with a server error is not retried blindly; the caller
// inquires, and only a recorded not-found permits the resend with the same key.
func TestRerunAfterUnknownFollowsTheJournal(t *testing.T) {
	binary := buildCLIBinary(t)
	server := NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
	})
	var failOnce sync.Once
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			first := false
			failOnce.Do(func() { first = true })
			if first {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"code":"failed","message":"transient"}`)
				return
			}
		}
		server.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(httpServer.Close)

	directory := t.TempDir()
	bindingPath := writeBinding(t, directory, httpServer.URL)
	journal := filepath.Join(directory, "journal.jsonl")
	document := publishedDisclosurePath(t)
	goodEnv := []string{callerCredentialEnv + "=" + testToken}
	base := []string{"external-call", "-document", document, "-binding", bindingPath, "-operation", "POST:/supply/answers"}
	inputs := []string{"-input", "inquiry_id=Q-9", "-input", "item_code=A-100", "-input", "requested_quantity=3"}

	run, code := runExternalCall(t, binary, goodEnv, append(base, append(inputs,
		"-idempotency-key", "K2", "-journal", journal)...)...)
	if code != 0 || !run.envelope.OK || run.envelope.Result.Outcome != "server-error" ||
		run.envelope.Result.Retry.Policy != "lookup_first" {
		t.Fatalf("first send: code=%d outcome=%s retry=%s", code,
			run.envelope.Result.Outcome, run.envelope.Result.Retry.Policy)
	}

	run, code = runExternalCall(t, binary, goodEnv, append(base, "-idempotency-key", "K2", "-journal", journal, "-lookup")...)
	if code != 0 || !run.envelope.OK || run.envelope.Result.Outcome != "lookup-not-found" {
		t.Fatalf("lookup: code=%d envelope=%+v", code, run.envelope)
	}

	run, code = runExternalCall(t, binary, goodEnv, append(base, append(inputs,
		"-idempotency-key", "K2", "-journal", journal, "-rerun")...)...)
	if code != 0 || !run.envelope.OK {
		t.Fatalf("rerun: code=%d envelope=%+v", code, run.envelope)
	}
	if run.envelope.Result.Attempt.Replay != "same-key-previously-attempted" {
		t.Fatalf("replay = %s", run.envelope.Result.Attempt.Replay)
	}
	if run.envelope.Result.Outcome != "accepted-pending" {
		t.Fatalf("rerun outcome = %s", run.envelope.Result.Outcome)
	}
	if run.envelope.Result.Response == nil || run.envelope.Result.Response.Status != 202 {
		t.Fatalf("rerun response = %+v", run.envelope.Result.Response)
	}
}
