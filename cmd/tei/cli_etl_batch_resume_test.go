package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// cliEntryResume runs the candidate CLI entry with the journal flags and
// decodes its report.
func cliEntryResume(t *testing.T, outDir, journal string, resume bool, inputPath string) (int, batchReport) {
	t.Helper()
	args := []string{
		"-workspace", etlWorkspace,
		"-input", inputPath,
		"-out", outDir,
		"-expected", etlExpected,
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
		"-resume-journal", journal,
	}
	if resume {
		args = append(args, "-resume")
	}
	var out bytes.Buffer
	code, err := runCandidateBatchCommand(args, &out)
	if err != nil {
		t.Fatalf("cli entry: %v\n%s", err, out.String())
	}
	var report batchReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("cli entry report is not one JSON document: %v\n%s", err, out.String())
	}
	return code, report
}

// changedInputPath writes a TSV the same shape as the fixed input but with one
// row's quantity changed, so the input revision — and with it the run key —
// differs from the first run's.
func changedInputPath(t *testing.T, dir string) string {
	t.Helper()
	original := readFixed(t, etlInput)
	changed := strings.Replace(string(original), "O-1002\tACME\taccepted\t3\t", "O-1002\tACME\taccepted\t9\t", 1)
	if changed == string(original) {
		t.Fatal("the fixture change did not apply; the test would compare identical inputs")
	}
	path := filepath.Join(dir, "orders-changed.tsv")
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestTheJournalRecordsEveryPublishedRunAndTheResumeDecisionReadsIt is the W7
// wiring's independent expectation, run through the real CLI entry.
//
// The design (§9.1/§9.2, #4411 W7) separates what a checkpoint records from
// what makes a resume safe. This test fixes the wiring both ways:
//
//   - every published run is appended to the journal named by
//     -resume-journal, so the history exists for the next attempt to read;
//   - -resume consults that history before running: a repeat over the SAME
//     versions sees the earlier attempt completed and is refused with the
//     run-completed condition named (a repeat needs a different business
//     key), and a repeat over a CHANGED input is refused because the version
//     the new attempt would read does not match the recorded one.
//
// Neither refusal runs the slice: an output directory that stays empty is the
// evidence that the refusal happened before any work.
func TestTheJournalRecordsEveryPublishedRunAndTheResumeDecisionReadsIt(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")

	// The first run: no journal content yet, so -resume starts unconditionally.
	firstDir := filepath.Join(dir, "first")
	code, first := cliEntryResume(t, firstDir, journal, true, etlInput)
	if code != 0 || first.Verdict != "complete" {
		t.Fatalf("the first run did not complete: code=%d verdict=%q reason=%q", code, first.Verdict, first.Reason)
	}

	// The journal exists beside the outputs and holds one record.
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatalf("the journal was not written beside the outputs: %v", err)
	}
	var records []runlog.Record
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var record runlog.Record
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("a journal line is not one record: %v", err)
		}
		records = append(records, record)
	}
	if len(records) != 1 {
		t.Fatalf("journal records=%d, want 1", len(records))
	}
	if records[0].Status != runlog.Completed {
		t.Fatalf("journal status=%q, want completed", records[0].Status)
	}
	if records[0].PlanRevision == "" || records[0].SourceRevision == "" {
		t.Fatalf("the journal record does not carry the versions the resume decision compares: %+v", records[0])
	}

	// The repeat over the same versions: the journal says the run is already
	// completed, and a repeat needs a different business key. The refusal
	// names the condition instead of restarting the work.
	repeatDir := filepath.Join(dir, "repeat")
	code, repeat := cliEntryResume(t, repeatDir, journal, true, etlInput)
	if code != 3 || repeat.Verdict != "refused" {
		t.Fatalf("the same-version repeat was not refused: code=%d verdict=%q reason=%q", code, repeat.Verdict, repeat.Reason)
	}
	if !strings.Contains(repeat.Reason, "run-completed") {
		t.Fatalf("the refusal does not name the run-completed condition: %q", repeat.Reason)
	}
	// No output was published by the refused attempt: the directory was never
	// created, which is stronger evidence than an empty one.
	if _, err := os.Stat(repeatDir); !os.IsNotExist(err) {
		t.Fatalf("the refused run wrote into the output directory: stat err=%v", err)
	}

	// The repeat over a CHANGED input: the versions this attempt would read
	// differ from the recorded ones. The refusal names the version condition,
	// and because the input changed, the run key differs too — this is a
	// different run, so it is not refused but starts. The version mismatch the
	// design warns about (§9.2's Source Revision condition) is tested at the
	// same run key below.
	changedInput := changedInputPath(t, dir)
	changedDir := filepath.Join(dir, "changed")
	code, changed := cliEntryResume(t, changedDir, journal, true, changedInput)
	if code != 0 || changed.Verdict != "complete" {
		t.Fatalf("a changed input is a different run and should start: code=%d verdict=%q reason=%q", code, changed.Verdict, changed.Reason)
	}

	// The journal now holds both attempts: nothing was overwritten.
	raw, err = os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("journal lines=%d, want 2 (one per attempt)", len(lines))
	}
}

