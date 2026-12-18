package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runFanoutForVerify(t *testing.T) (Options, RunReport) {
	t.Helper()
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	writeFanoutItems(t, itemsPath, []string{"p1", "p2", "p3"})
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 2, "")
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	report, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("fanout run: %v", err)
	}
	if report.Verdict != VerdictComplete {
		t.Fatalf("setup fanout verdict=%s", report.Verdict)
	}
	return options, report
}

func fanoutAggregate(t *testing.T, report RunReport) (string, FanoutItemsReport) {
	t.Helper()
	aggregatePath := filepath.Join(report.RunDir, "steps", "items", "items.json")
	raw, err := os.ReadFile(aggregatePath)
	if err != nil {
		t.Fatal(err)
	}
	var aggregate FanoutItemsReport
	if err := json.Unmarshal(raw, &aggregate); err != nil {
		t.Fatal(err)
	}
	return aggregatePath, aggregate
}

// TestVerifyDetectsChangedFanoutItemStream pins that verify re-observes each
// item's stdout/stderr, not only the aggregate file's digest. The aggregate
// names those digests, so a changed item stream is a real inconsistency.
func TestVerifyDetectsChangedFanoutItemStream(t *testing.T) {
	options, report := runFanoutForVerify(t)
	_, aggregate := fanoutAggregate(t, report)
	if len(aggregate.Items) != 3 || aggregate.Items[0].Stdout.Path == "" {
		t.Fatalf("aggregate items=%+v", aggregate.Items)
	}
	// The aggregate lists the items it observed; their Index is the spec's item
	// number, which the verify problem names. Under parallel fanout the first
	// listed item is not necessarily item 0, so the assertion follows the item
	// whose stream the test actually changed.
	target := aggregate.Items[0]
	if err := os.WriteFile(target.Stdout.Path, []byte("changed stdout\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(VerifyOptions{SpecPath: options.SpecPath, JournalPath: options.JournalPath, RunKey: "fanout-one", BaseDir: options.BaseDir})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if verified.OK {
		t.Fatalf("verify reported ok after an item stream changed: %+v", verified.Checks)
	}
	joined := strings.Join(verified.Problems, " ")
	if want := fmt.Sprintf("fanout item %d stdout changed", target.Index); !strings.Contains(joined, want) {
		t.Fatalf("verify did not name the changed item stream (%q): %v", want, verified.Problems)
	}
	checkOK := false
	checkFound := false
	for _, check := range verified.Checks {
		if check.Name == "fanout-items:items" {
			checkFound = true
			checkOK = check.OK
		}
	}
	if !checkFound || checkOK {
		t.Fatalf("fanout-items check=%+v found=%t", verified.Checks, checkFound)
	}
}

// TestVerifyDetectsAChangedFanoutAggregate pins that the aggregate record is
// covered by the ordinary reported-outputs check as well.
func TestVerifyDetectsAChangedFanoutAggregate(t *testing.T) {
	options, report := runFanoutForVerify(t)
	aggregatePath, _ := fanoutAggregate(t, report)
	if err := os.WriteFile(aggregatePath, []byte(`{"schemaVersion":"changed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(VerifyOptions{SpecPath: options.SpecPath, JournalPath: options.JournalPath, RunKey: "fanout-one", BaseDir: options.BaseDir})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if verified.OK {
		t.Fatalf("verify reported ok after the aggregate changed: %+v", verified.Checks)
	}
	joined := strings.Join(verified.Problems, " ")
	if !strings.Contains(joined, "items") || !strings.Contains(joined, "changed") {
		t.Fatalf("verify did not name the changed aggregate: %v", verified.Problems)
	}
	if _, err := os.Stat(aggregatePath); err != nil {
		t.Fatal(err)
	}
}
