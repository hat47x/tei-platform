package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"tei/internal/runlog"
)

// The plan runner's lookup seam is connected to the external call boundary for
// an operation that declares a remote binding. These tests drive the command
// with a real HTTP receiver and a real published document, and fix the
// asymmetric mapping: only "not found" releases the step, "error" blocks it,
// and "observed" is the caller's decision rather than an automatic success.

// runPlanRemoteWorkspace declares one capability whose command pattern binds an
// http endpoint, and a plan that runs it with checkpoint resume. The operation
// is therefore a delegated step the preflight can ask the external boundary
// about.
func runPlanRemoteWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: run_plan_remote_lookup\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n")
	writeWorkspaceFile(t, root, "semantic/supply/supply.tei", `namespace supply

data Inquiry {
    attribute inquiry_id type std.identifier
    attribute item_code type std.code
    attribute requested_quantity type std.integer
}

capability supply.answer.request {
    input inquiry supply.inquiry
    outcome accepted supply.inquiry
    effect create supply.inquiry
}

run-plan supply.answers {
    operation supply.answer.request
    key supply.inquiry.inquiry_id
    concurrency singleton
    resume checkpoint
    autonomy unattended
}
`)
	writeWorkspaceFile(t, root, "applications/supply-app/application.tei", `application supply_app {
    uses semantic supply
}
`)
	writeWorkspaceFile(t, root, "applications/supply-app/patterns/answer-request.tei", `pattern supply_app.answer_request command {
    capability supply.answer.request
    interaction {
        command supply.answer.request {
            input inquiry supply.inquiry.item_code
            bind http-api {
                route "/supply/answers"
                method post
                body json
                secret supply-api-credential
            }
        }
    }
}
`)
	return root
}

// remoteLookupFixture writes the published document and the caller's binding.
func remoteLookupFixture(t *testing.T, baseURL string) (documentPath, bindingPath string) {
	t.Helper()
	directory := t.TempDir()
	document := `{
  "openapi": "3.1.0",
  "info": {"title": "supply inquiries", "version": "1.0.0"},
  "paths": {
    "/supply/answers": {
      "post": {
        "operationId": "createInquiry",
        "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Inquiry"}}}},
        "responses": {"202": {"description": "accepted"}}
      },
      "get": {
        "operationId": "lookupInquiry",
        "responses": {"200": {"description": "ok"}}
      }
    }
  },
  "components": {
    "schemas": {
      "Inquiry": {
        "type": "object",
        "required": ["inquiry_id", "item_code", "requested_quantity"],
        "properties": {
          "inquiry_id": {"type": "string"},
          "item_code": {"type": "string"},
          "requested_quantity": {"type": "integer"}
        }
      }
    }
  }
}`
	documentPath = filepath.Join(directory, "supply-api.json")
	if err := os.WriteFile(documentPath, []byte(document), 0o644); err != nil {
		t.Fatalf("write document: %v", err)
	}
	binding := fmt.Sprintf(`{
  "schemaVersion": "tei.external-binding/v0",
  "baseUrl": %q,
  "timeoutMs": 2000,
  "lookup": {"method": "GET", "path": "/supply/answers/{idempotencyKey}"}
}`, baseURL)
	bindingPath = filepath.Join(directory, "binding.json")
	if err := os.WriteFile(bindingPath, []byte(binding), 0o644); err != nil {
		t.Fatalf("write binding: %v", err)
	}
	return documentPath, bindingPath
}

