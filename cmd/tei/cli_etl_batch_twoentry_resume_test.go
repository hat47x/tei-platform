package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// TestTheTwoEntriesShareOneJournalHistory extends the §12.3 correspondence to
// the resume decision (#4411 W7): the journal is per-run-key history, not
// per-entry history. Whatever entry completed a run, the other entry's
// -resume consults the same record and returns the same refusal —
// `run-completed`, verdict refused, exit 3, and nothing written to the output
// directory. Either direction is pinned: direct completes then CLI refuses,
// and CLI completes then direct refuses.
func TestTheTwoEntriesShareOneJournalHistory(t *testing.T) {
	// Direction 1: the direct entry completes and journals; the CLI entry's
	// -resume consults the same record and refuses.
	dir1 := t.TempDir()
	journal1 := filepath.Join(dir1, "run-journal.jsonl")

	direct := directEntry(t, filepath.Join(dir1, "out-direct"))
	if direct.Record.Verdict != etlbatchslice.VComplete {
		t.Fatalf("the direct entry did not complete: %s %q", direct.Record.Verdict, direct.Record.Reason)
	}
	if err := etlbatchslice.AppendJournal(journal1, direct.Record); err != nil {
		t.Fatal(err)
	}

	cliDir1 := filepath.Join(dir1, "out-cli")
	var cliOut strings.Builder
	code, err := runCandidateBatchCommand([]string{
		"-workspace", etlWorkspace,
		"-input", etlInput,
		"-out", cliDir1,
		"-expected", etlExpected,
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
		"-resume", "-resume-journal", journal1,
	}, &cliOut)
	if code != 3 || err != nil {
		t.Fatalf("the cli entry's resume was not a refusal: exit=%d err=%v", code, err)
	}
	if !strings.Contains(cliOut.String(), "run-completed") {
		t.Fatalf("the cli refusal does not name run-completed:\n%s", cliOut.String())
	}
	if _, statErr := os.Stat(cliDir1); !os.IsNotExist(statErr) {
		t.Fatalf("the refused cli run wrote into the output directory: %v", statErr)
	}

	// Direction 2: the CLI entry completes and journals; the direct entry's
	// resume consults the same record and refuses with the same condition.
	dir2 := t.TempDir()
	journal2 := filepath.Join(dir2, "run-journal.jsonl")
	cliDir2 := filepath.Join(dir2, "out-cli")
	var cliOut2 strings.Builder
	code2, err2 := runCandidateBatchCommand([]string{
		"-workspace", etlWorkspace,
		"-input", etlInput,
		"-out", cliDir2,
		"-expected", etlExpected,
		"-rates", etlRates,
		"-rate-fiscal-year", "2026",
		"-rate-month", "4",
		"-rate-base-currency", "JPY",
		"-resume", "-resume-journal", journal2,
	}, &cliOut2)
	if code2 != 0 || err2 != nil {
		t.Fatalf("the cli entry's first run did not complete: exit=%d err=%v", code2, err2)
	}

	directDir2 := filepath.Join(dir2, "out-direct")
	_, directErr := etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace:     etlWorkspace,
		Input:         readFixed(t, etlInput),
		InputPath:     etlInput,
		Rates:         readFixed(t, etlRates),
		RateOptions:   etlbatchslice.DefaultRateOptions(),
		OutDir:        directDir2,
		Resume:        true,
		ResumeJournal: journal2,
	}, ReadBuildIdentity())
	if directErr == nil {
		t.Fatal("the direct entry's resume was not refused")
	}
	if !strings.Contains(directErr.Error(), "run-completed") {
		t.Fatalf("the direct refusal does not name run-completed: %q", directErr.Error())
	}
	if _, statErr := os.Stat(directDir2); !os.IsNotExist(statErr) {
		t.Fatalf("the refused direct run wrote into the output directory: %v", statErr)
	}

	// The two refusals name the same condition: the decision is the run's, not
	// the entry's.
	if !strings.Contains(cliOut.String(), "run-completed") || !strings.Contains(directErr.Error(), "run-completed") {
		t.Fatal("the two entries did not refuse with the same condition")
	}
}
