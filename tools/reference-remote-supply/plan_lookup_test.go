package remotesupply

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/runlog"
)

// The shipped example declares a run plan over the delegated supply operation.
// These tests drive the plan lookup through the real CLI and the real reference
// supplier: the earlier attempt's identity is looked up at the receiver, and the
// plan's answer follows the external boundary's own outcome word.
//
// The script is the example the README describes (examples/remote-supply):
// 需要・在庫・入荷・供給回答の組み合わせが示した「受付と確定」「照会拒否と
// 未送信」の区別を、計画の段の照会でも保持する。

// referenceSupplierToken is the credential value the example's environment
// injects (TEI_SUPPLY_CREDENTIAL); the supplier never publishes it.
const referenceSupplierToken = "upstream-token"

// exampleWorkspace is the shipped example directory.
func exampleWorkspace(t *testing.T) string {
	t.Helper()
	workspace, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply"))
	if err != nil {
		t.Fatalf("resolve workspace: %v", err)
	}
	return workspace
}

// planLookupBinding writes the caller's own binding for the receiver at baseURL.
// The base URL, timeout and lookup path are the caller's choices; the published
// document carries none of them.
func planLookupBinding(t *testing.T, baseURL string) string {
	t.Helper()
	binding := fmt.Sprintf(`{
  "schemaVersion": "tei.external-binding/v0",
  "baseUrl": %q,
  "timeoutMs": 2000,
  "credential": {"scheme": "bearer", "env": "TEI_SUPPLY_CREDENTIAL"},
  "lookup": {"method": "GET", "path": "/supply/answers/{idempotencyKey}"}
}`, baseURL)
	path := filepath.Join(t.TempDir(), "binding.json")
	if err := os.WriteFile(path, []byte(binding), 0o644); err != nil {
		t.Fatalf("write binding: %v", err)
	}
	return path
}

// unresolvedRunLog records attempt 2, which only looked up an effect that
// attempt 1 left unknown. The receiver fixture uses the sending attempt's key.
func unresolvedRunLog(t *testing.T, keyValues []string) string {
	t.Helper()
	record := map[string]any{
		"runKey":             runlog.RunKey("supply.answers", keyValues),
		"planId":             "supply.answers",
		"key":                keyValues,
		"attempt":            2,
		"fenceEpoch":         2,
		"status":             "blocked",
		"steps":              []string{},
		"unresolved":         []string{"supply.answer.request"},
		"unresolvedAttempts": map[string]int{"supply.answer.request": 1},
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("encode record: %v", err)
	}
	path := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		t.Fatalf("write run log: %v", err)
	}
	return path
}

type planRunEnvelope struct {
	OK     bool `json:"ok"`
	Result struct {
		Preflight struct {
			Action   string `json:"action"`
			Runnable bool   `json:"runnable"`
			Steps    []struct {
				Operation string `json:"operation"`
				Status    string `json:"status"`
				Detail    string `json:"detail"`
			} `json:"steps"`
		} `json:"preflight"`
	} `json:"result"`
}

// runPlanAgainstReceiver runs the shipped CLI's preflight for the example plan.
func runPlanAgainstReceiver(t *testing.T, binary, binding, runLog, observedMeans string) (planRunEnvelope, int) {
	t.Helper()
	arguments := []string{"run-plan",
		"-workspace", exampleWorkspace(t),
		"-run-plan", "supply.answers",
		"-input", "inquiry_id=Q-1",
		"-run-log", runLog,
		"-lookup-binding", binding,
		"-lookup-document", filepath.Join(exampleWorkspace(t), "published", "supply-answers.openapi.json"),
		"-lookup-operation", "remote_supply.create.supply.inquiry",
		"-lookup-key-template", "attempt-{attempt}/{operation}",
	}
	if observedMeans != "" {
		arguments = append(arguments, "-lookup-observed-means", observedMeans)
	}
	command := exec.Command(binary, arguments...)
	// The credential value is the caller's, read from the environment the
	// example's environment declares: the published document never carries it.
	command.Env = append(os.Environ(), "TEI_SUPPLY_CREDENTIAL="+referenceSupplierToken)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run-plan: %v (stderr=%q)", err, stderr.String())
		}
	}
	var envelope planRunEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout is not one JSON envelope: %v\n%s", err, stdout.String())
	}
	return envelope, code
}

