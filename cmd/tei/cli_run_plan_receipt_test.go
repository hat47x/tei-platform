package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// receiptWorkspace declares one capability with a command pattern and an
// attended plan, so an executed run reaches the boundary and leaves a receipt.
func receiptWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: run_plan_receipt\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n")
	writeWorkspaceFile(t, root, "semantic/sales/quote.tei", `namespace sales

data Quote {
    attribute quote_id type std.identifier
}

capability sales.quote {
    input quote sales.quote
    outcome quoted sales.quote
}
`)
	writeWorkspaceFile(t, root, "applications/app/application.tei", `application app {
    uses semantic sales
}
`)
	writeWorkspaceFile(t, root, "applications/app/patterns/quote.tei", `pattern app.quote command {
    capability sales.quote
    interaction {
        command sales.quote {
            input quote sales.quote.quote_id
        }
    }
}
`)
	writeWorkspaceFile(t, root, "semantic/sales/plan.tei", `namespace sales

run-plan quote_plan {
    operation sales.quote
    key sales.quote.quote_id
    resume checkpoint
    output sales.quote
    autonomy attended
}
`)
	return root
}

// lifecycleAttempt is one recorded attempt, as the durable lifecycle file holds
// it. Only the fields the test asserts are decoded.
type lifecycleAttempt struct {
	CommandID  string `json:"commandId"`
	Owner      string `json:"owner"`
	Generation int    `json:"generation"`
	Stage      string `json:"stage"`
	Outcome    string `json:"outcome"`
}

// readLifecycleAttempts reads the durable lifecycle file the run wrote.
func readLifecycleAttempts(t *testing.T, path string) []lifecycleAttempt {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the run wrote no lifecycle file: %v", err)
	}
	var file struct {
		Attempts []lifecycleAttempt `json:"attempts"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("the lifecycle file is not readable JSON: %v (%s)", err, raw)
	}
	return file.Attempts
}

// TestAnExecutedRunLeavesAReceiptInTheLifecycle fixes the receipt closure: a
// plan run that names a durable lifecycle records each step's attempt there,
// keyed by the run, the operation and the attempt, with the run as the owner.
func TestAnExecutedRunLeavesAReceiptInTheLifecycle(t *testing.T) {
	root := receiptWorkspace(t)
	runLog := filepath.Join(t.TempDir(), "run.jsonl")
	lifecycle := filepath.Join(t.TempDir(), "lifecycle.json")

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:       root,
		Plan:            "quote_plan",
		Inputs:          []string{"quote_id=Q1"},
		OperationInputs: []string{"quote=Q1"},
		Application:     "app",
		RunLogPath:      runLog,
		LifecyclePath:   lifecycle,
		Execute:         true,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}

	attempts := readLifecycleAttempts(t, lifecycle)
	if len(attempts) != 1 {
		t.Fatalf("attempts=%+v, want one receipt for the one-step plan", attempts)
	}
	attempt := attempts[0]
	if attempt.Owner != "tei run-plan" || attempt.Generation != 1 {
		t.Fatalf("receipt=%+v, want owner and generation the run stated", attempt)
	}
	if !strings.Contains(attempt.CommandID, "sales.quote") {
		t.Fatalf("the receipt does not name the operation: %q", attempt.CommandID)
	}
	if !strings.HasSuffix(attempt.CommandID, "#1") {
		t.Fatalf("the receipt does not name the attempt: %q", attempt.CommandID)
	}
	if attempt.Stage != "observed" {
		t.Fatalf("stage=%q, want observed (the attempt was watched)", attempt.Stage)
	}
}

func TestRunPlanUnreadableLifecycleDoesNotAnswerNotApplied(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lifecycle.json")
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	resolve := runPlanResolver(runPlanInputs{LifecyclePath: path}, semantic.RunPlan{}, nil, nil)
	if resolve == nil {
		t.Fatal("unreadable lifecycle was treated as an omitted lookup")
	}
	resolution, err := resolve(context.Background(), "sales.quote")
	if resolution != "" || err == nil || !strings.Contains(err.Error(), "-lifecycle") {
		t.Fatalf("unreadable lifecycle must block: resolution=%q err=%v", resolution, err)
	}
}

func TestRunPlanExecuteRefusesUnreadableRequestedLifecycle(t *testing.T) {
	root := receiptWorkspace(t)
	path := filepath.Join(t.TempDir(), "lifecycle.json")
	runLog := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root, Plan: "quote_plan", Inputs: []string{"quote_id=Q1"},
		OperationInputs: []string{"quote=Q1"}, Application: "app",
		RunLogPath: runLog, LifecyclePath: path, Execute: true,
	})
	if code == 0 || !strings.Contains(fmt.Sprint(envelope), "-lifecycle") {
		t.Fatalf("explicit unreadable lifecycle must refuse execution: code=%d envelope=%v", code, envelope)
	}
	if _, err := os.Stat(runLog); !os.IsNotExist(err) {
		t.Fatalf("refused execution must not start a run: stat error=%v", err)
	}
}

// TestASecondAttemptGetsItsOwnReceipt fixes the keying that lets a plan retry
// after a clean rejection: each attempt is a distinct command, so the
// lifecycle's "do not re-dispatch an observed command" rule never contradicts
// the plan's resume rules, and both receipts stay where a lookup needs them.
func TestASecondAttemptGetsItsOwnReceipt(t *testing.T) {
	root := receiptWorkspace(t)
	runLog := filepath.Join(t.TempDir(), "run.jsonl")
	lifecycle := filepath.Join(t.TempDir(), "lifecycle.json")

	first := runPlanInputs{
		Workspace: root,
		Plan:      "quote_plan",
		Inputs:    []string{"quote_id=Q1"},
		// No operation input at all: the boundary refuses the request for a
		// missing input, which leaves an observed non-committed attempt.
		OperationInputs: nil,
		Application:     "app",
		RunLogPath:      runLog,
		LifecyclePath:   lifecycle,
		Execute:         true,
	}
	// An empty input is refused by the boundary, which leaves an observed
	// non-committed attempt: a clean rejection the next attempt may retry.
	code, envelope := runRunPlan(t, first)
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if attempts := readLifecycleAttempts(t, lifecycle); len(attempts) != 1 {
		t.Fatalf("attempts=%+v, want the first receipt", attempts)
	}

	second := first
	second.OperationInputs = []string{"quote=Q1"}
	code, envelope = runRunPlan(t, second)
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	attempts := readLifecycleAttempts(t, lifecycle)
	if len(attempts) != 2 {
		t.Fatalf("attempts=%+v, want one receipt per attempt", attempts)
	}
	if attempts[1].Generation != 2 || !strings.HasSuffix(attempts[1].CommandID, "#2") {
		t.Fatalf("second receipt=%+v, want attempt 2 under its own key", attempts[1])
	}
	if attempts[0].CommandID == attempts[1].CommandID {
		t.Fatalf("both attempts recorded the same command identity: %q", attempts[0].CommandID)
	}
}
