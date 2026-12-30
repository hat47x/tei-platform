package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func parallelSpec(t *testing.T, directory string, steps string) string {
	t.Helper()
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"parallel-check","revision":"1","runKey":{"source":"fixed","value":"one"},"limits":{"maxParallel":2},"steps":[%s]}`, SchemaVersion, steps)
	return writeSpec(t, directory, "parallel.json", body)
}

func helperCommand(id, marker, delay string, code int, output string) string {
	return helperCommandWaiting(id, marker, delay, code, output, "")
}

// helperCommandWaiting adds an optional start barrier: the helper writes its
// own marker, then waits for the sibling's marker before running its delay.
// The barrier proves that two steps were actually in flight at the same time
// without depending on process start latency.
func helperCommandWaiting(id, marker, delay string, code int, output, waitFor string) string {
	outputs := "[]"
	if output != "" {
		outputs = fmt.Sprintf(`[{"name":"out","path":%q}]`, output)
	}
	waiting := ""
	if waitFor != "" {
		waiting = fmt.Sprintf(`,"JOBFLOW_PARALLEL_WAIT_FOR":%q`, waitFor)
	}
	return fmt.Sprintf(`{"id":%q,"kind":"command","program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":%q,"JOBFLOW_PARALLEL_EXIT":%q%s},"outputs":%s}`, id, os.Args[0], marker, delay, strconv.Itoa(code), waiting, outputs)
}

func readTimestamp(t *testing.T, path string) time.Time {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read helper marker %s: %v", path, err)
	}
	stamp, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(body)))
	if err != nil {
		t.Fatalf("parse helper marker %s: %v", path, err)
	}
	return stamp
}

func startMarker(marker string) string { return marker }
func endMarker(marker string) string   { return marker + ".end" }

func readStarts(t *testing.T, directory string, count int) []time.Time {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var starts []time.Time
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".end") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		started, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		starts = append(starts, started)
	}
	if len(starts) != count {
		t.Fatalf("starts=%d; want %d", len(starts), count)
	}
	return starts
}

func TestJobflowParallelHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_PARALLEL_HELPER") != "1" {
		t.Skip("helper process")
	}
	marker := os.Getenv("JOBFLOW_PARALLEL_MARKER")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	writeTimestamp := func(path string) error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(f, time.Now().UTC().Format(time.RFC3339Nano))
		return f.Close()
	}
	if err := writeTimestamp(marker); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if sibling := os.Getenv("JOBFLOW_PARALLEL_WAIT_FOR"); sibling != "" {
		deadline := time.Now().Add(8 * time.Second)
		for {
			if _, err := os.Stat(sibling); err == nil {
				break
			}
			if time.Now().After(deadline) {
				fmt.Fprintln(os.Stderr, "waiting for the sibling step to start timed out")
				os.Exit(2)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	delay, err := time.ParseDuration(os.Getenv("JOBFLOW_PARALLEL_DELAY"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	time.Sleep(delay)
	if err := writeTimestamp(marker + ".end"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	code, _ := strconv.Atoi(os.Getenv("JOBFLOW_PARALLEL_EXIT"))
	os.Exit(code)
}

func TestIndependentStepsRunConcurrentlyAndJournalInDeterministicOrder(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	markerA, markerB := filepath.Join(markers, "a"), filepath.Join(markers, "b")
	barrier := time.Second
	// Both helpers wait for the sibling's start marker before proceeding. A
	// serial executor would starve one of them until the 8s barrier timeout,
	// so this proves real overlap without relying on process start latency.
	steps := helperCommandWaiting("b", markerB, barrier.String(), 0, "", markerA) + "," +
		helperCommandWaiting("a", markerA, barrier.String(), 0, "", markerB)
	spec := parallelSpec(t, dir, steps)
	journalPath := filepath.Join(dir, "journal.jsonl")
	report, err := Run(context.Background(), Options{SpecPath: spec, BaseDir: dir, JournalPath: journalPath})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictComplete {
		t.Fatalf("concurrent steps did not both complete: %+v", report)
	}
	// The recorded finish of each step must be after its own helper end marker.
	for _, id := range []string{"a", "b"} {
		var record *StepRecord
		for index := range report.Steps {
			if report.Steps[index].ID == id {
				record = &report.Steps[index]
			}
		}
		if record == nil {
			t.Fatalf("step %q is missing from the report", id)
		}
		marker := markerA
		if id == "b" {
			marker = markerB
		}
		end := readTimestamp(t, endMarker(marker))
		if record.FinishedAt.Before(end) {
			t.Fatalf("step %q finished at %s, before its own observed end %s", id, record.FinishedAt, end)
		}
	}
	if report.Execution.Mode != "bounded-parallel" || report.Execution.MaxParallel != 2 {
		t.Fatalf("execution=%+v", report.Execution)
	}
	if len(report.Steps) != 2 || report.Steps[0].ID != "b" || report.Steps[1].ID != "a" {
		t.Fatalf("step order=%+v", report.Steps)
	}
	records, err := OpenJournal(journalPath).Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 4 {
		t.Fatalf("records=%d", len(records))
	}
	if len(records[1].Steps) < 2 || records[1].Steps[0].Status != StepRunning || records[1].Steps[1].Status != StepRunning {
		t.Fatalf("start record=%+v", records[1].Steps)
	}
}

func TestParallelStepDurationsExcludeSiblingWaitTime(t *testing.T) {
	dir := t.TempDir()
	fastMarker := filepath.Join(dir, "fast")
	slowMarker := filepath.Join(dir, "slow")
	fast := helperCommandWaiting("fast", fastMarker, "100ms", 1, "", slowMarker)
	slow := helperCommandWaiting("slow", slowMarker, "900ms", 0, "", fastMarker)
	report, err := Run(context.Background(), Options{SpecPath: parallelSpec(t, dir, fast+","+slow), BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictFailed {
		t.Fatalf("verdict=%s", report.Verdict)
	}
	var fastRecord, slowRecord StepRecord
	for _, step := range report.Steps {
		switch step.ID {
		case "fast":
			fastRecord = step
		case "slow":
			slowRecord = step
		}
	}
	if fastRecord.FinishedAt.IsZero() || slowRecord.FinishedAt.IsZero() {
		t.Fatalf("missing finish times: fast=%+v slow=%+v", fastRecord, slowRecord)
	}
	slowEnd := readTimestamp(t, endMarker(slowMarker))
	// The fast step's recorded completion must be its own observation, not
	// the moment the whole wave finished. Comparing against the sibling's
	// actual process end keeps the assertion independent of host load.
	if fastRecord.FinishedAt.Before(readTimestamp(t, startMarker(fastMarker))) {
		t.Fatalf("fast step finished before it started: %s", fastRecord.FinishedAt)
	}
	if fastRecord.FinishedAt.After(slowEnd) {
		t.Fatalf("fast step completion %s was recorded after sibling process end %s: the wave end leaked into the fast step", fastRecord.FinishedAt, slowEnd)
	}
	if slowRecord.FinishedAt.Before(slowEnd) {
		t.Fatalf("slow step completion %s precedes its own process end %s", slowRecord.FinishedAt, slowEnd)
	}
	if slowRecord.DurationMS < 700 {
		t.Fatalf("slow duration=%dms; want >=700ms", slowRecord.DurationMS)
	}
	if fastRecord.FinishedAt.After(slowRecord.FinishedAt) {
		t.Fatalf("fast finished after slow: fast=%s slow=%s", fastRecord.FinishedAt, slowRecord.FinishedAt)
	}
}

func TestMaxParallelOneReportsAndRunsSerial(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	steps := helperCommand("a", filepath.Join(markers, "a"), "250ms", 0, "") + "," + helperCommand("b", filepath.Join(markers, "b"), "250ms", 0, "")
	specPath := parallelSpec(t, dir, steps)
	spec, _, err := LoadSpec(specPath)
	if err != nil {
		t.Fatal(err)
	}
	spec.Limits.MaxParallel = 1
	encoded, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Execution.Mode != "serial" || report.Execution.MaxParallel != 1 {
		t.Fatalf("execution=%+v", report.Execution)
	}
	starts := readStarts(t, markers, 2)
	if delta := starts[0].Sub(starts[1]); delta < 200*time.Millisecond && delta > -200*time.Millisecond {
		t.Fatalf("maxParallel=1 overlapped: %s", delta)
	}
}

func TestSerialRemainsTheDefaultExecutionContract(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	steps := helperCommand("a", filepath.Join(markers, "a"), "350ms", 0, "") + "," + helperCommand("b", filepath.Join(markers, "b"), "350ms", 0, "")
	spec := parallelSpec(t, dir, steps)
	loaded, _, err := LoadSpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Limits.MaxParallel = 0
	encoded, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Run(context.Background(), Options{SpecPath: spec, BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err != nil {
		t.Fatal(err)
	}
	starts := readStarts(t, markers, 2)
	if d := starts[0].Sub(starts[1]); d < 300*time.Millisecond && d > -300*time.Millisecond {
		t.Fatalf("serial default overlapped: %s", d)
	}
	if report.Execution.Mode != "serial" || report.Execution.MaxParallel != 1 {
		t.Fatalf("execution=%+v", report.Execution)
	}
}

func TestParallelLevelRejectsSymlinkAliasedOutputsBeforeStarting(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(dir, "alias")
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("create symlink alias: %v", err)
	}
	markers := filepath.Join(dir, "starts")
	steps := helperCommand("a", filepath.Join(markers, "a"), "0s", 0, filepath.Join(realDir, "shared.txt")) + "," +
		helperCommand("b", filepath.Join(markers, "b"), "0s", 0, filepath.Join(aliasDir, "shared.txt"))
	report, err := Run(context.Background(), Options{SpecPath: parallelSpec(t, dir, steps), BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err == nil || !strings.Contains(err.Error(), "overlapping output paths") {
		t.Fatalf("symlink-aliased output paths not refused: report=%+v err=%v", report, err)
	}
	if _, err := os.Stat(markers); !os.IsNotExist(err) {
		t.Fatalf("started before symlink-collision refusal: %v", err)
	}
}

func TestParallelLevelRejectsCollidingOutputsBeforeStarting(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	shared := "out/shared"
	steps := helperCommand("a", filepath.Join(markers, "a"), "0s", 0, shared) + "," + helperCommand("b", filepath.Join(markers, "b"), "0s", 0, shared)
	report, err := Run(context.Background(), Options{SpecPath: parallelSpec(t, dir, steps), BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err == nil || !strings.Contains(err.Error(), "overlapping output paths") || report.Error == "" {
		t.Fatalf("collision not refused: report=%+v err=%v", report, err)
	}
	if _, err := os.Stat(markers); !os.IsNotExist(err) {
		t.Fatalf("started before collision refusal: %v", err)
	}
}

func TestParallelETLOutDirCollisionIsRefusedBeforeJournalStart(t *testing.T) {
	dir := t.TempDir()
	base := exampleDir(t)
	etl := func(id, out string) string {
		return fmt.Sprintf(`{"id":%q,"kind":"etl","workspace":%q,"input":%q,"rates":%q,"expected":%q,"rateBaseCurrency":"JPY","rateFiscalYear":2026,"rateMonth":4,"outDir":%q}`, id, filepath.Join(base, "workspace"), filepath.Join(base, "input", "orders.tsv"), filepath.Join(base, "input", "rates.tsv"), filepath.Join(base, "expected", "order-summary.tsv"), out)
	}
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"etl-collision","revision":"1","runKey":{"source":"fixed","value":"one"},"limits":{"maxParallel":2},"steps":[%s]}`, SchemaVersion, etl("a", "out")+","+etl("b", "out"))
	specPath := writeSpec(t, dir, "etl-collision.json", body)
	spec, _, err := LoadSpec(specPath)
	if err != nil {
		t.Fatal(err)
	}
	spec.Limits.MaxParallel = 2
	emit, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, emit, 0o600); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(dir, "journal.jsonl")
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: dir, JournalPath: journalPath})
	if err == nil || !strings.Contains(err.Error(), "overlapping output paths") {
		t.Fatalf("ETL directory overlap not refused: report=%+v err=%v", report, err)
	}
	if _, found, err := OpenJournal(journalPath).LastForRunKey("one"); err != nil || found {
		t.Fatalf("preflight refusal wrote a run record: found=%t err=%v", found, err)
	}
}

