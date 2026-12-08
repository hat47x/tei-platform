package executionobservation_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/executionobservation"
	"tei/internal/runlog"
)

// writeJournal appends records through the run journal's own writer, so the
// tests read the same format the runner writes.
func writeJournal(t *testing.T, path string, records []runlog.Record) {
	t.Helper()
	journal := runlog.File{Path: path}
	for _, record := range records {
		if err := journal.Append(record); err != nil {
			t.Fatalf("append %+v: %v", record, err)
		}
	}
}

func TestObserveMissingFileIsCompleteAndEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("a missing journal reads as empty: %v", err)
	}
	if !observation.Complete {
		t.Fatal("a missing journal has no records, so the read is complete")
	}
	if len(observation.Runs) != 0 {
		t.Fatalf("a missing journal has no runs: %+v", observation.Runs)
	}
}

func TestObserveReportsTheLatestAttemptAndEveryLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-10"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-10"}, Attempt: 1, FenceEpoch: 1, Status: runlog.Running, Steps: []string{"sales.order.create"}},
		{RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-10"}, Attempt: 2, FenceEpoch: 2, Status: runlog.Completed, Steps: []string{"sales.order.create", "sales.order.submit"}},
	})
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if !observation.Complete || len(observation.Runs) != 1 {
		t.Fatalf("unexpected observation: %+v", observation)
	}
	run := observation.Runs[0]
	if run.Progress != executionobservation.ProgressCompleted {
		t.Fatalf("the latest record completed the run: progress=%q", run.Progress)
	}
	if got := run.Steps; len(got) != 2 || got[0] != "sales.order.create" || got[1] != "sales.order.submit" {
		t.Fatalf("steps are not in order: %v", got)
	}
	if run.Records != 2 {
		t.Fatalf("the journal holds two lines for this run: %d", run.Records)
	}
	if run.Attempt != 2 || run.FenceEpoch != 2 || run.Status != string(runlog.Completed) {
		t.Fatalf("the attempt fields did not come from the latest record: %+v", run)
	}
	if len(run.History) != 2 {
		t.Fatalf("every line is listed: %+v", run.History)
	}
	if run.History[0].Attempt != 1 || run.History[1].Attempt != 2 ||
		run.History[0].Steps != 1 || run.History[1].Steps != 2 {
		t.Fatalf("history is not the two lines in file order: %+v", run.History)
	}
}

func TestObserveReportsBlockedAsBlockedNotFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: key, PlanID: "sales.monthly_close", Attempt: 1, FenceEpoch: 1, Status: runlog.Blocked},
	})
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(observation.Runs) != 1 {
		t.Fatalf("unexpected runs: %+v", observation.Runs)
	}
	if observation.Runs[0].Progress != executionobservation.ProgressBlocked {
		t.Fatalf("a blocked run must read as blocked: %q", observation.Runs[0].Progress)
	}
	if observation.Runs[0].Progress == executionobservation.ProgressFailed {
		t.Fatal("blocked is not a failure: nothing was attempted")
	}
}

func TestObserveReportsFailedAsFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: key, PlanID: "sales.monthly_close", Attempt: 1, FenceEpoch: 1, Status: runlog.Failed},
	})
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(observation.Runs) != 1 || observation.Runs[0].Progress != executionobservation.ProgressFailed {
		t.Fatalf("a failed record must read as failed: %+v", observation.Runs)
	}
}

func TestObserveKeepsDifferentRunKeysApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	first := runlog.RunKey("sales.monthly_close", []string{"2026-10"})
	second := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: first, PlanID: "sales.monthly_close", Key: []string{"2026-10"}, Attempt: 1, FenceEpoch: 1, Status: runlog.Running},
		{RunKey: second, PlanID: "sales.monthly_close", Key: []string{"2026-11"}, Attempt: 1, FenceEpoch: 1, Status: runlog.Failed},
		{RunKey: first, PlanID: "sales.monthly_close", Key: []string{"2026-10"}, Attempt: 2, FenceEpoch: 2, Status: runlog.Completed},
	})
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(observation.Runs) != 2 {
		t.Fatalf("two run keys must not be merged: %+v", observation.Runs)
	}
	if observation.Runs[0].RunKey != first || observation.Runs[1].RunKey != second {
		t.Fatalf("runs are not in the order their keys first appear: %+v", observation.Runs)
	}
	if observation.Runs[0].Progress != executionobservation.ProgressCompleted || observation.Runs[0].Records != 2 {
		t.Fatalf("the first run lost its own lines: %+v", observation.Runs[0])
	}
	if observation.Runs[1].Progress != executionobservation.ProgressFailed || observation.Runs[1].Records != 1 {
		t.Fatalf("the second run took the first run's state: %+v", observation.Runs[1])
	}
	if got := observation.Runs[1].Key; len(got) != 1 || got[0] != "2026-11" {
		t.Fatalf("the second run lost its key values: %v", got)
	}
}

