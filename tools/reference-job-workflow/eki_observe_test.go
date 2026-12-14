package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/failure"
)

func TestObserveEKITaskSeparatesAdmissionFromExecution(t *testing.T) {
	var statusCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks/tsk_observe" && request.Method == http.MethodGet:
			call := atomic.AddInt32(&statusCalls, 1)
			if call == 1 {
				writer.WriteHeader(200)
				fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_observe","status":"running","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:01Z","attempt_count":1}`)
				return
			}
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_observe","status":"completed","terminal_code":"COMPLETED","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:02Z","attempt_count":1}`)
		case request.URL.Path == "/v1/tasks/tsk_observe/result":
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-result/v1","task_id":"tsk_observe","output_digest":"sha256:aaaa","artifacts":[{"sha256":"sha256:bbbb","size_bytes":12,"available":true,"artifact_id":"art_01"}]}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_observe", 2*time.Second, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if observation.PollCount < 2 || observation.Status.State != "completed" || observation.Status.TerminalCode != "COMPLETED" {
		t.Fatalf("status was not observed to its terminal state: %+v", observation)
	}
	if !observation.Result.Available || observation.Result.OutputDigest != "sha256:aaaa" || len(observation.Result.Artifacts) != 1 {
		t.Fatalf("result: %+v", observation.Result)
	}
	if observation.ExternalEffect != "unknown" || observation.AcceptancePromotedToExecution {
		t.Fatalf("a result observation was promoted to an execution: %+v", observation)
	}
	if observation.RetryPolicy != string(failure.LookupFirst) {
		t.Fatalf("retry policy %q does not use the shared vocabulary", observation.RetryPolicy)
	}
}

func TestObserveEKITaskRecordsA409Result(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks/tsk_none" && request.Method == http.MethodGet:
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_none","status":"completed","terminal_code":"COMPLETED","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`)
		case request.URL.Path == "/v1/tasks/tsk_none/result":
			writer.WriteHeader(409)
			fmt.Fprint(writer, `{"code":"RESULT_NOT_AVAILABLE","detail":"no accepted result"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_none", 10*time.Second, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("a 409 result answer is not a transport error: %v", err)
	}
	if observation.Result.Available || observation.Result.ProblemCode != "RESULT_NOT_AVAILABLE" {
		t.Fatalf("the 409 was not recorded: %+v", observation.Result)
	}
	if observation.AcceptancePromotedToExecution || observation.ExternalEffect != "unknown" {
		t.Fatalf("completion without a result became an execution: %+v", observation)
	}
}

func TestObserveEKITaskRecordsA501ResultPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks/tsk_nopath" && request.Method == http.MethodGet:
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_nopath","status":"queued","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`)
		case request.URL.Path == "/v1/tasks/tsk_nopath/result":
			writer.WriteHeader(501)
			fmt.Fprint(writer, `{"code":"NOT_IMPLEMENTED","detail":"deployment has no result read path"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_nopath", 50*time.Millisecond, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("a 501 result path is an observation, not a transport failure: %v", err)
	}
	if observation.Result.ProblemCode == "" || observation.Result.HTTPStatus != 501 {
		t.Fatalf("the 501 was not recorded: %+v", observation.Result)
	}
}

func TestObserveEKITaskAsksForTheResultEvenWhenStatusTimedOut(t *testing.T) {
	var resultCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks/tsk_slow" && request.Method == http.MethodGet:
			time.Sleep(20 * time.Millisecond)
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_slow","status":"queued","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`)
		case request.URL.Path == "/v1/tasks/tsk_slow/result":
			atomic.AddInt32(&resultCalls, 1)
			writer.WriteHeader(409)
			fmt.Fprint(writer, `{"code":"RESULT_NOT_READY","detail":"task has not finished"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	observation, err := ObserveEKITask(context.Background(), server.URL, "token", "tsk_slow", 5*time.Millisecond, time.Millisecond)
	if err != nil {
		t.Fatalf("an observation after a status timeout failed: %v", err)
	}
	if atomic.LoadInt32(&resultCalls) != 1 {
		t.Fatalf("the result route was not asked after the status timeout: %d", resultCalls)
	}
	if observation.Result.ProblemCode != "RESULT_NOT_READY" {
		t.Fatalf("result: %+v", observation.Result)
	}
	if observation.AcceptancePromotedToExecution {
		t.Fatal("a not-ready result was promoted")
	}
}

func TestAnObservedEKIStepStaysDelegated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/tasks" && request.Method == http.MethodPost:
			writer.WriteHeader(202)
			fmt.Fprint(writer, `{"schema":"eki.task-accepted/v1","task_id":"tsk_step","status":"queued","request_fingerprint":"fp","submitted_at":"2026-01-01T00:00:00Z"}`)
		case request.URL.Path == "/v1/tasks/tsk_step" && request.Method == http.MethodGet:
			writer.WriteHeader(200)
			fmt.Fprint(writer, `{"schema":"eki.task-public-status/v1","task_id":"tsk_step","status":"completed","terminal_code":"COMPLETED","submitted_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:01Z"}`)
		case request.URL.Path == "/v1/tasks/tsk_step/result":
			writer.WriteHeader(409)
			fmt.Fprint(writer, `{"code":"RESULT_NOT_AVAILABLE","detail":"no accepted result"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "token")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "eki-observed",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "observe-one"},
  "steps": [{"id": "delegate", "kind": "eki", "eki": {
    "executor": "dev.example.transform", "cpuMillis": 1000, "memoryBytes": 268435456,
    "wallSeconds": 300, "outputBytesMax": 16777216, "networkBytesMax": 134217728,
    "observe": {"timeout": "100ms", "interval": "10ms"}}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Steps[0].Status != StepDelegated {
		t.Fatalf("an observed EKI step was not delegated: %+v", report.Steps[0])
	}
	if report.Verdict != VerdictPartial {
		t.Fatalf("run verdict %s, want partial", report.Verdict)
	}
	observationFile := filepath.Join(report.RunDir, "steps", "delegate", "eki-observation.json")
	raw, err := os.ReadFile(observationFile)
	if err != nil {
		t.Fatalf("observation record: %v", err)
	}
	var observation EKIObservation
	if err := json.Unmarshal(raw, &observation); err != nil {
		t.Fatal(err)
	}
	if observation.AcceptancePromotedToExecution || observation.Result.ProblemCode != "RESULT_NOT_AVAILABLE" {
		t.Fatalf("observation record: %+v", observation)
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	for _, expected := range []string{"eki-observation-terminal-code:COMPLETED", "eki-observation-result-code:RESULT_NOT_AVAILABLE", "eki-observation-promoted-to-execution:false"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("diagnostics do not contain %q: %s", expected, joined)
		}
	}
}
