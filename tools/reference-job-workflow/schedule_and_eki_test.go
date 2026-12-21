package jobflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func schedulerSpec(t *testing.T, schedule, runKey, step string) string {
	t.Helper()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "scheduled-probe",
  "revision": "1",
  "runKey": ` + runKey + `,
  "schedule": ` + schedule + `,
  "steps": [` + step + `]
}`
	return writeSpec(t, t.TempDir(), "spec.json", body)
}

func TestTickDailyRunsTheLatestMissedOccurrence(t *testing.T) {
	specPath := schedulerSpec(t,
		`{"kind": "daily", "at": "02:30", "timeZone": "Asia/Tokyo"}`,
		`{"source": "business-date"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"]}`)
	stateDir := filepath.Join(t.TempDir(), "state")
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	// First tick at 2026-01-02T03:00+09:00 runs 2026-01-02.
	firstNow := time.Date(2026, 1, 2, 3, 0, 0, 0, time.FixedZone("JST", 9*3600))
	report, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"), StateDir: stateDir,
		Now: func() time.Time { return firstNow }, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Due) != 1 || report.Due[0].BusinessDate != "2026-01-02" {
		t.Fatalf("first tick due: %+v", report.Due)
	}
	if report.NextDue == nil || report.NextDue.In(time.FixedZone("JST", 9*3600)).Format("2006-01-02") != "2026-01-03" {
		t.Fatalf("next due is not the next day: %v", report.NextDue)
	}
	options := TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"), StateDir: stateDir,
		Now: func() time.Time { return firstNow },
	}
	report, err = Tick(context.Background(), options)
	if err != nil || !report.OK || len(report.Runs) != 1 || report.Runs[0].Outcome != "ran" || report.Runs[0].Verdict != VerdictComplete {
		t.Fatalf("a completed tick must succeed: %+v, err=%v", report, err)
	}
	report, err = Tick(context.Background(), options)
	if err != nil || !report.OK || len(report.Due) != 0 || len(report.Runs) != 0 {
		t.Fatalf("the same tick must not rerun the completed occurrence: %+v, err=%v", report, err)
	}
	// Without catchUp, only the latest missed occurrence is due on the 6th.
	missedNow := time.Date(2026, 1, 6, 3, 0, 0, 0, time.FixedZone("JST", 9*3600))
	report, err = Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"), StateDir: stateDir,
		Now: func() time.Time { return missedNow }, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Due) != 1 || report.Due[0].BusinessDate != "2026-01-06" {
		t.Fatalf("a non-catch-up tick did not pick the latest occurrence: %+v", report.Due)
	}
}

// A completed run can survive the loss of its separate schedule state.
func TestTickRecordedCompletionRestoresScheduleWithoutRerun(t *testing.T) {
	specPath := schedulerSpec(t,
		`{"kind": "daily", "at": "02:30", "timeZone": "UTC"}`,
		`{"source": "business-date"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"]}`)
	base := filepath.Dir(specPath)
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	options := TickOptions{
		SpecPath: specPath, BaseDir: base, JournalPath: filepath.Join(base, "journal.jsonl"),
		RunDirRoot: filepath.Join(base, "runs"), StateDir: filepath.Join(base, "state"),
		Now: func() time.Time { return now },
	}
	first, err := Tick(context.Background(), options)
	if err != nil || !first.OK || len(first.Runs) != 1 || first.Runs[0].Verdict != VerdictComplete {
		t.Fatalf("initial completion: %+v, err=%v", first, err)
	}
	statePath := filepath.Join(options.StateDir, "schedule-state.json")
	before, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	recovered, err := Tick(context.Background(), options)
	if err != nil || recovered.OK || len(recovered.Runs) != 1 || recovered.Runs[0].Outcome != "skipped" ||
		recovered.Runs[0].RunKey != first.Runs[0].RunKey {
		t.Fatalf("recorded completion must be skipped, not counted as a new completion: %+v, err=%v", recovered, err)
	}
	after, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("recovery changed the run journal")
	}
	state, err := readScheduleState(statePath)
	if err != nil || state == nil || !state.LastDue.Equal(first.Due[0].DueAt) || state.LastRunKey != first.Runs[0].RunKey {
		t.Fatalf("schedule state was not restored: %+v, err=%v", state, err)
	}
	again, err := Tick(context.Background(), options)
	if err != nil || !again.OK || len(again.Due) != 0 || len(again.Runs) != 0 {
		t.Fatalf("restored schedule must have no due occurrence: %+v, err=%v", again, err)
	}
}

