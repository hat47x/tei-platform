package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/runlog"
)

// runPlanWithSenderAttempt writes a run record for supply.answers whose newest
// attempt is a lookup-only attempt 2, and whose unresolved effect names attempt
// 1 as the sender, then answers the preflight with the given inputs.
func runPlanWithSenderAttempt(t *testing.T, root string, inputs runPlanInputs, recordAttempt int, senderAttempt *int) map[string]any {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "run.jsonl")
	keyValues := []string{"Q-1"}
	record := map[string]any{
		"runKey":       runlog.RunKey("supply.answers", keyValues),
		"planId":       "supply.answers",
		"key":          keyValues,
		"attempt":      recordAttempt,
		"fenceEpoch":   recordAttempt,
		"status":       "blocked",
		"steps":        []string{},
		"unresolved":   []string{"supply.answer.request"},
		"planRevision": runPlanRevisionOf(t, root, "supply.answers"),
	}
	if senderAttempt != nil {
		record["unresolvedAttempts"] = map[string]int{"supply.answer.request": *senderAttempt}
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("encode record: %v", err)
	}
	if err := os.WriteFile(logPath, append(encoded, '\n'), 0o600); err != nil {
		t.Fatalf("write run log: %v", err)
	}
	inputs.Workspace = root
	inputs.Plan = "supply.answers"
	inputs.Inputs = []string{"inquiry_id=Q-1"}
	inputs.RunLogPath = logPath
	code, envelope := runRunPlan(t, inputs)
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	return preflightOf(t, envelope)
}

// TestTheLookupKeyAsksTheSendingAttempt fixes the `{attempt}` placeholder: the
// newest record is a lookup-only attempt 2, and the identity asked is attempt 1,
// because that is the attempt that sent.
func TestTheLookupKeyAsksTheSendingAttempt(t *testing.T) {
	root := runPlanRemoteWorkspace(t)
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"unknown-inquiry","message":"no inquiry is recorded for this key"}`)
	}))
	t.Cleanup(server.Close)
	documentPath, bindingPath := remoteLookupFixture(t, server.URL)

	sender := 1
	preflight := runPlanWithSenderAttempt(t, root, runPlanInputs{
		LookupBindingPath:   bindingPath,
		LookupDocumentPath:  documentPath,
		LookupOperation:     "createInquiry",
		LookupKeyTemplate:   "{attempt}/{operation}",
		LookupObservedMeans: runPlanObservedBlocked,
	}, 2, &sender)

	step := firstStep(t, preflight)
	if step["status"] != "ready" {
		t.Fatalf("step = %v, want ready (the sender's identity came back empty)", step["status"])
	}
	if want := "/supply/answers/1/supply.answer.request"; len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked = %v, want [%s] (attempt 1 is the sender, not attempt 2)", asked, want)
	}
}

// TestAnUnknownSendingAttemptAsksNothing fixes the fail-closed side: a record
// that cannot say which attempt sent produces no identity, so the step is not
// released and the answer names the gap instead of asking a guess.
func TestAnUnknownSendingAttemptAsksNothing(t *testing.T) {
	root := runPlanRemoteWorkspace(t)
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	documentPath, bindingPath := remoteLookupFixture(t, server.URL)

	future := 3
	for _, tc := range []struct {
		name   string
		sender *int
	}{
		{"missing", nil},
		{"later than latest recorded attempt", &future},
	} {
		t.Run(tc.name, func(t *testing.T) {
			preflight := runPlanWithSenderAttempt(t, root, runPlanInputs{
				LookupBindingPath:   bindingPath,
				LookupDocumentPath:  documentPath,
				LookupOperation:     "createInquiry",
				LookupKeyTemplate:   "{attempt}/{operation}",
				LookupObservedMeans: runPlanObservedBlocked,
			}, 2, tc.sender)
			step := firstStep(t, preflight)
			if step["status"] != "blocked" {
				t.Fatalf("step = %v, want blocked without a valid sending attempt", step)
			}
			if len(asked) != 0 {
				t.Fatalf("a guess was asked: %v", asked)
			}
			if detail, _ := step["detail"].(string); detail == "" {
				t.Fatalf("the stop does not say why: %v", step)
			}
		})
	}
}