// runPlanWithUnresolvedAttempt writes the run record whose earlier attempt left
// the only step's effect unknown, then answers the preflight.
func runPlanWithUnresolvedAttempt(t *testing.T, root string, inputs runPlanInputs) map[string]any {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "run.jsonl")
	keyValues := []string{"Q-1"}
	record := map[string]any{
		"runKey":       runlog.RunKey("supply.answers", keyValues),
		"planId":       "supply.answers",
		"key":          keyValues,
		"attempt":      1,
		"fenceEpoch":   1,
		"status":       "failed",
		"steps":        []string{},
		"unresolved":   []string{"supply.answer.request"},
		"planRevision": runPlanRevisionOf(t, root, "supply.answers"),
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

func firstStep(t *testing.T, preflight map[string]any) map[string]any {
	t.Helper()
	raw, ok := preflight["steps"].([]any)
	if !ok || len(raw) == 0 {
		t.Fatalf("the preflight states no step: %v", preflight)
	}
	step, ok := raw[0].(map[string]any)
	if !ok {
		t.Fatalf("the first step is not an object: %v", raw[0])
	}
	return step
}

// TestRunPlanExternalLookupNotFoundReleasesTheDelegatedStep is the one case that
// may run again: the receiver has no record under the earlier attempt's identity.
func TestRunPlanExternalLookupNotFoundReleasesTheDelegatedStep(t *testing.T) {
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

	preflight := runPlanWithUnresolvedAttempt(t, root, runPlanInputs{
		LookupBindingPath:   bindingPath,
		LookupDocumentPath:  documentPath,
		LookupOperation:     "createInquiry",
		LookupKeyTemplate:   "attempt-1/{operation}",
		LookupObservedMeans: runPlanObservedBlocked,
	})
	step := firstStep(t, preflight)
	if step["status"] != "ready" {
		t.Fatalf("step = %v, want ready", step["status"])
	}
	if want := "/supply/answers/attempt-1/supply.answer.request"; len(asked) != 1 || asked[0] != want {
		t.Fatalf("the lookup asked %v, want %q", asked, want)
	}
}

// TestRunPlanExternalLookupErrorBlocks pins the boundary: an inquiry the receiver
// refuses is a lookup error, and the step stays blocked with those words. Exit
// zero and a returned envelope are not a successful lookup.
func TestRunPlanExternalLookupErrorBlocks(t *testing.T) {
	root := runPlanRemoteWorkspace(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"code":"forbidden","message":"the receiver refused the inquiry"}`)
	}))
	t.Cleanup(server.Close)
	documentPath, bindingPath := remoteLookupFixture(t, server.URL)

	preflight := runPlanWithUnresolvedAttempt(t, root, runPlanInputs{
		LookupBindingPath:  bindingPath,
		LookupDocumentPath: documentPath,
		LookupOperation:    "createInquiry",
		LookupKeyTemplate:  "{operation}",
	})
	step := firstStep(t, preflight)
	if step["status"] != "blocked" {
		t.Fatalf("step = %v, want blocked", step["status"])
	}
	detail, _ := step["detail"].(string)
	if !strings.Contains(detail, "could not tell") || !strings.Contains(detail, "403") {
		t.Fatalf("detail = %q does not carry the boundary's words", detail)
	}
}

// TestRunPlanExternalLookupObservedIsTheCallersDecision pins that an observed
// answer is not applied by default, and that the caller can state what it means.
func TestRunPlanExternalLookupObservedIsTheCallersDecision(t *testing.T) {
	root := runPlanRemoteWorkspace(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"item_code":"A-100","available_quantity":2}`)
	}))
	t.Cleanup(server.Close)
	documentPath, bindingPath := remoteLookupFixture(t, server.URL)

	// Default: the observation is not read as applied.
	blockedPreflight := runPlanWithUnresolvedAttempt(t, root, runPlanInputs{
		LookupBindingPath:  bindingPath,
		LookupDocumentPath: documentPath,
		LookupOperation:    "createInquiry",
		LookupKeyTemplate:  "{operation}",
	})
	blockedStep := firstStep(t, blockedPreflight)
	if blockedStep["status"] != "blocked" {
		t.Fatalf("observed without a decision is %v, want blocked", blockedStep["status"])
	}
	detail, _ := blockedStep["detail"].(string)
	if !strings.Contains(detail, "undecided") {
		t.Fatalf("detail = %q does not name the undecided decision", detail)
	}

	// The caller's explicit decision: the same answer settles the step.
	appliedPreflight := runPlanWithUnresolvedAttempt(t, root, runPlanInputs{
		LookupBindingPath:   bindingPath,
		LookupDocumentPath:  documentPath,
		LookupOperation:     "createInquiry",
		LookupKeyTemplate:   "{operation}",
		LookupObservedMeans: runPlanObservedApplied,
	})
	appliedStep := firstStep(t, appliedPreflight)
	if appliedStep["status"] != "settled" {
		t.Fatalf("step = %v, want settled after the caller's decision", appliedStep["status"])
	}
}

// TestRunPlanExternalLookupIsNotAskedAboutALocalStep pins the scope: a step
// whose capability declares no remote binding is not asked about, because a
// "not found" for work that never reached the boundary would release it wrongly.
func TestRunPlanExternalLookupIsNotAskedAboutALocalStep(t *testing.T) {
	root := runPlanWorkspace(t, "unattended", "checkpoint")
	var asked int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&asked, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	documentPath, bindingPath := remoteLookupFixture(t, server.URL)

	logPath := filepath.Join(t.TempDir(), "run.jsonl")
	record := map[string]any{
		"runKey":       runlog.RunKey("sales.monthly_close", []string{"2026-10"}),
		"planId":       "sales.monthly_close",
		"key":          []string{"2026-10"},
		"attempt":      1,
		"fenceEpoch":   1,
		"status":       "failed",
		"steps":        []string{},
		"unresolved":   []string{"sales.decide_close_date"},
		"planRevision": runPlanRevisionOf(t, root, "monthly_close"),
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("encode record: %v", err)
	}
	if err := os.WriteFile(logPath, append(encoded, '\n'), 0o600); err != nil {
		t.Fatalf("write run log: %v", err)
	}
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:          root,
		Plan:               "monthly_close",
		Inputs:             []string{"month=2026-10"},
		RunLogPath:         logPath,
		LookupBindingPath:  bindingPath,
		LookupDocumentPath: documentPath,
		LookupOperation:    "createInquiry",
		LookupKeyTemplate:  "{operation}",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	step := firstStep(t, preflightOf(t, envelope))
	// The local step has no remote identity, so the external lookup answers
	// nothing and the step stays blocked instead of being released by a
	// question that was never about it.
	if step["status"] != "blocked" {
		t.Fatalf("local step = %v, want blocked", step["status"])
	}
	if atomic.LoadInt32(&asked) != 0 {
		t.Fatalf("the external receiver was asked %d times about a local step", asked)
	}
}
