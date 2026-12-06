package executionobservation_test

import (
	"path/filepath"
	"testing"

	"tei/internal/executionobservation"
	"tei/internal/runlog"
)

// TestObserveReportsARunningRun checks a journal whose latest line is still
// running reports ProgressRunning. A run that has recorded work but has not
// finished must not be reported as completed, and the word that says so is part
// of the exported vocabulary, so it is exercised here rather than assumed.
func TestObserveReportsARunningRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{{
		RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		Steps: []string{"sales.order.create"},
	}})

	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if !observation.Complete || len(observation.Runs) != 1 {
		t.Fatalf("unexpected observation: %+v", observation)
	}
	run := observation.Runs[0]
	if run.Progress != executionobservation.ProgressRunning {
		t.Fatalf("an unfinished run: progress=%q, want %q", run.Progress, executionobservation.ProgressRunning)
	}
	// A running run is neither completed nor failed, and a later observer must
	// not read the recorded step as a finished run.
	if run.Progress == executionobservation.ProgressCompleted || run.Progress == executionobservation.ProgressFailed {
		t.Fatalf("a running run was reported as finished: %q", run.Progress)
	}
	if len(run.Steps) != 1 || run.Steps[0] != "sales.order.create" {
		t.Fatalf("the recorded step is not reported: %v", run.Steps)
	}
}

// TestProgressVocabularyIsFiveFixedValues pins the whole exported vocabulary, so
// a value cannot be renamed or dropped without this test noticing. Four of the
// five are the journal's own statuses; the fifth marks a run that was never
// recorded, which a Lookup on a complete read can report.
func TestProgressVocabularyIsFiveFixedValues(t *testing.T) {
	values := map[string]string{
		executionobservation.ProgressNotStarted: "not-started",
		executionobservation.ProgressRunning:    "running",
		executionobservation.ProgressCompleted:  "completed",
		executionobservation.ProgressBlocked:    "blocked",
		executionobservation.ProgressFailed:     "failed",
	}
	if len(values) != 5 {
		t.Fatalf("the progress vocabulary has %d distinct values, want 5", len(values))
	}
	for constant, want := range values {
		if constant != want {
			t.Fatalf("progress constant %q no longer spells %q", constant, want)
		}
	}
}
