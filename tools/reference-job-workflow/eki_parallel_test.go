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
	"sync"
	"testing"
)

// TestParallelEKIStepsAdmitDistinctTasksWithinMaxParallel exercises one bounded
// parallel dependency level whose steps all delegate to an external execution
// environment. Acceptance is not execution: the run may report partial and the
// steps stay delegated even when every admission succeeded. This is a reference
// runner observation of parallel dispatch, not evidence of distributed workers
// or of task execution.
func TestParallelEKIStepsAdmitDistinctTasksWithinMaxParallel(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	var idempotencyKeys []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/tasks" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get("Authorization") != "Bearer test-token" {
			writer.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(writer, `{"code":"AUTHENTICATION_REQUIRED"}`)
			return
		}
		mu.Lock()
		requests = append(requests, request.Method+" "+request.URL.Path)
		idempotencyKeys = append(idempotencyKeys, request.Header.Get("Idempotency-Key"))
		taskID := fmt.Sprintf("tsk_%02d", len(requests))
		mu.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusAccepted)
		fmt.Fprintf(writer, `{"schema":"eki.task-accepted/v1","task_id":%q,"status":"queued","submitted_at":"2026-01-01T00:00:00Z","replayed":false,"request_fingerprint":"fp-%s"}`, taskID, taskID)
	}))
	defer server.Close()
	t.Setenv("EKI_CONTROL_TOKEN", "test-token")

	directory := t.TempDir()
	steps := []string{
		`{"id":"a","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}`,
		`{"id":"b","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}`,
		`{"id":"c","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}`,
	}
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"eki-parallel","revision":"1","runKey":{"source":"fixed","value":"eki-parallel-one"},"limits":{"maxParallel":3},"steps":[%s]}`, SchemaVersion, strings.Join(steps, ","))
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
		EKIURL:      server.URL,
		EKITokenEnv: "EKI_CONTROL_TOKEN",
	})
	if err != nil {
		t.Fatalf("parallel eki run: %v", err)
	}
	if report.Verdict != VerdictPartial {
		t.Fatalf("verdict=%s; a run whose steps were only admitted must stay partial (steps=%+v)", report.Verdict, report.Steps)
	}
	if report.Execution.Mode != "bounded-parallel" || report.Execution.MaxParallel != 3 {
		t.Fatalf("execution=%+v", report.Execution)
	}
	if len(report.Steps) != 3 {
		t.Fatalf("steps=%d", len(report.Steps))
	}
	seenTaskIDs := map[string]bool{}
	for _, step := range report.Steps {
		if step.Status != StepDelegated {
			t.Fatalf("step %s status=%s; acceptance must stay delegated", step.ID, step.Status)
		}
		joined := strings.Join(step.Diagnostics, " ")
		if !strings.Contains(joined, "acceptance-is-not-execution:true") {
			t.Fatalf("step %s does not name the acceptance/execution boundary: %s", step.ID, joined)
		}
		submissionPath := filepath.Join(report.RunDir, "steps", step.ID, "eki-submission.json")
		raw, readErr := os.ReadFile(submissionPath)
		if readErr != nil {
			t.Fatalf("step %s did not record its admission: %v", step.ID, readErr)
		}
		var submission struct {
			TaskID                   string `json:"taskId"`
			Status                   string `json:"status"`
			AcceptanceIsNotExecution bool   `json:"acceptanceIsNotExecution"`
			RequestFingerprint       string `json:"requestFingerprint"`
		}
		if decodeErr := json.Unmarshal(raw, &submission); decodeErr != nil {
			t.Fatalf("decode step %s admission: %v", step.ID, decodeErr)
		}
		if submission.TaskID == "" || seenTaskIDs[submission.TaskID] {
			t.Fatalf("step %s recorded task id %q; want a distinct admission per step", step.ID, submission.TaskID)
		}
		seenTaskIDs[submission.TaskID] = true
		if !submission.AcceptanceIsNotExecution {
			t.Fatalf("step %s admission record does not keep acceptance-is-not-execution", step.ID)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatalf("POST /v1/tasks count=%d; want one admission per parallel step (%v)", len(requests), requests)
	}
	seenKeys := map[string]bool{}
	for _, key := range idempotencyKeys {
		if key == "" || seenKeys[key] {
			t.Fatalf("idempotency keys are missing or duplicated: %v", idempotencyKeys)
		}
		seenKeys[key] = true
	}
}
