package productivitybenchmark

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func validRun(method string, index int, ttfwc float64) Run {
	return Run{
		Schema: Schema, TaskID: "add-master", Method: method, RunIndex: index,
		StartedAt: "2026-10-19T00:00:00Z", EndedAt: "2026-10-19T00:10:00Z",
		Environment: Environment{OS: "linux", CPU: "x86_64", Memory: "16GB", Network: "offline", Model: "none", Tools: "go1.26"},
		Metrics: Metrics{
			TTFWCSeconds: ttfwc, HumanInterventions: index, RevalidationRequired: 4,
			RevalidationRun: index, AcceptedProposals: 1, RejectedProposals: 0,
			ChangedFiles: 3, GeneratedArtifacts: 1,
		},
		Completion: Completion{Met: true, Evidence: []string{"tests pass"}},
	}
}

func writeRun(t *testing.T, dir string, run Run) {
	t.Helper()
	raw, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	name := run.TaskID + "-" + run.Method + "-" + string(rune('0'+run.RunIndex)) + ".json"
	if err := os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRecordWritesNormalizedRun(t *testing.T) {
	input := filepath.Join(t.TempDir(), "run.json")
	raw, err := json.MarshalIndent(validRun("tei", 1, 60), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	run, err := Record(input, out)
	if err != nil {
		t.Fatal(err)
	}
	if run.Method != "tei" {
		t.Fatalf("run=%+v", run)
	}
	if _, err := os.Stat(filepath.Join(out, "add-master-tei-1.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPreservesUnfinishedTrialWithoutCompletionTime(t *testing.T) {
	run := validRun("tei", 1, 0)
	run.Completion = Completion{Met: false}
	run.Unresolved = []string{"stopped before the generated screen matched"}
	raw, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	var inputRecord map[string]json.RawMessage
	if err := json.Unmarshal(raw, &inputRecord); err != nil {
		t.Fatal(err)
	}
	var metrics map[string]json.RawMessage
	if err := json.Unmarshal(inputRecord["metrics"], &metrics); err != nil {
		t.Fatal(err)
	}
	delete(metrics, "ttfwcSeconds")
	inputRecord["metrics"], err = json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(inputRecord)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "unfinished.json")
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := Record(input, out); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(filepath.Join(out, "add-master-tei-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Metrics    map[string]json.RawMessage `json:"metrics"`
		EndedAt    string                     `json:"endedAt"`
		Completion Completion                 `json:"completion"`
		Unresolved []string                   `json:"unresolved"`
	}
	if err := json.Unmarshal(output, &recorded); err != nil {
		t.Fatal(err)
	}
	if _, present := recorded.Metrics["ttfwcSeconds"]; present || recorded.EndedAt != run.EndedAt || recorded.Completion.Met || len(recorded.Unresolved) != 1 || recorded.Unresolved[0] != run.Unresolved[0] {
		t.Fatalf("unfinished record not preserved: %s", output)
	}
}

func TestRecordConcurrentSameIndexPublishesOnlyCompleteJSON(t *testing.T) {
	for attempt := 0; attempt < 4; attempt++ {
		t.Run(fmt.Sprintf("attempt-%d", attempt), func(t *testing.T) {
			dir := t.TempDir()
			const contenders = 32
			inputs := make([]string, contenders)
			for i := range inputs {
				input := filepath.Join(t.TempDir(), fmt.Sprintf("run-%d.json", i))
				// A large evidence payload widens the write window if a partial
				// final JSON were ever made visible before it was complete.
				run := validRun("tei", 1, float64(60+i))
				run.Completion.Evidence = []string{strings.Repeat("evidence-", 32768)}
				raw, err := json.MarshalIndent(run, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(input, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				inputs[i] = input
			}

			start := make(chan struct{})
			results := make(chan error, contenders)
			var wg sync.WaitGroup
			for _, input := range inputs {
				wg.Add(1)
				go func(input string) {
					defer wg.Done()
					<-start
					_, err := Record(input, dir)
					results <- err
				}(input)
			}
			close(start)
			wg.Wait()
			close(results)
			published, refused := 0, 0
			for err := range results {
				switch {
				case err == nil:
					published++
				case strings.Contains(err.Error(), "already exists; refusing to replace recorded trial"):
					refused++
				default:
					t.Fatalf("unexpected Record error: %v", err)
				}
			}
			if published != 1 || refused != contenders-1 {
				t.Fatalf("published=%d refused=%d", published, refused)
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range files {
				if strings.HasSuffix(entry.Name(), ".json") {
					if _, err := readRun(filepath.Join(dir, entry.Name())); err != nil {
						t.Fatalf("published JSON is partial or invalid: %v", err)
					}
				}
			}
		})
	}
}

func TestRecordConcurrentSameIndexPreservesSingleTrial(t *testing.T) {
	for attempt := 0; attempt < 4; attempt++ {
		t.Run(fmt.Sprintf("attempt-%d", attempt), func(t *testing.T) {
			dir := t.TempDir()
			const contenders = 24
			inputs := make([]string, contenders)
			for i := range inputs {
				input := filepath.Join(t.TempDir(), fmt.Sprintf("run-%d.json", i))
				raw, err := json.MarshalIndent(validRun("tei", 1, float64(60+i)), "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(input, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				inputs[i] = input
			}

			start := make(chan struct{})
			results := make(chan error, contenders)
			var wg sync.WaitGroup
			for _, input := range inputs {
				wg.Add(1)
				go func(input string) {
					defer wg.Done()
					<-start
					_, err := Record(input, dir)
					results <- err
				}(input)
			}
			close(start)
			wg.Wait()
			close(results)
			succeeded, refused := 0, 0
			for err := range results {
				switch {
				case err == nil:
					succeeded++
				case strings.Contains(err.Error(), "already exists; refusing to replace recorded trial"):
					refused++
				default:
					t.Fatalf("unexpected Record error: %v", err)
				}
			}
			if succeeded != 1 || refused != contenders-1 {
				t.Fatalf("successes=%d refusals=%d, want 1 and %d", succeeded, refused, contenders-1)
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 {
				t.Fatalf("record files=%d, want one immutable trial", len(files))
			}
			stored, err := readRun(filepath.Join(dir, files[0].Name()))
			if err != nil || stored.RunIndex != 1 {
				t.Fatalf("stored trial is invalid: run=%+v err=%v", stored, err)
			}
		})
	}
}

func TestRecordRejectsReplacingAnExistingRunIndex(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(t.TempDir(), "first.json")
	second := filepath.Join(t.TempDir(), "second.json")
	for _, input := range []struct {
		path string
		run  Run
	}{
		{first, validRun("tei", 1, 60)},
		{second, validRun("tei", 1, 120)},
	} {
		raw, err := json.MarshalIndent(input.run, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(input.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Record(first, dir); err != nil {
		t.Fatal(err)
	}
	storedPath := filepath.Join(dir, "add-master-tei-1.json")
	before, err := os.ReadFile(storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Record(second, dir); err == nil || err.Error() != "task add-master method tei runIndex 1 already exists; refusing to replace recorded trial" {
		t.Fatalf("expected duplicate refusal, got %v", err)
	}
	after, err := os.ReadFile(storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("the original run was replaced\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestValidateRejectsIncompleteOrImpossibleRuns(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Run)
	}{
		{"method", func(r *Run) { r.Method = "magic" }},
		{"runIndex", func(r *Run) { r.RunIndex = 4 }},
		{"negative", func(r *Run) { r.Metrics.HumanInterventions = -1 }},
		{"revalidation", func(r *Run) { r.Metrics.RevalidationRun = 5 }},
		{"ttfwc", func(r *Run) { r.Metrics.TTFWCSeconds = 0 }},
		{"duration", func(r *Run) { r.Metrics.TTFWCSeconds = 700 }},
		{"evidence", func(r *Run) { r.Completion.Evidence = nil }},
		{"environment", func(r *Run) { r.Environment.Model = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := validRun("tei", 1, 60)
			tc.edit(&run)
			if err := Validate(run); err == nil {
				t.Fatalf("invalid run was accepted: %+v", run)
			}
		})
	}
}

func TestAggregateComputesMedianAndRange(t *testing.T) {
	dir := t.TempDir()
	for _, method := range []string{"conventional", "lowcode", "tei"} {
		for index, ttfwc := range []float64{60, 120, 180} {
			writeRun(t, dir, validRun(method, index+1, ttfwc))
		}
	}
	summary, err := Aggregate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Methods) != 3 {
		t.Fatalf("methods=%+v", summary.Methods)
	}
	for _, method := range summary.Methods {
		if method.TTFWC.Median != 120 || method.TTFWC.Min != 60 || method.TTFWC.Max != 180 {
			t.Fatalf("method=%+v", method)
		}
	}
}

func TestAggregateRefusesIncompleteRunEvenWithRecordedTime(t *testing.T) {
	dir := t.TempDir()
	for _, method := range []string{"conventional", "lowcode", "tei"} {
		for index := 1; index <= 3; index++ {
			run := validRun(method, index, float64(60*index))
			if method == "tei" && index == 2 {
				run.Completion = Completion{Met: false}
				run.Unresolved = []string{"generated screen did not match the expected answers"}
			}
			writeRun(t, dir, run)
		}
	}
	if _, err := Aggregate(dir); err == nil || err.Error() != "task add-master method tei runIndex 2 did not meet completion; aggregate requires completed runs" {
		t.Fatalf("expected refusal naming the incomplete run, got %v", err)
	}
}

func TestAggregateRejectsDuplicateRunIndexWithThreeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, method := range []string{"conventional", "lowcode", "tei"} {
		for index := 1; index <= 3; index++ {
			writeRun(t, dir, validRun(method, index, float64(60*index)))
		}
	}
	// Keep three files for TEI, but replace the third file's contents with
	// a second record for index 1. Identity comes from the record, not the name.
	raw, err := os.ReadFile(filepath.Join(dir, "add-master-tei-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "add-master-tei-3.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Aggregate(dir); err == nil || err.Error() != "task add-master method tei has duplicate runIndex 1" {
		t.Fatalf("expected refusal naming the duplicate index, got %v", err)
	}
}

func TestAggregateRequiresExactlyThreeRuns(t *testing.T) {
	dir := t.TempDir()
	for _, method := range []string{"conventional", "lowcode", "tei"} {
		for index := 1; index <= 2; index++ {
			writeRun(t, dir, validRun(method, index, 60))
		}
	}
	if _, err := Aggregate(dir); err == nil {
		t.Fatal("aggregate accepted fewer than three runs")
	}
}
