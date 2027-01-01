package jobflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResumeBlocksOnlyTheActiveBoundedChunk(t *testing.T) {
	directory := t.TempDir()
	markerDir := filepath.Join(directory, "starts")
	steps := fmt.Sprintf(`{"id":"a","kind":"command","program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":"0s","JOBFLOW_PARALLEL_EXIT":"0"}},`, os.Args[0], filepath.Join(markerDir, "a")) +
		fmt.Sprintf(`{"id":"b","kind":"command","program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":"0s","JOBFLOW_PARALLEL_EXIT":"0"}},`, os.Args[0], filepath.Join(markerDir, "b")) +
		fmt.Sprintf(`{"id":"c","kind":"command","program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":"0s","JOBFLOW_PARALLEL_EXIT":"0"}}`, os.Args[0], filepath.Join(markerDir, "c"))
	dir := t.TempDir()
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"parallel-resume","revision":"1","runKey":{"source":"fixed","value":"one"},"limits":{"maxParallel":2},"steps":[%s]}`, SchemaVersion, steps)
	specPath := writeSpec(t, dir, "spec.json", body)
	spec, _, err := LoadSpec(specPath)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := spec.Digest()
	if err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(dir, "journal.jsonl")
	prior := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "one", SpecID: spec.ID, SpecRevision: spec.Revision, SpecDigest: digest, Attempt: 1, StartedAt: time.Now(), Verdict: VerdictRunning,
		Steps: []StepRecord{{ID: "a", Kind: KindCommand, Status: StepSucceeded, EffectState: "not-applicable"}, {ID: "b", Kind: KindCommand, Status: StepRunning, EffectState: "unknown"}, {ID: "c", Kind: KindCommand, Status: StepNotReached}}}
	if err := OpenJournal(journalPath).Append(prior); err != nil {
		t.Fatal(err)
	}
	_, err = Run(context.Background(), Options{SpecPath: specPath, BaseDir: dir, JournalPath: journalPath, Resume: true})
	if err == nil || !strings.Contains(err.Error(), "ended without saying whether the effect was applied") {
		t.Fatalf("resume did not block unresolved active chunk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(markerDir, "c")); !os.IsNotExist(err) {
		t.Fatalf("later chunk ran despite unresolved active chunk: %v", err)
	}
}
