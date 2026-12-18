package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// mapReduceExampleDir names the generic map/reduce example. The example is
// deliberately non-business: it exercises the same DAG + bounded parallelism +
// resume + output-evidence machinery on deterministic numeric shards.
func mapReduceExampleDir(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("examples", "map-reduce"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"job.json", "mapreduce.go"} {
		if _, err := os.Stat(filepath.Join(path, required)); err != nil {
			t.Fatalf("the map/reduce example is not where the test expects it: %v", err)
		}
	}
	return path
}

// expectedMapReduceTotal is the handwritten expected value for the example.
// It is computed here, independently from mapreduce.go.
func expectedMapReduceTotal(shards int, terms int64) string {
	var total int64
	for seed := 0; seed < shards; seed++ {
		for k := int64(1); k <= terms; k++ {
			total += int64(seed)*1009 + k*17 + k%7
		}
	}
	return fmt.Sprintf("total=%d\nshards=%d\nterms=%d\n", total, shards, int64(shards)*terms)
}

func TestMapReduceExampleRunsAGenericWorkloadWithBoundedParallelism(t *testing.T) {
	dir := mapReduceExampleDir(t)
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	report, err := Run(context.Background(), Options{
		SpecPath:    filepath.Join(dir, "job.json"),
		BaseDir:     dir,
		JournalPath: journalPath,
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	})
	if err != nil {
		t.Fatalf("run the generic map/reduce example: %v", err)
	}
	if report.Verdict != VerdictComplete || report.Execution.Mode != "bounded-parallel" || report.Execution.MaxParallel != 4 {
		t.Fatalf("verdict=%s execution=%+v error=%s", report.Verdict, report.Execution, report.Error)
	}
	if len(report.Steps) != 13 {
		t.Fatalf("steps=%d; want 12 shards and one reduce", len(report.Steps))
	}
	for _, step := range report.Steps {
		if step.Status != StepSucceeded {
			t.Fatalf("step %s status=%s detail=%s", step.ID, step.Status, step.Detail)
		}
	}
	artifactDir := artifactDirOf(report.RunDir)
	shardDir := filepath.Join(artifactDir, "chunks")
	entries, err := os.ReadDir(shardDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("shard files=%d; want 12", len(entries))
	}
	observed := readTotal(t, filepath.Join(artifactDir, "total.txt"))
	if observed != expectedMapReduceTotal(12, 1000) {
		t.Fatalf("reduce total=%q; want the independent expected value", observed)
	}
}

func readTotal(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read reduce total %s: %v", path, err)
	}
	return string(body)
}

// TestMapReduceResumeCarriesAnAppliedShardAfterAPartialFailure keeps the
// non-business workload but simulates the hard case: a shard wrote its output
// and then failed, so its effect is unknown. Recovery must use the actual
// dispatch attempt and the observed output, not treat a missing success receipt
// as "not applied". The example writes to the run-scoped artifact directory, so
// the resumed attempt's reduce step can read the carried shard outputs.
func TestMapReduceResumeCarriesAnAppliedShardAfterAPartialFailure(t *testing.T) {
	dir := mapReduceExampleDir(t)
	raw, err := os.ReadFile(filepath.Join(dir, "job.json"))
	if err != nil {
		t.Fatal(err)
	}
	var definition map[string]any
	if err := json.Unmarshal(raw, &definition); err != nil {
		t.Fatal(err)
	}
	steps, ok := definition["steps"].([]any)
	if !ok {
		t.Fatal("the example has no steps")
	}
	injected := false
	for _, entry := range steps {
		step, ok := entry.(map[string]any)
		if !ok || step["id"] != "chunk-07" {
			continue
		}
		step["env"] = map[string]any{"MAPREDUCE_FAIL_AFTER_WRITE": "1"}
		injected = true
	}
	if !injected {
		t.Fatal("the example does not declare chunk-07")
	}
	broken, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(t.TempDir(), "broken-map-reduce.json")
	if err := os.WriteFile(specPath, broken, 0o644); err != nil {
		t.Fatal(err)
	}

	options := Options{
		SpecPath:    specPath,
		BaseDir:     dir,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	first, runErr := Run(context.Background(), options)
	if runErr != nil {
		t.Fatalf("first attempt: %v", runErr)
	}
	if first.Verdict != VerdictFailed {
		t.Fatalf("first attempt verdict=%s; want failed because chunk-07's effect is unknown", first.Verdict)
	}
	shard, ok := findStepRecord(first, "chunk-07")
	if !ok {
		t.Fatal("chunk-07 is missing from the first report")
	}
	if shard.Status != StepUnknown || len(shard.Outputs) != 1 || shard.Outputs[0].Error != "" {
		t.Fatalf("chunk-07 did not leave observable output evidence: %+v", shard)
	}

	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"chunk-07": "applied"}
	second, runErr := Run(context.Background(), resumed)
	if runErr != nil {
		t.Fatalf("resume: %v", runErr)
	}
	if second.Verdict != VerdictComplete || second.Attempt != 2 {
		t.Fatalf("resume verdict=%s attempt=%d error=%s", second.Verdict, second.Attempt, second.Error)
	}
	carried, ok := findStepRecord(second, "chunk-07")
	if !ok || carried.Detail != "resolved-applied" {
		t.Fatalf("chunk-07 was not carried as resolved-applied: %+v", carried)
	}
	artifactDir := artifactDirOf(second.RunDir)
	if observed := readTotal(t, filepath.Join(artifactDir, "total.txt")); observed != expectedMapReduceTotal(12, 1000) {
		t.Fatalf("resumed reduce total=%q; want the independent expected value", observed)
	}
	entries, err := os.ReadDir(filepath.Join(artifactDir, "chunks"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("artifact shard files after resume=%d; want 12 shared across attempts", len(entries))
	}
}

func findStepRecord(report RunReport, id string) (StepRecord, bool) {
	for _, step := range report.Steps {
		if step.ID == id {
			return step, true
		}
	}
	return StepRecord{}, false
}