func TestTickCatchUpDoesNotCountRecordedCompletionAsNew(t *testing.T) {
	specPath := schedulerSpec(t,
		`{"kind": "daily", "at": "02:30", "timeZone": "UTC", "catchUp": true}`,
		`{"source": "business-date"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"]}`)
	base := filepath.Dir(specPath)
	last := time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC)
	now := last.AddDate(0, 0, 1)
	options := TickOptions{
		SpecPath: specPath, BaseDir: base, JournalPath: filepath.Join(base, "journal.jsonl"),
		RunDirRoot: filepath.Join(base, "runs"), StateDir: base,
		Now: func() time.Time { return now },
	}
	statePath := filepath.Join(base, "schedule-state.json")
	oldState := scheduleState{SchemaVersion: scheduleStateSchemaVersion, SpecID: "scheduled-probe", LastDue: last}
	if err := writeScheduleState(statePath, oldState); err != nil {
		t.Fatal(err)
	}
	first, err := Tick(context.Background(), options)
	if err != nil || !first.OK || len(first.Runs) != 1 || first.Runs[0].Verdict != VerdictComplete {
		t.Fatalf("first completion: %+v, err=%v", first, err)
	}
	before, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	// Recover from a stale schedule state without discarding the run journal.
	if err := writeScheduleState(statePath, oldState); err != nil {
		t.Fatal(err)
	}
	now = last.AddDate(0, 0, 2)
	mixed, err := Tick(context.Background(), options)
	if err != nil || mixed.OK || len(mixed.Runs) != 2 ||
		mixed.Runs[0].Outcome != "skipped" || mixed.Runs[0].RunKey != first.Runs[0].RunKey ||
		mixed.Runs[1].Outcome != "ran" || mixed.Runs[1].Verdict != VerdictComplete ||
		mixed.Runs[1].RunKey == first.Runs[0].RunKey {
		t.Fatalf("recorded and new completions must stay distinct: %+v, err=%v", mixed, err)
	}
	after, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(after, before) || len(after) <= len(before) {
		t.Fatal("the journal must preserve the prior history and append the new run")
	}
	oldRecord, found, err := OpenJournal(options.JournalPath).LastForRunKey(first.Runs[0].RunKey)
	if err != nil || !found || oldRecord.Attempt != first.Runs[0].Attempt || oldRecord.Verdict != VerdictComplete {
		t.Fatalf("prior completion was not preserved: %+v, found=%t, err=%v", oldRecord, found, err)
	}
	state, err := readScheduleState(statePath)
	if err != nil || state == nil || !state.LastDue.Equal(now) || state.LastRunKey != mixed.Runs[1].RunKey {
		t.Fatalf("schedule did not advance to the new completion: %+v, err=%v", state, err)
	}
	again, err := Tick(context.Background(), options)
	if err != nil || !again.OK || len(again.Due) != 0 || len(again.Runs) != 0 {
		t.Fatalf("restored schedule must have no due occurrence: %+v, err=%v", again, err)
	}
}

