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

// TestParallelEKIObservationKeepsEachTaskSeparate runs three admitted Tasks in
// one bounded parallel level, each with its own observation. The status route
// never becomes terminal and the result route answers RESULT_NOT_READY, so the
// test also pins that parallel observation does not promote acceptance to
// execution and does not collapse the three Tasks into one shared state.
func TestParallelEKIObservationKeepsEachTaskSeparate(t *testing.T) {
	var mu sync.Mutex
	postCount := 0
	taskIDs := map[string]bool{}
	statusReads := map[string]int{}
	resultReads := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer observe-token" {
			writer.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(writer, `{"code":"AUTHENTICATION_REQUIRED"}`)
			return
		}
		if request.Method == http.MethodPost && request.URL.Path == "/v1/tasks" {
			mu.Lock()
			postCount++
			taskID := fmt.Sprintf("tsk_obs_%02d", postCount)
			taskIDs[taskID] = true
			mu.Unlock()
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusAccepted)
			fmt.Fprintf(writer, `{"schema":"eki.task-accepted/v1","task_id":%q,"status":"queued","submitted_at":"2026-01-01T00:00:00Z","replayed":false,"request_fingerprint":"fp"}`, taskID)
			return
		}
		if request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/v1/tasks/") {
			rest := strings.TrimPrefix(request.URL.Path, "/v1/tasks/")
			if strings.HasSuffix(rest, "/result") {
				taskID := strings.TrimSuffix(rest, "/result")
				mu.Lock()
				resultReads[taskID]++
				mu.Unlock()
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusConflict)
				fmt.Fprint(writer, `{"code":"RESULT_NOT_READY","detail":"the task has no accepted result"}`)
				return
			}
			mu.Lock()
			statusReads[rest]++
			mu.Unlock()
			writer.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(writer, `{"status":"queued","attempt_count":0,"updated_at":"2026-01-01T00:00:00Z"}`)
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	t.Setenv("EKI_CONTROL_TOKEN", "observe-token")

	directory := t.TempDir()
	steps := []string{
		observationStep("a"),
		observationStep("b"),
		observationStep("c"),
	}
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"eki-observe-parallel","revision":"1","runKey":{"source":"fixed","value":"eki-observe-one"},"limits":{"maxParallel":3},"steps":[%s]}`, SchemaVersion, strings.Join(steps, ","))
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
		EKIURL:      server.URL,
		EKITokenEnv: "EKI_CONTROL_TOKEN",
	})
	if err != nil {
		t.Fatalf("parallel eki observation run: %v", err)
	}
	if report.Verdict != VerdictPartial {
		t.Fatalf("verdict=%s; admitted and observed tasks are still not executed work", report.Verdict)
	}
	if len(report.Steps) != 3 {
		t.Fatalf("steps=%d; want 3", len(report.Steps))
	}
	for _, step := range report.Steps {
		if step.Status != StepDelegated {
			t.Fatalf("step %s status=%s; observation must not promote acceptance", step.ID, step.Status)
		}
		joined := strings.Join(step.Diagnostics, " ")
		if !strings.Contains(joined, "eki-observation-promoted-to-execution:false") {
			t.Fatalf("step %s does not state that observation is not execution: %s", step.ID, joined)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if postCount != 3 || len(taskIDs) != 3 {
		t.Fatalf("admissions=%d distinct=%d; want 3 distinct Tasks", postCount, len(taskIDs))
	}
	if len(resultReads) != 3 {
		t.Fatalf("result reads=%v; want one per Task", resultReads)
	}
	for taskID := range taskIDs {
		if statusReads[taskID] == 0 {
			t.Fatalf("task %s was never polled for its status", taskID)
		}
		if resultReads[taskID] != 1 {
			t.Fatalf("task %s result reads=%d; want one observation", taskID, resultReads[taskID])
		}
	}
}

func observationStep(id string) string {
	return fmt.Sprintf(`{"id":%q,"kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728,"observe":{"timeout":"80ms","interval":"20ms"}}}`, id)
}

// TestParallelEKIObservationRecordsAreReadable re-reads the per-step observation
// files the run wrote, so the assertions do not depend on the runner's own
// report object alone.
func TestParallelEKIObservationRecordsAreReadable(t *testing.T) {
	var mu sync.Mutex
	postCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer observe-token" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/v1/tasks":
			mu.Lock()
			postCount++
			taskID := fmt.Sprintf("tsk_read_%02d", postCount)
			mu.Unlock()
			writer.WriteHeader(http.StatusAccepted)
			fmt.Fprintf(writer, `{"schema":"eki.task-accepted/v1","task_id":%q,"status":"queued","submitted_at":"2026-01-01T00:00:00Z","request_fingerprint":"fp"}`, taskID)
		case request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/result"):
			writer.WriteHeader(http.StatusConflict)
			fmt.Fprint(writer, `{"code":"RESULT_NOT_READY","detail":"no accepted result yet"}`)
		case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/v1/tasks/"):
			fmt.Fprint(writer, `{"status":"queued","updated_at":"2026-01-01T00:00:00Z"}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	t.Setenv("EKI_CONTROL_TOKEN", "observe-token")

	directory := t.TempDir()
	step := observationStep("only")
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"eki-observe-record","revision":"1","runKey":{"source":"fixed","value":"eki-observe-record-one"},"steps":[%s]}`, SchemaVersion, step)
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
		EKIURL:      server.URL,
		EKITokenEnv: "EKI_CONTROL_TOKEN",
	})
	if err != nil {
		t.Fatalf("observation record run: %v", err)
	}
	observationPath := filepath.Join(report.RunDir, "steps", "only", "eki-observation.json")
	raw, err := os.ReadFile(observationPath)
	if err != nil {
		t.Fatalf("read the observation record: %v", err)
	}
	var observation EKIObservation
	if err := json.Unmarshal(raw, &observation); err != nil {
		t.Fatalf("decode the observation record: %v", err)
	}
	if observation.PollCount == 0 {
		t.Fatalf("observation recorded no status polls: %+v", observation)
	}
	if observation.Status.State != "queued" {
		t.Fatalf("observed state=%q; want the non-terminal queued state", observation.Status.State)
	}
	if observation.Result.HTTPStatus != http.StatusConflict || observation.Result.Available {
		t.Fatalf("result observation=%+v; a 409 must be recorded as an unavailable result", observation.Result)
	}
	if observation.ExternalEffect != "unknown" || observation.AcceptancePromotedToExecution {
		t.Fatalf("observation promoted acceptance to execution: %+v", observation)
	}
	if observation.TaskID == "" {
		t.Fatal("observation record does not name its Task")
	}
}
