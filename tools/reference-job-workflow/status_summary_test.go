package jobflow

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRunSummaryNamesPendingSteps pins the operator-facing answer: a run whose
// last record has running, unknown or delegated steps must name those steps, so
// a lookup can be aimed at them. A count alone is not an address.
func TestRunSummaryNamesPendingSteps(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := OpenJournal(journalPath)
	records := []RunRecord{
		{
			SchemaVersion: JournalSchemaVersion, RunKey: "one", SpecID: "job", SpecRevision: "1",
			Attempt: 1, StartedAt: time.Now(), Verdict: VerdictFailed,
			Steps: []StepRecord{
				{ID: "a", Status: StepSucceeded},
				{ID: "b", Status: StepUnknown},
				{ID: "c", Status: StepRunning},
				{ID: "d", Status: StepDelegated},
				{ID: "e", Status: StepNotReached},
			},
		},
		{
			SchemaVersion: JournalSchemaVersion, RunKey: "two", SpecID: "job", SpecRevision: "1",
			Attempt: 1, StartedAt: time.Now().Add(time.Minute), Verdict: VerdictComplete,
			Steps: []StepRecord{{ID: "a", Status: StepSucceeded}},
		},
	}
	for _, record := range records {
		if err := journal.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := journal.Summaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	var failed, complete RunSummary
	for _, row := range rows {
		switch row.RunKey {
		case "one":
			failed = row
		case "two":
			complete = row
		}
	}
	if got := strings.Join(failed.PendingSteps, ","); got != "b,c,d" {
		t.Fatalf("pending steps of a failed run=%q; want the running, unknown and delegated steps in declaration order", got)
	}
	if failed.Unknown != 1 {
		t.Fatalf("unknown count=%d; want 1", failed.Unknown)
	}
	if len(complete.PendingSteps) != 0 {
		t.Fatalf("a complete run named pending steps: %v", complete.PendingSteps)
	}
}

// TestPendingStepsSurvivesAJournalSnapshot pins that a crash snapshot (the last
// record is a mid-run "running" record) is also addressable, not reported as
// clean history.
func TestPendingStepsSurvivesAJournalSnapshot(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := OpenJournal(journalPath)
	if err := journal.Append(RunRecord{
		SchemaVersion: JournalSchemaVersion, RunKey: "crash", SpecID: "job", SpecRevision: "1",
		Attempt: 1, StartedAt: time.Now(), Verdict: VerdictRunning,
		Steps: []StepRecord{{ID: "first", Status: StepSucceeded}, {ID: "second", Status: StepRunning}},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := journal.Summaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || strings.Join(rows[0].PendingSteps, ",") != "second" {
		t.Fatalf("crash snapshot was not addressable: %+v", rows)
	}
}
