package main

import (
	"path/filepath"
	"testing"

	"tei/internal/runlog"
)

// runPlanObservationJournal prepares a journal file a test can name, and a
// writer for it.
func runPlanObservationJournal(t *testing.T) (string, runlog.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	return path, runlog.File{Path: path}
}

// TestRunPlanObservationIsAbsentWithoutARunLog checks that the field is absent
// when -run-log was not given: an answer without a journal must not invent a
// reading of one.
func TestRunPlanObservationIsAbsentWithoutARunLog(t *testing.T) {
	if got := runPlanObservation("", "any"); got != nil {
		t.Fatalf("runPlanObservation answered %+v without a run log", got)
	}
}

// TestRunPlanObservationIsAbsentWhenTheJournalCannotBeRead checks that a
// journal that fails to read does not break the preflight: the answer keeps
// its preflight and omits the observation, because hiding the preflight behind
// a broken reading would be worse than answering without it.
func TestRunPlanObservationIsAbsentWhenTheJournalCannotBeRead(t *testing.T) {
	// A directory is not a JSON Lines file, so reading it fails.
	if got := runPlanObservation(t.TempDir(), "any"); got != nil {
		t.Fatalf("runPlanObservation answered %+v from an unreadable journal", got)
	}
}

// TestRunPlanObservationReadsWhatTheJournalRecorded checks the happy path: a
// journal that holds a record for the run key is read, and the answer is the
// recorded steps, answers, unresolved operations and revisions.
func TestRunPlanObservationReadsWhatTheJournalRecorded(t *testing.T) {
	path, journal := runPlanObservationJournal(t)
	runKey := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		Steps:          []string{"sales.order.create"},
		Unresolved:     []string{"sales.order.submit"},
		PlanRevision:   "sha256:plan-one",
		SourceRevision: "sha256:source-one",
		StepResults: []runlog.StepResult{
			{Operation: "sales.order.create", Outcome: "resolved", Detail: "a receipt"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	run := runPlanObservation(path, string(runKey))
	if run == nil {
		t.Fatal("runPlanObservation answered nil for a recorded run")
	}
	if len(run.Steps) != 1 || run.Steps[0] != "sales.order.create" {
		t.Fatalf("the finished steps are %v", run.Steps)
	}
	if len(run.Unresolved) != 1 || run.Unresolved[0] != "sales.order.submit" {
		t.Fatalf("the unresolved operations are %v", run.Unresolved)
	}
	if run.PlanRevision != "sha256:plan-one" || run.SourceRevision != "sha256:source-one" {
		t.Fatalf("the revisions are %q / %q", run.PlanRevision, run.SourceRevision)
	}
	if len(run.StepResults) != 1 || run.StepResults[0].Operation != "sales.order.create" {
		t.Fatalf("the answers are %+v", run.StepResults)
	}
}

// TestRunPlanObservationIsAbsentForAnUnrecordedRunKey checks that a journal
// that holds no record for this run key answers nil: "no record" is not an
// observation to render, and an empty Run would look like an attempt that
// recorded nothing.
func TestRunPlanObservationIsAbsentForAnUnrecordedRunKey(t *testing.T) {
	path, journal := runPlanObservationJournal(t)
	if err := journal.Append(runlog.Record{
		RunKey: runlog.RunKey("other.plan", []string{"k"}),
		PlanID: "other.plan",
	}); err != nil {
		t.Fatal(err)
	}
	if run := runPlanObservation(path, string(runlog.RunKey("sales.monthly_close", []string{"2026-11"}))); run != nil {
		t.Fatalf("runPlanObservation answered %+v for an unrecorded run key", run)
	}
}