func TestTickCatchUpDoesNotHideAnEarlierFailure(t *testing.T) {
	specPath := schedulerSpec(t,
		`{"kind": "daily", "at": "02:30", "timeZone": "UTC", "catchUp": true}`,
		`{"source": "business-date"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"], "dir": "{{businessDate}}"}`)
	base := filepath.Dir(specPath)
	// Only the second due day has a working directory for the command.
	if err := os.Mkdir(filepath.Join(base, "2026-01-03"), 0o755); err != nil {
		t.Fatal(err)
	}
	last := time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC)
	state := scheduleState{SchemaVersion: scheduleStateSchemaVersion, SpecID: "scheduled-probe", LastDue: last}
	if err := writeScheduleState(filepath.Join(base, "schedule-state.json"), state); err != nil {
		t.Fatal(err)
	}
	report, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: base, JournalPath: filepath.Join(base, "journal.jsonl"),
		RunDirRoot: filepath.Join(base, "runs"), StateDir: base,
		Now: func() time.Time { return last.AddDate(0, 0, 2) },
	})
	if err != nil || report.OK || len(report.Runs) != 2 || report.Runs[0].Verdict != VerdictFailed || report.Runs[1].Verdict != VerdictComplete {
		t.Fatalf("a later completion must not mask a failed occurrence: %+v, err=%v", report, err)
	}
	if report.NextDue == nil || !report.NextDue.Equal(last.AddDate(0, 0, 1)) {
		t.Fatalf("the unresolved occurrence must remain next due: %v", report.NextDue)
	}
	stored, err := readScheduleState(filepath.Join(base, "schedule-state.json"))
	if err != nil || stored == nil || !stored.LastDue.Equal(last) || stored.LastRunKey != state.LastRunKey {
		t.Fatalf("schedule state advanced across a failed occurrence: %+v, err=%v", stored, err)
	}
	journal := OpenJournal(filepath.Join(base, "journal.jsonl"))
	for _, run := range report.Runs {
		record, found, err := journal.LastForRunKey(run.RunKey)
		if err != nil || !found || record.Verdict != run.Verdict {
			t.Fatalf("occurrence %s: journal must preserve %q, found=%t verdict=%q err=%v", run.RunKey, run.Verdict, found, record.Verdict, err)
		}
	}
}

func TestTickRefusesAManualSchedule(t *testing.T) {
	specPath := schedulerSpec(t, `{"kind": "manual"}`, `{"source": "fixed", "value": "m"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"]}`)
	_, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
	})
	if err == nil || !strings.Contains(err.Error(), "manual") {
		t.Fatalf("manual schedule was ticked: %v", err)
	}
}

func TestTickReportsAnOverlappingLockAsSkipped(t *testing.T) {
	specPath := schedulerSpec(t, `{"kind": "interval", "every": "1h", "timeZone": "Asia/Tokyo", "overlap": "forbid"}`,
		`{"source": "business-date"}`,
		`{"id": "print", "kind": "command", "program": "go", "args": ["version"]}`)
	stateDir := filepath.Join(t.TempDir(), "state")
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	lock, held, _, err := AcquireLock(stateDir, "tick:scheduled-probe", 0)
	if err != nil || held {
		t.Fatalf("acquire: %v held=%t", err, held)
	}
	defer lock.Release()
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	report, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"), StateDir: stateDir,
		Now: func() time.Time { return now }, StaleAfter: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !report.LockHeld {
		t.Fatal("the existing lock was not reported as held")
	}
	if len(report.Runs) != 1 || report.Runs[0].Outcome != "skipped" {
		t.Fatalf("the overlapping occurrence was not skipped: %+v", report.Runs)
	}
}

func TestScheduleStateRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	state := scheduleState{SchemaVersion: scheduleStateSchemaVersion, SpecID: "job",
		LastDue: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), UpdatedAt: time.Now()}
	if err := writeScheduleState(path, state); err != nil {
		t.Fatal(err)
	}
	read, err := readScheduleState(path)
	if err != nil {
		t.Fatal(err)
	}
	if read == nil || read.SpecID != state.SpecID || !read.LastDue.Equal(state.LastDue) {
		t.Fatalf("the schedule state did not round-trip: %+v", read)
	}
}

func TestReadScheduleStateRefusesUnknownVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":"v99","specId":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readScheduleState(path); err == nil {
		t.Fatal("an unknown schedule-state version was accepted")
	}
}

func TestJournalSummariesFoldByRunKey(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := OpenJournal(journalPath)
	first := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "r1", SpecID: "s", SpecRevision: "1",
		Attempt: 1, StartedAt: time.Now(), Verdict: VerdictFailed,
		Steps: []StepRecord{{ID: "a", Status: StepFailed}}}
	second := RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "r1", SpecID: "s", SpecRevision: "1",
		Attempt: 2, StartedAt: time.Now(), Verdict: VerdictComplete,
		Steps: []StepRecord{{ID: "a", Status: StepSucceeded}}}
	for _, record := range []RunRecord{first, second} {
		if err := journal.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := journal.Summaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Attempt != 2 || rows[0].Verdict != VerdictComplete {
		t.Fatalf("summaries did not fold to the last attempt: %+v", rows)
	}
}

func TestJournalRefusesMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	if err := os.WriteFile(path, []byte("{\"schemaVersion\":\"wrong\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenJournal(path).Records(); err == nil {
		t.Fatal("a record with an unknown schema version was read")
	}
}

func TestEKIContractFactsAreReadFromTheDocument(t *testing.T) {
	contract := `{
  "openapi": "3.2.1",
  "info": {"version": "0.1.0"},
  "paths": {
    "/v1/tasks": {"post": {"parameters": [{"name": "Idempotency-Key", "required": true}]}},
    "/v1/tasks/{task_id}": {"get": {}},
    "/v1/tasks/{task_id}/cancel": {"post": {}},
    "/v1/tasks/{task_id}/result": {"get": {}}
  },
  "components": {
    "securitySchemes": {"bearerAuth": {"type": "http", "scheme": "bearer"}},
    "schemas": {
      "TaskRequest": {"required": ["parameters"], "properties": {"parameters": {"description": "parameters are not passed to workers"}}},
      "ReliabilityRequest": {"properties": {"effect_mode": {"enum": ["none"]}}}
    }
  }
}`
	path := filepath.Join(t.TempDir(), "openapi.json")
	if err := os.WriteFile(path, []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	facts, err := ReadEKIContract(path)
	if err != nil {
		t.Fatal(err)
	}
	if !facts.HasTaskSubmit || !facts.HasTaskResult || !facts.HasBearerAuth || !facts.RequiresIdempotency {
		t.Fatalf("contract facts were not read: %+v", facts)
	}
	if facts.ParametersDelivered {
		t.Fatal("the document's own statement that parameters are not passed to workers was ignored")
	}
}

func TestEKIDiagnosisRefusesParametersAndNamesTheLoss(t *testing.T) {
	contract := map[string]any{
		"openapi": "3.2.1",
		"paths": map[string]any{
			"/v1/tasks":                  map[string]any{"post": map[string]any{}},
			"/v1/tasks/{task_id}/result": map[string]any{"get": map[string]any{}},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{"bearerAuth": map[string]any{}},
			"schemas": map[string]any{
				"ReliabilityRequest": map[string]any{"properties": map[string]any{"effect_mode": map[string]any{"enum": []string{"none"}}}},
				"TaskRequest":        map[string]any{"properties": map[string]any{"parameters": map[string]any{"description": "parameters are not passed to workers"}}},
			},
		},
	}
	encoded, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	contractPath := filepath.Join(t.TempDir(), "openapi.json")
	if err := os.WriteFile(contractPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := schedulerSpec(t, `{"kind":"manual"}`, `{"source":"fixed","value":"e"}`,
		`{"id":"delegate","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}`)
	report, err := DiagnoseEKI(specPath, contractPath)
	if err != nil {
		t.Fatal(err)
	}
	if report.OK {
		t.Fatal("diagnosis reported ok although the contract cannot deliver parameters or effects")
	}
	joined := ""
	for _, finding := range report.Findings {
		joined += finding.Code + ":" + finding.Level + " "
	}
	if !strings.Contains(joined, "parameters-not-delivered:blocking") {
		t.Fatalf("the parameter loss was not named: %s", joined)
	}
	if !strings.Contains(joined, "acceptance-is-not-execution") {
		t.Fatalf("the acceptance/execution distinction was not named: %s", joined)
	}
}

func TestEKISubmissionRecordsAdmissionAndNotExecution(t *testing.T) {
	// A real HTTP round trip to a test Control Plane: the runner must record
	// the admission answer verbatim and must not call it an execution.
	server := newEKIStubServer(t, 202, `{"schema":"eki.task-accepted/v1","task_id":"tsk_01","status":"queued",
        "submitted_at":"2026-01-01T00:00:00Z","replayed":false,"request_fingerprint":"fp"}`)
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "test-token")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "delegation-probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "eki-one"},
  "steps": [{"id": "delegate", "kind": "eki", "eki": {"executor": "dev.example.transform", "cpuMillis": 1000, "memoryBytes": 268435456, "wallSeconds": 300, "outputBytesMax": 16777216, "networkBytesMax": 134217728}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictPartial {
		t.Fatalf("a run whose only step was admitted by EKI has verdict %s, want partial (step: %+v)", report.Verdict, report.Steps)
	}
	if report.Steps[0].Status != StepDelegated {
		t.Fatalf("the EKI step status is %s, want delegated", report.Steps[0].Status)
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	if !strings.Contains(joined, "eki-task-id:tsk_01") || !strings.Contains(joined, "acceptance-is-not-execution:true") {
		t.Fatalf("the admission was not recorded with its limit: %s", joined)
	}
	if len(report.Steps[0].Outputs) != 1 {
		t.Fatalf("the admission record was not observed: %+v", report.Steps[0].Outputs)
	}
}

func TestEKIAdmissionCannotReleaseDependentsOnResume(t *testing.T) {
	server := newEKIStubServer(t, http.StatusAccepted, `{"schema":"eki.task-accepted/v1","task_id":"tsk_01","status":"queued",
        "submitted_at":"2026-01-01T00:00:00Z","replayed":false,"request_fingerprint":"fp"}`)
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "test-token")
	directory := t.TempDir()
	// The dependent only reads an existing marker (the definition itself).
	// If it runs, the helper succeeds and the runner captures its stdout.
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "delegation-resume",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "eki-resume"},
  "steps": [
    {"id": "delegate", "kind": "eki", "eki": {"executor": "dev.example.transform", "cpuMillis": 1000, "memoryBytes": 268435456, "wallSeconds": 300, "outputBytesMax": 16777216, "networkBytesMax": 134217728}},
    {"id": "check", "kind": "command", "dependsOn": ["delegate"], "program": %q,
     "args": ["-test.run=^TestJobflowCommandHelper$"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}
  ]
}`, os.Args[0], filepath.Join(directory, "spec.json"))
	options := Options{SpecPath: writeSpec(t, directory, "spec.json", body), BaseDir: directory,
		JournalPath: filepath.Join(directory, "journal.jsonl"), RunDirRoot: filepath.Join(directory, "runs")}
	first, err := Run(context.Background(), options)
	if err != nil || first.OK || len(first.Steps) != 2 || first.Steps[0].Status != StepDelegated || first.Steps[1].Status != StepBlocked {
		t.Fatalf("expected admission and a blocked dependent: err=%v steps=%+v", err, first.Steps)
	}

	before, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}

	options.Resume = true
	options.Resolutions = map[string]string{"delegate": "applied"}
	resumed, err := Run(context.Background(), options)
	var refusal *TypedError
	if !asTyped(err, &refusal) || refusal.Code != "EFFECT_UNKNOWN" || resumed.Verdict != VerdictRefused || resumed.OK {
		t.Errorf("resolving submission as applied must not establish execution: err=%v verdict=%s", err, resumed.Verdict)
	}
	if files, err := filepath.Glob(filepath.Join(options.RunDirRoot, "*", "*", "steps", "check", "stdout.bin")); err != nil || len(files) != 0 {
		t.Errorf("dependent command must not run: err=%v stdout=%v", err, files)
	}
	after, err := os.ReadFile(options.JournalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("refused resume changed the journal")
	}
	verified, err := Verify(VerifyOptions{SpecPath: options.SpecPath, JournalPath: options.JournalPath, RunKey: first.RunKey})
	if err != nil || verified.OK || verified.Attempt != first.Attempt || verified.Verdict != first.Verdict {
		t.Errorf("verify must still see the incomplete first attempt: err=%v ok=%t attempt=%d verdict=%s", err, verified.OK, verified.Attempt, verified.Verdict)
	}
}

func TestInterruptedEKISubmissionCannotBeResolvedAsExecution(t *testing.T) {
	for _, status := range []string{StepRunning, StepUnknown} {
		prior := RunRecord{RunKey: "eki-interrupted", SpecDigest: "same", Verdict: VerdictRunning,
			Steps: []StepRecord{{ID: "delegate", Kind: KindEKI, Status: status}}}
		_, err := decideResume(Spec{}, prior.SpecDigest, prior, Options{Resume: true, Resolutions: map[string]string{"delegate": "applied"}})
		var refusal *TypedError
		if !asTyped(err, &refusal) || refusal.Code != "EFFECT_UNKNOWN" {
			t.Errorf("status %s: an EKI submission is not an execution result: %v", status, err)
		}
	}
}

func TestEKISubmissionFailureIsTypedAndNotSuccess(t *testing.T) {
	server := newEKIStubServer(t, 401, `{"code":"AUTHENTICATION_REQUIRED","detail":"missing"}`)
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "bad")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "delegation-probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "eki-two"},
  "steps": [{"id": "delegate", "kind": "eki", "eki": {"executor": "dev.example.transform", "cpuMillis": 1000, "memoryBytes": 268435456, "wallSeconds": 300, "outputBytesMax": 16777216, "networkBytesMax": 134217728}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict == VerdictComplete || report.Steps[0].Status != StepUnknown {
		t.Fatalf("a 401 admission was not recorded as an unknown effect: %+v", report.Steps[0])
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	_ = joined
}

func TestLiveEKISubmissionAgainstAConfiguredControlPlane(t *testing.T) {
	// Opt-in: the test needs a running eki-control and a token. It is skipped
	// rather than faked when the environment does not configure one.
	controlURL := os.Getenv("EKI_CONTROL_URL")
	token := os.Getenv("EKI_CONTROL_TOKEN")
	if controlURL == "" || token == "" {
		t.Skip("EKI_CONTROL_URL and EKI_CONTROL_TOKEN are not configured")
	}
	submission, err := SubmitEKITask(context.Background(), controlURL, token, EKIRequest{
		Schema:     "eki.task-request/v1",
		Executor:   EKIExecutor{ID: "dev.example.transform"},
		Inputs:     []EKIInput{},
		Parameters: map[string]string{},
		Resources: EKIResources{
			CPUMillis: 1000, MemoryBytes: 268435456, WallTimeSeconds: 300,
			OutputBytesMax: 16777216, NetworkBytesMax: 134217728,
		},
		Reliability: EKIReliability{Retryable: true, Preemptible: true, MaxAttempts: 1, EffectMode: "none"},
	}, "jobflow-live-test-0001")
	if err != nil {
		t.Fatalf("live EKI submission: %v", err)
	}
	if submission.HTTPStatus != 202 || submission.TaskID == "" || submission.Status != "queued" {
		t.Fatalf("the live Control Plane did not answer with an accepted queued Task: %+v", submission)
	}
	if !submission.AcceptanceIsNotExecution {
		t.Fatal("the live admission was promoted to an execution")
	}
}

func TestOperateReportsHistoryAndLockWithoutRunning(t *testing.T) {
	specPath := schedulerSpec(t, `{"kind": "interval", "every": "24h", "timeZone": "Asia/Tokyo", "overlap": "forbid"}`,
		`{"source":"business-date"}`,
		`{"id":"print","kind":"command","program":"go","args":["version"]}`)
	stateDir := filepath.Join(t.TempDir(), "state")
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	lock, held, _, err := AcquireLock(stateDir, "tick:scheduled-probe", 0)
	if err != nil || held {
		t.Fatalf("acquire: %v held=%t", err, held)
	}
	defer lock.Release()
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	report, err := Operate(OperateOptions{SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journal, StateDir: stateDir, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Lock.Present || report.Lock.PID == 0 {
		t.Fatalf("the lock was not observed: %+v", report.Lock)
	}
	if len(report.Runs) != 0 {
		t.Fatalf("operate invented runs: %+v", report.Runs)
	}
	if report.OK == false {
		t.Fatalf("operate failed without running anything: %+v", report.Error)
	}
}

func TestTornFinalJournalLineIsDroppedNotFatal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	valid, err := json.Marshal(RunRecord{SchemaVersion: JournalSchemaVersion, RunKey: "r1",
		SpecID: "s", SpecRevision: "1", Attempt: 1, Verdict: VerdictComplete})
	if err != nil {
		t.Fatal(err)
	}
	content := string(valid) + "\n" + `{"schemaVersion":"` + JournalSchemaVersion + `","runKey":"r2"`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := OpenJournal(path).Records()
	if err != nil {
		t.Fatalf("an intact record before a torn tail was not readable: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("the torn tail was not dropped: %+v", records)
	}
}

func TestIntervalBusinessDateUsesTheScheduleZone(t *testing.T) {
	spec := Spec{
		ID: "interval-zone", Revision: "1",
		RunKey:   RunKeySpec{Source: RunKeyBusinessDate},
		Schedule: &Schedule{Kind: ScheduleInterval, Every: "6h", TimeZone: "Asia/Tokyo"},
	}
	last := time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC) // 2026-01-02 00:00 JST
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)   // 2026-01-02 09:00 JST
	occurrences, _, err := dueOccurrences(spec, &scheduleState{LastDue: last}, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(occurrences) != 1 {
		t.Fatalf("occurrences: %+v", occurrences)
	}
	if occurrences[0].BusinessDate != "2026-01-02" {
		t.Fatalf("the occurrence at 06:00 JST got business date %q (UTC would say 2026-01-01)", occurrences[0].BusinessDate)
	}
}

func TestEKI202WithoutRequiredFieldsIsNotAnAdmission(t *testing.T) {
	server := newEKIStubServer(t, 202, `{}`)
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "token")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "empty-admission",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "empty-one"},
  "steps": [{"id": "delegate", "kind": "eki", "eki": {"executor": "dev.example.transform",
    "cpuMillis": 1000, "memoryBytes": 268435456, "wallSeconds": 300,
    "outputBytesMax": 16777216, "networkBytesMax": 134217728}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict == VerdictComplete || report.Steps[0].Status == StepDelegated {
		t.Fatalf("a 202 without task_id/queued status was recorded as an admission: %+v", report.Steps[0])
	}
}

func TestAFailedOccurrenceIsNotAdvancedAway(t *testing.T) {
	specPath := schedulerSpec(t, `{"kind": "daily", "at": "02:30", "timeZone": "Asia/Tokyo"}`,
		`{"source": "business-date"}`,
		`{"id": "fail", "kind": "command", "program": "go", "args": ["version"]}`)
	stateDir := filepath.Join(t.TempDir(), "state")
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	now := time.Date(2026, 5, 1, 3, 0, 0, 0, time.FixedZone("JST", 9*3600))
	// Make the run fail by replacing the command with one that exits 1.
	body, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.Replace(string(body), `"program": "go", "args": ["version"]`, `"program": "go", "args": ["definitely-not-a-go-command"]`, 1)
	if err := os.WriteFile(specPath, []byte(replaced), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Tick(context.Background(), TickOptions{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"), StateDir: stateDir,
		Now: func() time.Time { return now }, StaleAfter: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.OK || len(report.Runs) != 1 || report.Runs[0].Verdict != VerdictFailed {
		t.Fatalf("a failed tick must report its failed occurrence: %+v", report)
	}
	record, found, err := OpenJournal(journal).LastForRunKey(report.Runs[0].RunKey)
	if err != nil || !found || record.Verdict != VerdictFailed {
		t.Fatalf("the failed occurrence must be recorded: found=%t verdict=%q err=%v", found, record.Verdict, err)
	}
	if _, statErr := os.Stat(filepath.Join(stateDir, "schedule-state.json")); !os.IsNotExist(statErr) {
		t.Fatalf("the schedule state advanced over a failed occurrence (err=%v)", statErr)
	}
}

func TestCronParsingAcceptsTheFiveFieldSubsetAndRefusesOthers(t *testing.T) {
	expression, err := parseCron("*/10 2-4 * JAN-MAR MON-FRI")
	if err != nil {
		t.Fatalf("a supported expression was refused: %v", err)
	}
	mondayTwoTen := time.Date(2026, 1, 5, 2, 10, 0, 0, time.UTC)
	if !expression.matches(mondayTwoTen) {
		t.Fatal("the expression did not match Monday 02:10 in January")
	}
	saturday := time.Date(2026, 1, 10, 2, 10, 0, 0, time.UTC)
	if expression.matches(saturday) {
		t.Fatal("the expression matched Saturday although MON-FRI was declared")
	}
	for _, invalid := range []string{"", "* * * *", "* * * * * *", "60 * * * *", "*/0 * * * *", "5-1 * * * *"} {
		if _, err := parseCron(invalid); err == nil {
			t.Fatalf("invalid expression %q was accepted", invalid)
		}
	}
}

func TestCronScheduleIsDueOnlyAtMatchingMinutes(t *testing.T) {
	spec := Spec{
		ID: "cron-probe", Revision: "1",
		RunKey:   RunKeySpec{Source: RunKeyBusinessDate},
		Schedule: &Schedule{Kind: ScheduleCron, Cron: "*/10 * * * *", TimeZone: "UTC"},
	}
	// 00:05 is not a matching minute: nothing is due and the next is 00:10.
	now := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	due, next, err := dueOccurrences(spec, nil, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("a cron tick at a non-matching minute ran something: %+v", due)
	}
	if next == nil || !next.Equal(time.Date(2026, 1, 1, 0, 10, 0, 0, time.UTC)) {
		t.Fatalf("next due is not 00:10: %v", next)
	}
	// At exactly 00:10 the occurrence is due.
	at := time.Date(2026, 1, 1, 0, 10, 0, 0, time.UTC)
	due, _, err = dueOccurrences(spec, nil, at, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].BusinessDate != "2026-01-01" {
		t.Fatalf("the matching minute was not due: %+v", due)
	}
}

func TestCronCatchUpCollectsEveryMissedMinute(t *testing.T) {
	spec := Spec{
		ID: "cron-probe", Revision: "1",
		RunKey:   RunKeySpec{Source: RunKeyBusinessDate},
		Schedule: &Schedule{Kind: ScheduleCron, Cron: "*/10 * * * *", TimeZone: "UTC", CatchUp: true},
	}
	state := &scheduleState{LastDue: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	now := time.Date(2026, 1, 1, 0, 31, 0, 0, time.UTC)
	due, _, err := dueOccurrences(spec, state, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 3 {
		t.Fatalf("catch-up due: %+v", due)
	}
}

func TestEKISubmissionSendsTheRequiredBodyAndAStableIdempotencyKey(t *testing.T) {
	var capturedBody map[string]any
	var capturedKey string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/tasks" {
			http.NotFound(writer, request)
			return
		}
		capturedKey = request.Header.Get("Idempotency-Key")
		if err := json.NewDecoder(request.Body).Decode(&capturedBody); err != nil {
			t.Errorf("decode the request body: %v", err)
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(202)
		fmt.Fprint(writer, `{"schema":"eki.task-accepted/v1","task_id":"tsk_body","status":"queued","request_fingerprint":"fp"}`)
	}))
	defer server.Close()
	t.Setenv("EKI_CONTROL_URL", server.URL)
	t.Setenv("EKI_CONTROL_TOKEN", "token")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "body-probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "body-one"},
  "steps": [{"id": "delegate", "kind": "eki", "eki": {"executor": "dev.example.transform",
    "cpuMillis": 1000, "memoryBytes": 268435456, "wallSeconds": 300,
    "outputBytesMax": 16777216, "networkBytesMax": 134217728}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	if _, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")}); err != nil {
		t.Fatal(err)
	}
	if capturedBody["schema"] != "eki.task-request/v1" {
		t.Fatalf("request schema: %v", capturedBody["schema"])
	}
	reliability, ok := capturedBody["reliability"].(map[string]any)
	if !ok || reliability["effect_mode"] != "none" {
		t.Fatalf("reliability: %v", capturedBody["reliability"])
	}
	resources, ok := capturedBody["resources"].(map[string]any)
	if !ok || resources["cpu_millis"] == nil || resources["network_bytes_max"] == nil {
		t.Fatalf("resources: %v", capturedBody["resources"])
	}
	if len(capturedKey) < 8 || len(capturedKey) > 128 {
		t.Fatalf("Idempotency-Key %q is outside the contract length", capturedKey)
	}
}

func TestJobflowRunReportIsJSONEncodable(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journal, RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(report); err != nil {
		t.Fatalf("the report is not JSON encodable: %v", err)
	}
}