// TestTheExamplePlanLooksUpANotFoundAttemptThroughTheRealReceiver pins the one
// case that may run again: the receiver has no record under the earlier
// attempt's identity, so there is no effect to duplicate.
func TestTheExamplePlanLooksUpANotFoundAttemptThroughTheRealReceiver(t *testing.T) {
	binary := buildCLIBinary(t)
	upstream := NewServer("upstream-token", Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}})
	server := httptest.NewServer(upstream.Handler())
	t.Cleanup(server.Close)

	envelope, code := runPlanAgainstReceiver(t, binary,
		planLookupBinding(t, server.URL),
		unresolvedRunLog(t, []string{"Q-1"}),
		"")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	steps := envelope.Result.Preflight.Steps
	if len(steps) != 1 {
		t.Fatalf("the plan answers %d steps", len(steps))
	}
	if steps[0].Status != "ready" {
		t.Fatalf("step = %s (%s), want ready", steps[0].Status, steps[0].Detail)
	}
}

// TestTheExamplePlanObservedAnswerIsTheCallersDecision pins that an observed
// answer is not applied by default and that the caller's explicit statement
// settles the step. The earlier attempt is made for real first, so the receiver
// holds an answer under the identity the plan will ask about.
func TestTheExamplePlanObservedAnswerIsTheCallersDecision(t *testing.T) {
	binary := buildCLIBinary(t)
	upstream := NewServer("upstream-token", Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}})
	server := httptest.NewServer(upstream.Handler())
	t.Cleanup(server.Close)

	// The earlier attempt's send, under the identity the plan's template spells.
	request, err := http.NewRequest(http.MethodPost, server.URL+"/supply/answers",
		bytes.NewReader([]byte(`{"inquiry_id":"K-1","item_code":"A-100","requested_quantity":3}`)))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "attempt-1/supply.answer.request")
	request.Header.Set("Authorization", "Bearer upstream-token")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("accept status = %d", response.StatusCode)
	}

	binding := planLookupBinding(t, server.URL)
	runLog := unresolvedRunLog(t, []string{"Q-1"})

	// Default: the observation is not read as applied.
	blocked, code := runPlanAgainstReceiver(t, binary, binding, runLog, "")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	steps := blocked.Result.Preflight.Steps
	if steps[0].Status != "blocked" {
		t.Fatalf("observed without a decision is %s, want blocked", steps[0].Status)
	}
	if !bytes.Contains([]byte(steps[0].Detail), []byte("undecided")) {
		t.Fatalf("detail = %q does not name the undecided decision", steps[0].Detail)
	}

	// The caller's explicit decision settles the step.
	settled, code := runPlanAgainstReceiver(t, binary, binding, runLog, "applied")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	steps = settled.Result.Preflight.Steps
	if steps[0].Status != "settled" {
		t.Fatalf("step = %s, want settled after the caller's decision", steps[0].Status)
	}
	// The settled step is not run again; the run reports it as settled so a
	// person sees that there is nothing left on the strength of the lookup.
	if settled.Result.Preflight.Steps[0].Status != "settled" {
		t.Fatalf("the run does not keep the settled answer: %+v", settled.Result.Preflight)
	}
}

// TestTheExamplePlanRefusalIsALookupError pins the boundary the example
// documents: the receiver refusing the inquiry is an error, and exit zero with
// a returned envelope does not make the lookup a success.
func TestTheExamplePlanRefusalIsALookupError(t *testing.T) {
	binary := buildCLIBinary(t)
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"code":"forbidden","message":"the receiver refused the inquiry"}`)
	}))
	t.Cleanup(refusing.Close)

	envelope, code := runPlanAgainstReceiver(t, binary,
		planLookupBinding(t, refusing.URL),
		unresolvedRunLog(t, []string{"Q-1"}),
		"applied")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	steps := envelope.Result.Preflight.Steps
	if steps[0].Status != "blocked" {
		t.Fatalf("step = %s, want blocked", steps[0].Status)
	}
	detail := steps[0].Detail
	if !bytes.Contains([]byte(detail), []byte("could not tell")) ||
		!bytes.Contains([]byte(detail), []byte("403")) {
		t.Fatalf("detail = %q does not carry the receiver's refusal", detail)
	}
}
