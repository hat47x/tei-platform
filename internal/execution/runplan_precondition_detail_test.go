package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/semantic"
)

// attendedPlan is a plan that a person supervises. It is the default when a
// plan does not declare `autonomy unattended`.
func attendedPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "sales.attended_close",
		Operations: []core.CanonicalID{"sales.close"},
		Key:        []core.CanonicalID{"sales.period.month"},
		Resume:     "none",
	}
}

// An attended run keeps running when a precondition is unmet: a person is
// present to handle the refusal. What it must not do is hide that fact. Before
// this, a step that ran with an unmet precondition was recorded exactly like a
// step that ran with every precondition met, so a reader could not tell them
// apart.
func TestAttendedRunRecordsAnUnmetPreconditionWithoutStopping(t *testing.T) {
	journal := &runJournal{}
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	preconditions := func(core.CanonicalID) string { return "the period is closed" }

	_, results, err := execution.RunPlan(context.Background(), attendedPlan(), []string{"2026-10"}, journal, step, preconditions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !called {
		t.Fatal("an attended run must still run the step when a precondition is unmet")
	}
	if len(results) != 1 {
		t.Fatalf("results=%d, want 1", len(results))
	}
	if results[0].Status != "resolved" {
		t.Fatalf("status=%q, want resolved: a person handles the refusal", results[0].Status)
	}
	if !strings.Contains(results[0].Detail, "the period is closed") {
		t.Fatalf("detail=%q, want it to carry the unmet precondition", results[0].Detail)
	}
}

// When every precondition holds, the detail stays as the step reported it. The
// new reason must not appear out of nowhere.
func TestAttendedRunKeepsTheStepDetailWhenPreconditionsHold(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved", Detail: "wrote 3 rows"}
	}
	preconditions := func(core.CanonicalID) string { return "" }

	_, results, err := execution.RunPlan(context.Background(), attendedPlan(), []string{"2026-10"}, journal, step, preconditions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if results[0].Detail != "wrote 3 rows" {
		t.Fatalf("detail=%q, want the step's own detail unchanged", results[0].Detail)
	}
}

// A step that already explained itself keeps its explanation, and the unmet
// precondition is added after it. Neither may overwrite the other.
func TestAttendedRunKeepsBothDetails(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved", Detail: "wrote 3 rows"}
	}
	preconditions := func(core.CanonicalID) string { return "the period is closed" }

	_, results, err := execution.RunPlan(context.Background(), attendedPlan(), []string{"2026-10"}, journal, step, preconditions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	detail := results[0].Detail
	if !strings.Contains(detail, "wrote 3 rows") || !strings.Contains(detail, "the period is closed") {
		t.Fatalf("detail=%q, want both the step's detail and the unmet precondition", detail)
	}
	if !strings.Contains(detail, "; ") {
		t.Fatalf("detail=%q, want the two parts separated so neither reads as the other", detail)
	}
}

// A failed step is not given the unmet-precondition note: its own failure is
// the reason the record needs, and adding a second reason would suggest the
// precondition caused the failure.
func TestFailedStepIsNotGivenTheUnmetPreconditionNote(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "failed", Detail: "the write was refused"}
	}
	preconditions := func(core.CanonicalID) string { return "the period is closed" }

	_, results, err := execution.RunPlan(context.Background(), attendedPlan(), []string{"2026-10"}, journal, step, preconditions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if results[0].Detail != "the write was refused" {
		t.Fatalf("detail=%q, want only the step's own failure", results[0].Detail)
	}
}

// With no precondition function configured, nothing is added. The absence of a
// reason means "nobody asked", not "the precondition held".
func TestNoPreconditionFunctionAddsNothing(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}

	_, results, err := execution.RunPlan(context.Background(), attendedPlan(), []string{"2026-10"}, journal, step, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if results[0].Detail != "" {
		t.Fatalf("detail=%q, want empty", results[0].Detail)
	}
}

// An unattended run keeps its previous behaviour: an unmet precondition blocks
// the step and stops the plan. The new note belongs to the attended path only.
func TestUnattendedRunStillBlocksOnAnUnmetPrecondition(t *testing.T) {
	journal := &runJournal{}
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	preconditions := func(core.CanonicalID) string { return "the period is closed" }
	plan := attendedPlan()
	plan.Autonomy = "unattended"

	_, results, err := execution.RunPlan(context.Background(), plan, []string{"2026-10"}, journal, step, preconditions)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if called {
		t.Fatal("an unattended run must not run the step when a precondition is unmet")
	}
	if len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("results=%+v, want one blocked step", results)
	}
	if results[0].Detail != "the period is closed" {
		t.Fatalf("detail=%q, want the reason as the whole detail", results[0].Detail)
	}
}