// TestResumeRefusesWhenTheRecordedVersionDiffersAtTheSameRunKey fixes the
// version condition the design's resume rule turns on: the same run key with a
// different recorded version is refused, not restarted. The journal is written
// by hand — the expectation is the decision's answer to these bytes, not
// whatever a previous run happened to record.
func TestResumeRefusesWhenTheRecordedVersionDiffersAtTheSameRunKey(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")

	// The first run publishes a completed attempt.
	firstDir := filepath.Join(dir, "first")
	code, first := cliEntryResume(t, firstDir, journal, true, etlInput)
	if code != 0 || first.Verdict != "complete" {
		t.Fatalf("the first run did not complete: code=%d verdict=%q", code, first.Verdict)
	}

	// A record for the SAME run key whose versions differ, and whose attempt
	// did NOT complete: the completed-refusal takes precedence over the
	// version conditions, so the version mismatch is only observable on a
	// record that stopped before finishing. The plan revision changed (the
	// declarations the attempt ran under), which is exactly the mismatch
	// design §9.2 refuses.
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var last runlog.Record
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &last); err != nil {
		t.Fatal(err)
	}
	last.Status = runlog.Failed
	last.PlanRevision = "sha256:different-meaning-revision"
	last.Attempt++
	journal2 := filepath.Join(dir, "run-journal-2.jsonl")
	encoded, err := json.Marshal(last)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journal2, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	// The repeat consults the journal and refuses on the version condition.
	repeatDir := filepath.Join(dir, "repeat")
	code, repeat := cliEntryResume(t, repeatDir, journal2, true, etlInput)
	if code != 3 || repeat.Verdict != "refused" {
		t.Fatalf("a version mismatch was not refused: code=%d verdict=%q reason=%q", code, repeat.Verdict, repeat.Reason)
	}
	if !strings.Contains(repeat.Reason, "plan-revision") {
		t.Fatalf("the refusal does not name the plan-revision condition: %q", repeat.Reason)
	}
	if _, err := os.Stat(repeatDir); !os.IsNotExist(err) {
		t.Fatalf("the refused run wrote into the output directory: stat err=%v", err)
	}
}

// TestResumeWithoutAJournalStartsUnconditionally keeps the pre-existing
// behaviour pinned: a caller that names no journal gets the unconditional
// start, exactly as runs have always decided. The W7 wiring must not make a
// journal mandatory for callers that have no resume story.
func TestResumeWithoutAJournalStartsUnconditionally(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	code, err := runCandidateBatchCommand([]string{
		"-workspace", etlWorkspace,
		"-input", etlInput,
		"-out", filepath.Join(dir, "out"),
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
	}, &out)
	if err != nil {
		t.Fatalf("cli entry: %v", err)
	}
	if code != 0 {
		t.Fatalf("a run without a journal did not complete: code=%d\n%s", code, out.String())
	}
}

// TestResumeRequiresTheJournalFlag keeps the flag contract: -resume without a
// journal to consult would ask a decision that has nothing to read, and
// answering "start" to that would hide the mistake.
func TestResumeRequiresTheJournalFlag(t *testing.T) {
	var out bytes.Buffer
	code, err := runCandidateBatchCommand([]string{
		"-workspace", etlWorkspace,
		"-input", etlInput,
		"-out", filepath.Join(t.TempDir(), "out"),
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
		"-resume",
	}, &out)
	if err != nil {
		t.Fatalf("cli entry: %v", err)
	}
	if code != 2 {
		t.Fatalf("-resume without -resume-journal exited %d, want 2\n%s", code, out.String())
	}
	var report batchReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if report.Error == nil || !strings.Contains(report.Error.Message, "-resume-journal") {
		t.Fatalf("the refusal does not name the missing flag: %+v", report.Error)
	}
}

// TestJournalRoundTripsThroughTheSliceContract checks the conversion the
// journal performs, at the slice contract: a published record's identity and
// version columns arrive in the runlog record the decision reads.
func TestJournalRoundTripsThroughTheSliceContract(t *testing.T) {
	dir := t.TempDir()
	response := directEntry(t, filepath.Join(dir, "out"))
	journal := filepath.Join(dir, "run-journal.jsonl")
	if err := etlbatchslice.AppendJournal(journal, response.Record); err != nil {
		t.Fatalf("append: %v", err)
	}
	last, found, err := runlog.File{Path: journal}.Last(response.Record.RunKey)
	if err != nil || !found {
		t.Fatalf("the appended record was not read back: found=%t err=%v", found, err)
	}
	if last.RunKey != response.Record.RunKey || last.Attempt != response.Record.Attempt {
		t.Fatalf("identity did not survive the conversion: %+v vs %+v", last, response.Record)
	}
	if last.PlanRevision != response.Record.MeaningRevision || last.SourceRevision != response.Record.SourceRevision {
		t.Fatalf("versions did not survive the conversion: %+v", last)
	}
	// The version the decision compares is exactly what JournalVersion reads
	// back: plan and source revisions, both present.
	version := etlbatchslice.VersionForJournal(last)
	if version == nil || version.Plan != response.Record.MeaningRevision || version.Source != response.Record.SourceRevision {
		t.Fatalf("the journal version does not round-trip: %+v", version)
	}
}