func TestParallelSharedPrerequisiteDiamondDoesNotBlockTransitiveDependency(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"diamond","revision":"1","runKey":{"source":"fixed","value":"one"},"limits":{"maxParallel":2},"steps":[%s]}`, SchemaVersion,
		helperCommandWithDependencies("a", filepath.Join(markers, "a"), nil)+","+helperCommandWithDependencies("b", filepath.Join(markers, "b"), []string{"a"})+","+helperCommandWithDependencies("c", filepath.Join(markers, "c"), []string{"b"})+","+helperCommandWithDependencies("d", filepath.Join(markers, "d"), []string{"a", "c"}))
	spec := writeSpec(t, dir, "diamond.json", body)
	report, err := Run(context.Background(), Options{SpecPath: spec, BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err != nil || report.Verdict != VerdictComplete {
		t.Fatalf("diamond run report=%+v err=%v", report, err)
	}
	if len(report.Steps) != 4 {
		t.Fatalf("steps=%+v", report.Steps)
	}
	for _, step := range report.Steps {
		if step.Status != StepSucceeded {
			t.Fatalf("step %s status=%s detail=%s", step.ID, step.Status, step.Detail)
		}
	}
}

func helperCommandWithDependencies(id, marker string, deps []string) string {
	dependencyBytes, _ := json.Marshal(deps)
	return fmt.Sprintf(`{"id":%q,"kind":"command","dependsOn":%s,"program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":"10ms","JOBFLOW_PARALLEL_EXIT":"0"}}`, id, string(dependencyBytes), os.Args[0], marker)
}

func TestParallelFailureWaitsForSiblingsAndDoesNotStartDependentWave(t *testing.T) {
	dir := t.TempDir()
	markers := filepath.Join(dir, "starts")
	steps := helperCommand("slow", filepath.Join(markers, "slow"), "450ms", 0, "") + "," + helperCommand("fail", filepath.Join(markers, "fail"), "100ms", 1, "") + "," +
		fmt.Sprintf(`{"id":"later","kind":"command","dependsOn":["slow","fail"],"program":%q,"args":["-test.run=TestJobflowParallelHelper"],"env":{"JOBFLOW_PARALLEL_HELPER":"1","JOBFLOW_PARALLEL_MARKER":%q,"JOBFLOW_PARALLEL_DELAY":"0s","JOBFLOW_PARALLEL_EXIT":"0"}}`, os.Args[0], filepath.Join(markers, "later"))
	report, err := Run(context.Background(), Options{SpecPath: parallelSpec(t, dir, steps), BaseDir: dir, JournalPath: filepath.Join(dir, "journal.jsonl")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictFailed {
		t.Fatalf("verdict=%s", report.Verdict)
	}
	if _, err := os.Stat(filepath.Join(markers, "slow")); err != nil {
		t.Fatalf("sibling did not finish: %v", err)
	}
	if _, err := os.Stat(filepath.Join(markers, "later")); !os.IsNotExist(err) {
		t.Fatalf("dependent started after failure: %v", err)
	}
	last, ok, err := OpenJournal(filepath.Join(dir, "journal.jsonl")).LastForRunKey(report.RunKey)
	if err != nil || !ok {
		t.Fatalf("last record=%v err=%v", ok, err)
	}
	for _, step := range last.Steps {
		if step.Status == StepRunning {
			t.Fatalf("final record left step running: %+v", step)
		}
	}
}

func TestAppliedResolutionDoesNotInventDeclaredOutputEvidence(t *testing.T) {
	spec := Spec{ID: "job", Revision: "1", RunKey: RunKeySpec{Value: "one"}, Steps: []Step{{ID: "write", Kind: KindCommand, Program: "echo", Outputs: []Output{{Name: "result", Path: "result.txt"}}}}}
	prior := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "one", SpecID: "job", SpecRevision: "1", SpecDigest: "same", RunDir: t.TempDir(), Attempt: 1, Verdict: VerdictRunning, Steps: []StepRecord{{ID: "write", Kind: KindCommand, Status: StepRunning, EffectState: "unknown"}}}
	_, err := decideResume(spec, "same", prior, Options{Resume: true, Resolutions: map[string]string{"write": "applied"}})
	if err == nil || !strings.Contains(err.Error(), "no observation") {
		t.Fatalf("applied resolution carried a declared output without evidence: %v", err)
	}
}

func TestAppliedResolutionRequiresDeclaredOutputAtOriginalAttemptPath(t *testing.T) {
	baseDir := t.TempDir()
	spec := Spec{ID: "job", Revision: "1", RunKey: RunKeySpec{Value: "one"}, Steps: []Step{{ID: "write", Kind: KindCommand, Program: "echo", Outputs: []Output{{Name: "result", Path: "result.txt"}}}}}
	runDir := t.TempDir()
	path := filepath.Join(baseDir, "result.txt")
	if err := os.WriteFile(path, []byte("observed"), 0o600); err != nil {
		t.Fatal(err)
	}
	observed, err := observeOutput("result", path)
	if err != nil {
		t.Fatal(err)
	}
	prior := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "one", SpecID: "job", SpecRevision: "1", SpecDigest: "same", RunDir: runDir, Attempt: 1, Verdict: VerdictRunning, Steps: []StepRecord{{ID: "write", Kind: KindCommand, Status: StepRunning, EffectState: "unknown", Outputs: []OutputRecord{observed}}}}
	decision, err := decideResume(spec, "same", prior, Options{Resume: true, BaseDir: baseDir, Resolutions: map[string]string{"write": "applied"}})
	if err != nil {
		t.Fatal(err)
	}
	if decision.carried["write"].Status != StepSucceeded {
		t.Fatalf("applied step was not carried: %+v", decision)
	}
}

func TestRelativeSpecOutputHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_RELATIVE_OUTPUT_HELPER") != "1" {
		t.Skip("helper process")
	}
	path := os.Getenv("JOBFLOW_RELATIVE_OUTPUT_PATH")
	if err := os.WriteFile(path, []byte("observed output"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println("output written")
	os.Exit(1)
}

func TestResumeAppliedOutputWithRelativeSpecPathUsesResolvedBaseDir(t *testing.T) {
	root := t.TempDir()
	baseDir := filepath.Join(root, "jobs")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	outputPath := filepath.Join(baseDir, "result.txt")
	steps := fmt.Sprintf(`{"id":"write","kind":"command","program":%q,"args":["-test.run=TestRelativeSpecOutputHelper"],"env":{"JOBFLOW_RELATIVE_OUTPUT_HELPER":"1","JOBFLOW_RELATIVE_OUTPUT_PATH":%q},"outputs":[{"name":"out","path":"{{baseDir}}/result.txt"}]}`, os.Args[0], outputPath)
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":"relative-resume","revision":"1","runKey":{"source":"fixed","value":"one"},"steps":[%s]}`, SchemaVersion, steps)
	writeSpec(t, baseDir, "job.json", body)
	options := Options{
		SpecPath:    filepath.Join("jobs", "job.json"),
		JournalPath: filepath.Join(root, "journal.jsonl"),
		RunDirRoot:  filepath.Join(root, "runs"),
	}
	first, err := Run(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if first.Verdict != VerdictFailed || len(first.Steps) != 1 || first.Steps[0].Status != StepUnknown {
		t.Fatalf("setup attempt did not leave an unknown effect: %+v", first)
	}
	if len(first.Steps[0].Outputs) != 1 || first.Steps[0].Outputs[0].Error != "" {
		t.Fatalf("setup attempt did not record the declared output: %+v", first.Steps[0].Outputs)
	}
	if _, err := os.Stat(outputPath); err != nil {
		t.Fatalf("failed helper did not create the declared output: %v", err)
	}

	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"write": "applied"}
	second, err := Run(context.Background(), resumed)
	if err != nil {
		t.Fatalf("resume with the recorded output evidence: %v", err)
	}
	if second.Verdict != VerdictComplete || second.Attempt != 2 || second.Steps[0].Detail != "resolved-applied" {
		t.Fatalf("the evidence was not carried by the relative-spec resume: %+v", second)
	}
}

func TestAppliedResolutionRefusesChangedDeclaredOutputEvidence(t *testing.T) {
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "result.txt")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	observed, err := observeOutput("result", path)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{ID: "job", Revision: "1", RunKey: RunKeySpec{Value: "one"}, Steps: []Step{{ID: "write", Kind: KindCommand, Program: "echo", Outputs: []Output{{Name: "result", Path: "result.txt"}}}}}
	prior := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "one", SpecID: "job", SpecRevision: "1", SpecDigest: "same", RunDir: t.TempDir(), Attempt: 1, Verdict: VerdictRunning, Steps: []StepRecord{{ID: "write", Kind: KindCommand, Status: StepRunning, EffectState: "unknown", Outputs: []OutputRecord{observed}}}}
	if err := os.WriteFile(path, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = decideResume(spec, "same", prior, Options{Resume: true, BaseDir: baseDir, Resolutions: map[string]string{"write": "applied"}})
	if err == nil || !strings.Contains(err.Error(), "changed since attempt") {
		t.Fatalf("applied resolution carried a changed output: %v", err)
	}
}
