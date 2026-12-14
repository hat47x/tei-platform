package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
)

// buildSliceBinary compiles this command and returns the binary's path. The
// resume wiring is a flag surface of the real executable, so the tests run the
// real binary rather than calling functions in-process: what is verified is
// what a caller can actually reach.
func buildSliceBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "tei-etl-batch-slice.exe")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build the slice binary: %v\n%s", err, out)
	}
	return bin
}

// fixturePaths returns the fixed example workspace, input, rates and expected
// files the other tests use. The repo layout puts the input one level above the
// workspace directory, so both are returned.
func fixturePaths(t *testing.T) (workspace, input, rates, expected string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "examples", "etl-first-slice"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(root, "workspace"),
		filepath.Join(root, "input", "orders.tsv"),
		filepath.Join(root, "input", "rates.tsv"),
		filepath.Join(root, "expected", "order-summary.tsv"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("the fixture is missing: %s", p)
		}
	}
	return filepath.Join(root, "workspace"),
		filepath.Join(root, "input", "orders.tsv"),
		filepath.Join(root, "input", "rates.tsv"),
		filepath.Join(root, "expected", "order-summary.tsv")
}

func runSlice(t *testing.T, bin string, args ...string) (int, Report) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	raw, _ := cmd.Output()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	var report Report
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &report); err != nil {
		t.Fatalf("decode the report (exit %d): %v\n%s", code, err, raw)
	}
	return code, report
}

// TestTheDirectGoEntryRefusesACompletedRunThroughTheJournal fixes the same
// resume decision the CLI entry already fixes (#4411 W7): a run that completed
// and was journaled is refused by its run key when the same versions are
// resumed, the refusal names run-completed, and the output directory of the
// refused attempt is never created.
func TestTheDirectGoEntryRefusesACompletedRunThroughTheJournal(t *testing.T) {
	bin := buildSliceBinary(t)
	workspace, input, rates, expected := fixturePaths(t)
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")

	base := []string{
		"-workspace", workspace,
		"-input", input,
		"-expected", expected,
		"-rates", rates,
		"-rate-base-currency", "JPY",
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-resume", "-resume-journal", journal,
	}

	code1, report1 := runSlice(t, bin, append(append([]string{}, base...), "-out", filepath.Join(dir, "out1"))...)
	if code1 != 0 || report1.Verdict != "complete" {
		t.Fatalf("the first run did not complete: exit=%d verdict=%q reason=%q", code1, report1.Verdict, report1.Reason)
	}
	if !report1.MatchesExpected || report1.OutputDigest == "" {
		t.Fatalf("the completed run does not match the independent expected: %+v", report1)
	}

	code2, report2 := runSlice(t, bin, append(append([]string{}, base...), "-out", filepath.Join(dir, "out2"))...)
	if code2 != 3 || report2.Verdict != "refused" {
		t.Fatalf("the same-version resume was not refused: exit=%d verdict=%q reason=%q", code2, report2.Verdict, report2.Reason)
	}
	if !strings.Contains(report2.Reason, "run-completed") {
		t.Fatalf("the refusal does not name run-completed: %q", report2.Reason)
	}
	if _, err := os.Stat(filepath.Join(dir, "out2")); !os.IsNotExist(err) {
		t.Fatalf("the refused run wrote into the output directory: %v", err)
	}
	lines, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(strings.Split(strings.TrimSpace(string(lines)), "\n")); got != 1 {
		t.Fatalf("journal lines=%d, want 1 (the refusal does not journal anything)", got)
	}
}

// TestTheDirectGoEntryRequiresTheJournalFlag fixes the argument rejection:
// -resume without -resume-journal is an invalid argument naming the missing
// flag, not a silent unconditional start.
func TestTheDirectGoEntryRequiresTheJournalFlag(t *testing.T) {
	bin := buildSliceBinary(t)
	workspace, input, rates, _ := fixturePaths(t)
	dir := t.TempDir()
	out, err := exec.Command(bin,
		"-workspace", workspace, "-input", input, "-rates", rates,
		"-out", filepath.Join(dir, "out"), "-resume",
	).CombinedOutput()
	if err == nil {
		t.Fatalf("-resume without -resume-journal was accepted:\n%s", out)
	}
	if !strings.Contains(string(out), "-resume-journal") {
		t.Fatalf("the rejection does not name -resume-journal:\n%s", out)
	}
	if !strings.Contains(string(out), "there is no history to consult") {
		t.Fatalf("the rejection does not say why the journal is required:\n%s", out)
	}
}

// TestTheDirectGoEntryStartsUnconditionallyWithoutResume fixes the default:
// without -resume the entry runs as before, journaling nothing, so existing
// callers are not broken by the new flags.
func TestTheDirectGoEntryStartsUnconditionallyWithoutResume(t *testing.T) {
	bin := buildSliceBinary(t)
	workspace, input, rates, expected := fixturePaths(t)
	dir := t.TempDir()
	code, report := runSlice(t, bin,
		"-workspace", workspace, "-input", input, "-expected", expected,
		"-rates", rates, "-rate-base-currency", "JPY",
		"-rate-fiscal-year", "2026", "-rate-month", "4",
		"-out", filepath.Join(dir, "out"),
	)
	if code != 0 || report.Verdict != "complete" {
		t.Fatalf("the unconditional run did not complete: exit=%d verdict=%q", code, report.Verdict)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "run-journal.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("a run without -resume-journal wrote a journal: %v", err)
	}
}

// TestTheDirectGoEntryJournalRoundTripsThroughTheContract fixes that the
// journal the direct-Go entry writes is the same runlog.File the decision
// reads: one record whose versions and identity survive the round trip.
func TestTheDirectGoEntryJournalRoundTripsThroughTheContract(t *testing.T) {
	bin := buildSliceBinary(t)
	workspace, input, rates, expected := fixturePaths(t)
	dir := t.TempDir()
	journal := filepath.Join(dir, "run-journal.jsonl")
	code, _ := runSlice(t, bin,
		"-workspace", workspace, "-input", input, "-expected", expected,
		"-rates", rates, "-rate-base-currency", "JPY",
		"-rate-fiscal-year", "2026", "-rate-month", "4",
		"-out", filepath.Join(dir, "out"),
		"-resume", "-resume-journal", journal,
	)
	if code != 0 {
		t.Fatalf("the run did not complete: exit=%d", code)
	}
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var record runlog.Record
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &record); err != nil {
		t.Fatal(err)
	}
	if record.Status != runlog.Completed {
		t.Fatalf("journal status=%q, want completed", record.Status)
	}
	if record.PlanRevision == "" || record.SourceRevision == "" {
		t.Fatalf("the journal record does not carry the versions: %+v", record)
	}
	if record.RunKey == "" || record.Attempt == 0 {
		t.Fatalf("the journal record does not carry the identity: %+v", record)
	}
}
