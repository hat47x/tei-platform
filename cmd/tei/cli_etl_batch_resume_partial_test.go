package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// TestAResumeOfAJournaledPartialRunIsRefusedUntilFencingIsProven fixes the
// resume boundary end to end: a run that published a PARTIAL verdict (the read
// could not be completed, so the work did not finish) is journaled as
// `running` with the versions it read, and the next `-resume` over the same
// versions is REFUSED naming attempt-fence — because design §9.2 requires the
// earlier attempt's fencing to be provably stale before a resume touches
// anything, and a fresh CLI process cannot prove that. Shared-Host fencing is
// #4194 W8, out of this slice. The versions comparison (plan/source) passing
// while only attempt-fence fails is itself the evidence that the wiring
// compares like with like.
//
// The partial run is produced for real: an input whose final line is cut
// mid-record, so the read cannot reach its end (N-11's true partial, not an
// empty complete input). The journal is the one the runner itself writes.
func TestAResumeOfAJournaledPartialRunIsRefusedUntilFencingIsProven(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")

	// Cut the fixed input before its final line ends: the read reaches the
	// boundary mid-record and reports partial, not complete and not empty.
	original := readFixed(t, etlInput)
	lines := strings.Split(strings.TrimRight(string(original), "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("the fixture has %d lines; the test needs at least 3 to cut one", len(lines))
	}
	partialInput := filepath.Join(dir, "orders-partial.tsv")
	partial := strings.Join(lines[:len(lines)-1], "\n") + "\nO-9999\tACME\taccepted\t2"
	if err := os.WriteFile(partialInput, []byte(partial), 0o644); err != nil {
		t.Fatal(err)
	}

	// The first attempt runs with the journal named. Its verdict is partial
	// and it is journaled as running: the work did not finish.
	firstDir := filepath.Join(dir, "first")
	code, first := cliEntryResume(t, firstDir, journal, true, partialInput)
	if code != 3 || first.Verdict != "partial" {
		t.Fatalf("the truncated input did not produce a partial run: code=%d verdict=%q reason=%q",
			code, first.Verdict, first.Reason)
	}

	// The journal records it as running, with the versions the attempt read.
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var last runlog.Record
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &last); err != nil {
		t.Fatal(err)
	}
	if last.Status != runlog.Running {
		t.Fatalf("journal status=%q, want running (the run did not finish)", last.Status)
	}
	if last.Attempt != 1 {
		t.Fatalf("journal attempt=%d, want 1", last.Attempt)
	}
	if last.PlanRevision == "" || last.SourceRevision == "" {
		t.Fatalf("the journal record does not carry the versions: %+v", last)
	}

	// The next -resume over the same versions: the journal agrees on the
	// versions, but the attempt-fence condition is NOT provable from a fresh
	// CLI process — design §9.2 says a restarted process becomes a new
	// attempt/fence, and numeric equality with the recorded owner is not what
	// proves safety. Shared-Host fencing is #4194 W8, out of this slice. So
	// the honest answer is a refusal naming attempt-fence, and no work runs.
	secondDir := filepath.Join(dir, "second")
	code2, second := cliEntryResume(t, secondDir, journal, true, partialInput)
	if code2 != 3 || second.Verdict != "refused" {
		t.Fatalf("the resume without fencing proof was not refused: code=%d verdict=%q reason=%q", code2, second.Verdict, second.Reason)
	}
	if !strings.Contains(second.Reason, "attempt-fence") {
		t.Fatalf("the refusal does not name the attempt-fence condition: %q", second.Reason)
	}
	if second.ResumeDecision != nil {
		t.Fatalf("a refused run carries no resume decision: %+v", second.ResumeDecision)
	}
	// No output was published by the refused attempt.
	if _, err := os.Stat(secondDir); !os.IsNotExist(err) {
		t.Fatalf("the refused run wrote into the output directory: stat err=%v", err)
	}
	// The journal still holds only the original attempt: the refusal did not
	// write one.
	raw, err = os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	lines2 := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines2) != 1 {
		t.Fatalf("journal lines=%d, want 1 (the refusal does not journal anything)", len(lines2))
	}
}

// TestAPartialRunJournalRecordCarriesTheVersionsForTheNextDecision fixes what
// the next decision reads: a partial run's journal record carries the plan and
// source revisions the attempt ran under, so the next attempt's -resume
// compares like with like instead of against an absent version.
func TestAPartialRunJournalRecordCarriesTheVersionsForTheNextDecision(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")

	original := readFixed(t, etlInput)
	lines := strings.Split(strings.TrimRight(string(original), "\n"), "\n")
	partialInput := filepath.Join(dir, "orders-partial.tsv")
	partial := strings.Join(lines[:len(lines)-1], "\n") + "\nO-9999\tACME\taccepted\t2"
	if err := os.WriteFile(partialInput, []byte(partial), 0o644); err != nil {
		t.Fatal(err)
	}

	firstDir := filepath.Join(dir, "first")
	cliEntryResume(t, firstDir, journal, true, partialInput)

	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var last runlog.Record
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &last); err != nil {
		t.Fatal(err)
	}
	// The version the decision compares is exactly what the journal carries:
	// both revisions present, so the comparison is like with like.
	version := etlbatchslice.VersionForJournal(last)
	if version == nil {
		t.Fatalf("the partial run's journal record carries no version: %+v", last)
	}
	if version.Plan == "" || version.Source == "" {
		t.Fatalf("the journal version has empty columns: %+v", version)
	}
}
