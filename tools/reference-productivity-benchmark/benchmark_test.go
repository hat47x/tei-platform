package productivitybenchmark

import (
	"encoding/json"
	"os"
	"path/filepath"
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
