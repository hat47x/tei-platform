package executionobservation_test

import (
	"path/filepath"
	"testing"

	"tei/internal/executionobservation"
	"tei/internal/runlog"
)

// TestObserveReportsUnresolvedAndRevisions checks the observation carries what
// a reader needs to see a stopped attempt correctly.
//
// An unresolved operation is not a finished step and not a failure: the earlier
// attempt ended without saying whether its effect landed, and the design's rule
// is "resolve the unknown before reprocessing". The revisions are what the
// attempt ran under; a resumed attempt must match them, so a reader comparing
// an old journal with a resumed one needs both.
func TestObserveReportsUnresolvedAndRevisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps: []string{"sales.order.create"},
			// The first attempt stopped after the create without saying
			// whether the submit landed.
			Unresolved:     []string{"sales.order.submit"},
			PlanRevision:   "sha256:plan-one",
			SourceRevision: "sha256:source-one",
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

	// An unresolved operation is carried in its own list, so a reader cannot
	// mistake it for a finished step.
	if len(run.Unresolved) != 1 || run.Unresolved[0] != "sales.order.submit" {
		t.Fatalf("unresolved is not reported: %+v", run.Unresolved)
	}
	for _, step := range run.Steps {
		if step == "sales.order.submit" {
			t.Fatalf("the unresolved operation is listed as a finished step: %v", run.Steps)
		}
	}

	// The revisions are what the attempt ran under. An empty value would read
	// as "the plan had no revision", which is a different statement.
	if run.PlanRevision != "sha256:plan-one" {
		t.Fatalf("the plan revision is %q", run.PlanRevision)
	}
	if run.SourceRevision != "sha256:source-one" {
		t.Fatalf("the source revision is %q", run.SourceRevision)
	}

	// The unresolved list does not change the progress: the attempt is still
	// running, not failed.
	if run.Progress != executionobservation.ProgressRunning {
		t.Fatalf("progress=%q, want running", run.Progress)
	}
}

// TestObserveCarriesTheLatestAttemptFieldsFromTheLatestRecord checks that a
// later record replaces the earlier one's fields, so the answer describes the
// attempt the journal says is current.
func TestObserveCarriesTheLatestAttemptFieldsFromTheLatestRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-12"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-12"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps:          []string{"sales.order.create"},
			Unresolved:     []string{"sales.order.submit"},
			PlanRevision:   "sha256:plan-one",
			SourceRevision: "sha256:source-one",
		},
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-12"},
			Attempt: 2, FenceEpoch: 2, Status: runlog.Completed,
			Steps:          []string{"sales.order.create", "sales.order.submit"},
			Unresolved:     nil,
			PlanRevision:   "sha256:plan-two",
			SourceRevision: "sha256:source-two",
		},
	})

	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	run := observation.Runs[0]
	// The second attempt resolved the unknown and completed, so the answer
	// must not carry the first attempt's unresolved list.
	if len(run.Unresolved) != 0 {
		t.Fatalf("the resolved attempt still carries an unresolved list: %+v", run.Unresolved)
	}
	if run.PlanRevision != "sha256:plan-two" || run.SourceRevision != "sha256:source-two" {
		t.Fatalf("the revisions are not from the latest record: %q / %q",
			run.PlanRevision, run.SourceRevision)
	}
	if run.Progress != executionobservation.ProgressCompleted {
		t.Fatalf("progress=%q, want completed", run.Progress)
	}
	// The history keeps both attempts, so a reader can see that an earlier
	// attempt existed without the latest line restating it.
	if len(run.History) != 2 {
		t.Fatalf("history has %d entries, want 2", len(run.History))
	}
}
