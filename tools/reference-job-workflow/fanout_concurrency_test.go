package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fanoutBarrierItem struct {
	Start string `json:"start"`
	Wait  string `json:"wait"`
}

// TestJobflowFanoutBarrierHelper writes its start marker, waits for the sibling
// start marker, then writes its end marker. A serialized chunk would starve the
// first item until the barrier timeout.
func TestJobflowFanoutBarrierHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_FANOUT_BARRIER_HELPER") != "1" {
		t.Skip("helper process")
	}
	var item fanoutBarrierItem
	if err := json.Unmarshal([]byte(os.Getenv("JOBFLOW_ITEM_JSON")), &item); err != nil {
		fmt.Fprintln(os.Stderr, "decode the item: ", err)
		os.Exit(2)
	}
	write := func(path, value string) {
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	write(item.Start, "started")
	deadline := time.Now().Add(8 * time.Second)
	for {
		if _, err := os.Stat(item.Wait); err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "the sibling item did not start; item chunks are not concurrent")
			os.Exit(2)
		}
		time.Sleep(10 * time.Millisecond)
	}
	write(item.Start+".end", "finished")
	os.Exit(0)
}

// TestFanoutItemChunksRunConcurrently pins that items inside one chunk really
// run at the same time, not one after another: each pair waits for its sibling
// to start before doing its work.
func TestFanoutItemChunksRunConcurrently(t *testing.T) {
	directory := t.TempDir()
	markerDir := filepath.Join(directory, "markers")
	if err := os.MkdirAll(markerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	startFor := func(index int) string { return filepath.Join(markerDir, fmt.Sprintf("item-%d.start", index)) }
	items := []map[string]any{
		{"start": startFor(0), "wait": startFor(1)},
		{"start": startFor(1), "wait": startFor(0)},
		{"start": startFor(2), "wait": startFor(3)},
		{"start": startFor(3), "wait": startFor(2)},
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	itemsPath := filepath.Join(directory, "items.json")
	if err := os.WriteFile(itemsPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"fanout-concurrency","revision":"1","runKey":{"source":"fixed","value":"fanout-concurrency-one"},"steps":[{"id":"items","kind":%q,"program":%q,"args":["-test.run=TestJobflowFanoutBarrierHelper"],"itemsFile":%q,"itemsParallel":2,"env":{"JOBFLOW_FANOUT_BARRIER_HELPER":"1"}}]}`,
		SchemaVersion, KindFanout, os.Args[0], itemsPath)
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	})
	if err != nil {
		t.Fatalf("fanout concurrency run: %v", err)
	}
	if report.Verdict != VerdictComplete || len(report.Steps) != 1 || report.Steps[0].Status != StepSucceeded {
		t.Fatalf("verdict=%s steps=%+v; a serialized item chunk would have hit the barrier timeout", report.Verdict, report.Steps)
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	if !strings.Contains(joined, "items-succeeded:4") || !strings.Contains(joined, "items-parallel:2") {
		t.Fatalf("diagnostics=%s", joined)
	}
	aggregatePath := filepath.Join(report.RunDir, "steps", "items", "items.json")
	raw, err := os.ReadFile(aggregatePath)
	if err != nil {
		t.Fatal(err)
	}
	var aggregate FanoutItemsReport
	if err := json.Unmarshal(raw, &aggregate); err != nil {
		t.Fatal(err)
	}
	if len(aggregate.Items) != 4 {
		t.Fatalf("aggregate items=%d", len(aggregate.Items))
	}
	// Within one chunk the two item intervals must overlap. Across chunks the
	// later chunk must start after the earlier chunk finished.
	for pair := 0; pair < len(aggregate.Items); pair += 2 {
		first, second := aggregate.Items[pair], aggregate.Items[pair+1]
		latestStart := first.StartedAt
		if second.StartedAt.After(latestStart) {
			latestStart = second.StartedAt
		}
		earliestFinish := first.FinishedAt
		if second.FinishedAt.Before(earliestFinish) {
			earliestFinish = second.FinishedAt
		}
		if latestStart.After(earliestFinish) {
			t.Fatalf("items %d and %d did not overlap: %+v / %+v", pair, pair+1, first, second)
		}
	}
	if !aggregate.Items[2].StartedAt.After(aggregate.Items[1].FinishedAt) {
		t.Fatalf("the second chunk started before the first chunk finished: %+v / %+v", aggregate.Items[1], aggregate.Items[2])
	}
}
