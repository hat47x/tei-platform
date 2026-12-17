package productivitybenchmark

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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
	var expectedMode os.FileMode
	if runtime.GOOS != "windows" {
		controlPath := filepath.Join(out, "mode-control.tmp")
		control, err := os.OpenFile(controlPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := control.Close(); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(controlPath)
		if err != nil {
			t.Fatal(err)
		}
		expectedMode = info.Mode().Perm()
		if err := os.Remove(controlPath); err != nil {
			t.Fatal(err)
		}
	}
	run, err := Record(input, out)
	if err != nil {
		t.Fatal(err)
	}
	if run.Method != "tei" {
		t.Fatalf("run=%+v", run)
	}
	storedPath := filepath.Join(out, "add-master-tei-1.json")
	if _, err := os.Stat(storedPath); err != nil {
		t.Fatal(err)
	}
	stored, err := readRun(storedPath)
	if err != nil || stored.Metrics.TTFWCSeconds != 60 {
		t.Fatalf("stored run=%+v err=%v", stored, err)
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(storedPath) {
		t.Fatalf("output contains temp artifacts: entries=%+v err=%v", entries, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(storedPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != expectedMode {
			t.Fatalf("published permissions=%#o, want umask-filtered mode %#o", info.Mode().Perm(), expectedMode)
		}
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

func TestRecordProcessWorker(t *testing.T) {
	if os.Getenv("TEI_BENCHMARK_RECORD_WORKER") != "1" {
		t.Skip("subprocess helper")
	}
	input := os.Getenv("TEI_BENCHMARK_RECORD_INPUT")
	outDir := os.Getenv("TEI_BENCHMARK_RECORD_DIR")
	if input == "" || outDir == "" {
		t.Skip("subprocess helper requires input and output environment")
	}
	if _, err := Record(input, outDir); err != nil {
		t.Fatal(err)
	}
}

func TestRecordRefusesReplacingValidRunIndex(t *testing.T) {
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
	if _, err := Record(second, dir); err == nil || !strings.Contains(err.Error(), "already exists") || !strings.Contains(err.Error(), "endedAt "+validRun("tei", 1, 60).EndedAt) {
		t.Fatalf("expected duplicate refusal identifying the first record, got %v", err)
	}
	after, err := os.ReadFile(storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("the original run was replaced")
	}
}

func TestRecordExplainsInvalidExistingRunIndex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "add-master-tei-1.json")
	bad := []byte("{truncated")
	if err := os.WriteFile(path, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "run.json")
	raw, err := json.MarshalIndent(validRun("tei", 1, 60), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Record(input, dir); err == nil || !strings.Contains(err.Error(), "invalid record at") || !strings.Contains(err.Error(), "quarantine that file before retrying") {
		t.Fatalf("expected actionable invalid-record refusal, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(bad) {
		t.Fatalf("invalid prior record was modified: %s", after)
	}
}

func TestRecordCrossProcessSameIndexPublishesOnlyCompleteTrial(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{}
	for i := 0; i < 4; i++ {
		input := filepath.Join(t.TempDir(), fmt.Sprintf("run-%d.json", i))
		run := validRun("tei", 1, float64(60+i))
		run.Completion.Evidence = []string{strings.Repeat("cross-process-evidence-", 65536)}
		raw, err := json.MarshalIndent(run, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(input, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, input)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	workerEnvPresent := false
	for _, value := range os.Environ() {
		if strings.HasPrefix(value, "TEI_BENCHMARK_RECORD_WORKER=") {
			workerEnvPresent = true
			break
		}
	}
	if workerEnvPresent {
		t.Skip("cross-process parent test cannot run inside worker process")
	}
	start := make(chan struct{})
	type result struct {
		output []byte
		err    error
	}
	results := make(chan result, len(inputs))
	for _, input := range inputs {
		cmd := exec.Command(executable, "-test.run=^TestRecordProcessWorker$")
		cmd.Env = append(withoutRecordWorkerEnv(os.Environ()), "TEI_BENCHMARK_RECORD_WORKER=1", "TEI_BENCHMARK_RECORD_INPUT="+input, "TEI_BENCHMARK_RECORD_DIR="+dir)
		go func(cmd *exec.Cmd) {
			<-start
			output, err := cmd.CombinedOutput()
			results <- result{output: output, err: err}
		}(cmd)
	}

	scan := func() error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) == ".json" {
				if _, err := readRun(filepath.Join(dir, entry.Name())); err != nil {
					return fmt.Errorf("visible run JSON is incomplete: %w", err)
				}
			}
		}
		return nil
	}
	stopReader := make(chan struct{})
	readerReady := make(chan struct{})
	readerDone := make(chan struct{})
	readerErr := make(chan error, 1)
	go func() {
		defer close(readerDone)
		if err := scan(); err != nil {
			readerErr <- err
			close(readerReady)
			return
		}
		close(readerReady)
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopReader:
				return
			case <-ticker.C:
				if err := scan(); err != nil {
					readerErr <- err
					return
				}
			}
		}
	}()
	<-readerReady
	close(start)

	published, refused := 0, 0
	for range inputs {
		result := <-results
		if result.err == nil {
			published++
		} else if strings.Contains(string(result.output), "already exists") {
			refused++
		} else {
			t.Fatalf("unexpected child result: err=%v output=%s", result.err, result.output)
		}
	}
	close(stopReader)
	<-readerDone
	select {
	case err := <-readerErr:
		t.Fatal(err)
	default:
	}
	if err := scan(); err != nil {
		t.Fatal(err)
	}
	if published != 1 || refused != len(inputs)-1 {
		t.Fatalf("published=%d refused=%d", published, refused)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	jsonFiles := 0
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		jsonFiles++
		run, err := readRun(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("final run is invalid: %v", err)
		}
		if run.Metrics.TTFWCSeconds < 60 || run.Metrics.TTFWCSeconds >= float64(60+len(inputs)) {
			t.Fatalf("final record does not match submitted input: %+v", run)
		}
	}
	if jsonFiles != 1 {
		t.Fatalf("published JSON count=%d, want exactly one", jsonFiles)
	}
}

func withoutRecordWorkerEnv(env []string) []string {
	filtered := make([]string, 0, len(env))
	for _, value := range env {
		if !strings.HasPrefix(value, "TEI_BENCHMARK_RECORD_") {
			filtered = append(filtered, value)
		}
	}
	return filtered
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
	if _, err := Record(second, dir); err == nil || !strings.Contains(err.Error(), "already exists") {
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
