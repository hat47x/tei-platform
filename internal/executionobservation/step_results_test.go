package executionobservation_test

import (
	"path/filepath"
	"testing"

	"tei/internal/executionobservation"
	"tei/internal/runlog"
)

// TestObserveCarriesTheAnswersEachOperationGave checks the observation reports
// what each operation answered, which is the D0 "variables" half: not just
// which steps finished, but what each one said.
//
// The answers come from the journal's stepResults, which the runner writes
// from what its step function returned. The outcome is the runner's
// three-valued answer carried through, and the detail is what the runner said
// about it.
func TestObserveCarriesTheAnswersEachOperationGave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps: []string{"sales.order.create"},
			StepResults: []runlog.StepResult{
				{
					Operation: "sales.order.create",
					Outcome:   "resolved",
					Detail:    "the create answered with a receipt",
				},
				{
					Operation: "sales.order.submit",
					Outcome:   "blocked",
					Detail:    "the month is closed, so the submit was not attempted",
				},
			},
		},
	})

	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if !observation.Complete || len(observation.Runs) != 1 {
		t.Fatalf("unexpected observation: %+v", observation)
	}
	run := observation.Runs[0]
	if len(run.StepResults) != 2 {
		t.Fatalf("the observation carries %d answers, want 2", len(run.StepResults))
	}
	// The answers are in the order the plan declared them, so a reader can
	// line them up with the steps without re-sorting.
	if run.StepResults[0].Operation != "sales.order.create" ||
		run.StepResults[0].Outcome != "resolved" {
		t.Fatalf("the first answer is wrong: %+v", run.StepResults[0])
	}
	if run.StepResults[1].Operation != "sales.order.submit" ||
		run.StepResults[1].Outcome != "blocked" {
		t.Fatalf("the second answer is wrong: %+v", run.StepResults[1])
	}
	// The detail is what the runner said, not an interpretation of it.
	if run.StepResults[1].Detail != "the month is closed, so the submit was not attempted" {
		t.Fatalf("the second answer's detail is %q", run.StepResults[1].Detail)
	}
}

// TestObserveFailsAStepAnswerWithAnUnknownOutcome checks that a step answer
// the package does not understand fails the read, instead of being reported as
// a made-up outcome.
func TestObserveFailsAStepAnswerWithAnUnknownOutcome(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps: []string{"sales.order.create"},
			StepResults: []runlog.StepResult{
				{Operation: "sales.order.create", Outcome: "succeeded"},
			},
		},
	})

	_, err := executionobservation.Observe(path)
	if err == nil {
		t.Fatal("a step answer with an unknown outcome was accepted")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("the test lost its path")
	}
}
