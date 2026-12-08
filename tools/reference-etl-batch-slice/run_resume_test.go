package etlbatchslice_test

// The refused-resume run path over a real journal file (#4411 W7, design §9.2
// and §9.4). The decision tests beside them fix the pure answer; this one
// fixes what a caller's run actually does with a refusal: nothing is
// published, nothing is journaled, and the refusal names the condition.
//
// A resume of a recorded attempt stays refused at this slice's entries until
// fencing is provable (design §9.2; shared-host fencing is #4194 W8) — the
// cmd/tei test TestAResumeOfAJournaledPartialRunIsRefusedUntilFencingIsProven
// pins the same boundary through the CLI entry, and the direct-Go entry's
// tests pin the completed-run refusal through the real binary.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// runWithJournal invokes the slice with the declared conversion table and the
// example's declared business period, the caller's read options, and the
// journal the resume decision reads and this run appends to.
func runWithJournal(t *testing.T, resume bool, journal, outDir string, input []byte, opts etlbatchslice.ReadOptions) etlbatchslice.Response {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	response, err := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:     workspaceRoot,
		Input:         input,
		Rates:         fixedRates(t),
		RateOptions:   etlbatchslice.DefaultRateOptions(),
		OutDir:        outDir,
		ReadOptions:   opts,
		Resume:        resume,
		ResumeJournal: journal,
	}, sampleIdentity())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return response
}

// A run journaled as still running (the first attempt was partial) is not
// resumed by a caller that cannot prove the recorded attempt's fencing. The
// refusal happens before any work: the second attempt publishes nothing,
// journals nothing, and the published output of the first attempt is
// untouched.
func TestARunResumedWithoutFencingProofIsRefusedAndPublishesNothing(t *testing.T) {
	dir := t.TempDir()
	journal := etlbatchslice.JournalPath(dir)
	input := fixedInput(t)

	// The first attempt is partial: a read cut mid-input publishes no summary,
	// and the journal records it as still running.
	first := runWithJournal(t, true, journal, filepath.Join(dir, "out1"), input, etlbatchslice.ReadOptions{TruncateAtRow: 3})
	if first.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("first attempt: verdict=%s, want partial", first.Record.Verdict)
	}
	if first.Record.Attempt != 1 || first.Record.FenceEpoch != 1 {
		t.Fatalf("first attempt=%d/%d, want 1/1", first.Record.Attempt, first.Record.FenceEpoch)
	}

	// The second attempt asks to resume the same versions. This caller does
	// not name an attempt or fence, so it cannot prove the recorded attempt
	// is stale: the decision refuses naming attempt-fence before anything
	// runs.
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:     workspaceRoot,
		Input:         input,
		Rates:         fixedRates(t),
		RateOptions:   etlbatchslice.DefaultRateOptions(),
		OutDir:        filepath.Join(dir, "out2"),
		ReadOptions:   etlbatchslice.ReadOptions{TruncateAtRow: 3},
		Resume:        true,
		ResumeJournal: journal,
	}, sampleIdentity())
	if err == nil {
		t.Fatal("a resume without fencing proof was granted")
	}
	if !strings.Contains(err.Error(), etlbatchslice.ConditionAttemptFence) {
		t.Fatalf("the refusal does not name the attempt-fence condition: %v", err)
	}
	// No output was published by the refused attempt.
	if _, statErr := os.Stat(filepath.Join(dir, "out2")); !os.IsNotExist(statErr) {
		t.Fatalf("the refused run wrote into the output directory: %v", statErr)
	}
	// The journal still holds only the original attempt: the refusal did not
	// write one.
	records, err := (runlog.File{Path: journal}).Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("journal records=%d, want 1 (the refusal journals nothing)", len(records))
	}
	if records[0].Attempt != 1 || records[0].Status != runlog.Running {
		t.Fatalf("the first record changed: attempt=%d status=%q", records[0].Attempt, records[0].Status)
	}
}

// A completed run is refused rather than resumed, and the refused attempt
// publishes nothing and journals nothing. The direct-Go entry fixes the same
// refusal through the real binary; this pins the Run path the entry calls.
func TestARefusedResumePublishesAndJournalsNothing(t *testing.T) {
	dir := t.TempDir()
	journal := etlbatchslice.JournalPath(dir)
	input := fixedInput(t)

	complete := runWithJournal(t, true, journal, filepath.Join(dir, "out"), input, etlbatchslice.ReadOptions{})
	if !complete.Complete() {
		t.Fatalf("verdict=%s, want complete", complete.Record.Verdict)
	}
	summaryPath := filepath.Join(dir, "out", "order-summary.tsv")
	before, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:     workspaceRoot,
		Input:         input,
		Rates:         fixedRates(t),
		RateOptions:   etlbatchslice.DefaultRateOptions(),
		OutDir:        filepath.Join(dir, "out2"),
		Resume:        true,
		ResumeJournal: journal,
	}, sampleIdentity())
	if err == nil {
		t.Fatal("a completed run was resumed instead of refused")
	}
	after, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("the refused attempt changed the published summary")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out2")); !os.IsNotExist(statErr) {
		t.Fatalf("the refused run wrote into the output directory: %v", statErr)
	}
	records, err := (runlog.File{Path: journal}).Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("journal records=%d, want 1 (the refusal journals nothing)", len(records))
	}
}