func TestObserveReportsADamagedLineAsAnIncompleteRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	content := `{"runKey":"a","planId":"sales.close","attempt":1,"fenceEpoch":1,"status":"running"}
broken
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	observation, err := executionobservation.Observe(path)
	if err == nil {
		t.Fatal("a damaged line must be reported")
	}
	if observation.Complete {
		t.Fatal("a failed read must not claim to be complete")
	}
	if len(observation.Runs) != 0 {
		t.Fatalf("a failed read must return no runs, so a partial answer is not mistaken for a complete one: %+v", observation.Runs)
	}
}

func TestObserveRejectsAnUnrecognisedStatus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-10"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: key, PlanID: "sales.monthly_close", Attempt: 1, FenceEpoch: 1, Status: runlog.Status("paused")},
	})
	observation, err := executionobservation.Observe(path)
	if err == nil {
		t.Fatal("an unrecognised status must be an error, not an invented progress")
	}
	if len(observation.Runs) != 0 {
		t.Fatalf("no run may be reported from an unrecognised status: %+v", observation.Runs)
	}
}

func TestObserveLeavesTheJournalBytesUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-10"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: key, PlanID: "sales.monthly_close", Attempt: 1, FenceEpoch: 1, Status: runlog.Running, Steps: []string{"sales.order.create"}},
		{RunKey: key, PlanID: "sales.monthly_close", Attempt: 2, FenceEpoch: 2, Status: runlog.Completed, Steps: []string{"sales.order.create", "sales.order.submit"}},
	})
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(observation.Runs) != 1 || observation.Runs[0].Records != 2 {
		t.Fatalf("the read saw no records, so the comparison would be vacuous: %+v", observation.Runs)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("observation modified the journal:\nbefore=%q\nafter=%q", before, after)
	}
}

func TestLookupDistinguishesAnUnrecordedKeyFromAnIncompleteRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	recorded := runlog.RunKey("sales.monthly_close", []string{"2026-10"})
	unrecorded := runlog.RunKey("sales.monthly_close", []string{"2026-12"})
	writeJournal(t, path, []runlog.Record{
		{RunKey: recorded, PlanID: "sales.monthly_close", Key: []string{"2026-10"}, Attempt: 1, FenceEpoch: 1, Status: runlog.Completed},
	})
	complete, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}

	run, found := complete.Lookup(recorded)
	if !found {
		t.Fatal("a recorded key must be found")
	}
	if run.Progress != executionobservation.ProgressCompleted {
		t.Fatalf("lookup lost the recorded progress: %+v", run)
	}

	absent, found := complete.Lookup(unrecorded)
	if found {
		t.Fatalf("an unrecorded key must not be found: %+v", absent)
	}
	if absent.Progress != executionobservation.ProgressNotStarted {
		t.Fatalf("an unrecorded key in a complete read has not started: %q", absent.Progress)
	}
	if !complete.Complete {
		t.Fatal("the read was complete, so \"not started\" is a fact here")
	}

	damaged := filepath.Join(t.TempDir(), "damaged.jsonl")
	if err := os.WriteFile(damaged, []byte("{\"runKey\":\"a\",\"attempt\":1}\nbroken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	incomplete, err := executionobservation.Observe(damaged)
	if err == nil {
		t.Fatal("a damaged line must be reported")
	}
	absent, found = incomplete.Lookup(recorded)
	if found {
		t.Fatalf("an incomplete read cannot report a run as found: %+v", absent)
	}
	if incomplete.Complete {
		t.Fatal("the caller must be able to see that the read was incomplete")
	}
	if absent.Progress != executionobservation.ProgressNotStarted {
		t.Fatalf("lookup on an incomplete read names the progress it cannot establish: %q", absent.Progress)
	}
}

func TestAuthorityLimitsHasSixStatements(t *testing.T) {
	limits := executionobservation.AuthorityLimits()
	if len(limits) != 6 {
		t.Fatalf("authority limits must be exactly 6 statements: %d %v", len(limits), limits)
	}
	for _, limit := range limits {
		if limit == "" {
			t.Fatalf("an authority limit is empty: %v", limits)
		}
	}
}
