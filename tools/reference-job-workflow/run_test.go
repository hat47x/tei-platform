package jobflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exampleDir(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "examples", "etl-first-slice"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "workspace")); err != nil {
		t.Fatalf("the example workspace is not where the test expects it: %v", err)
	}
	return path
}

func etlSpec(t *testing.T) string {
	t.Helper()
	base := exampleDir(t)
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "orders-etl",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "run-one"},
  "steps": [
    {
      "id": "summary",
      "kind": "etl",
      "workspace": %q,
      "input": %q,
      "rates": %q,
      "expected": %q,
      "rateBaseCurrency": "JPY",
      "rateFiscalYear": 2026,
      "rateMonth": 4,
      "outDir": "{{runDir}}/etl",
      "outputs": [{"name": "summary", "path": "{{runDir}}/etl/order-summary.tsv"}]
    }
  ]
}`, filepath.Join(base, "workspace"), filepath.Join(base, "input", "orders.tsv"),
		filepath.Join(base, "input", "rates.tsv"), filepath.Join(base, "expected", "order-summary.tsv"))
	directory := t.TempDir()
	return writeSpec(t, directory, "spec.json", body)
}

func TestRunETLPublishesAndMatchesTheIndependentExpected(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs"),
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Verdict != VerdictComplete {
		t.Fatalf("verdict %s, want complete (error: %s)", report.Verdict, report.Error)
	}
	if len(report.Steps) != 1 || report.Steps[0].Status != StepSucceeded {
		t.Fatalf("steps are not the expected single succeeded step: %+v", report.Steps)
	}
	if len(report.Outputs) != 1 || report.Outputs[0].Bytes != 99 {
		t.Fatalf("the published summary was not observed: %+v", report.Outputs)
	}
	// The runner re-read the slice's publication and compared it with the
	// handwritten expected file; both facts must be in the step's diagnostics.
	foundExpected := false
	for _, diagnostic := range report.Steps[0].Diagnostics {
		if diagnostic == "matches-independent-expected:true" {
			foundExpected = true
		}
	}
	if !foundExpected {
		t.Fatalf("the independent expected comparison is not in the diagnostics: %v", report.Steps[0].Diagnostics)
	}
}

func TestACompletedRunIsRefusedOnResumeAndNotRerun(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	options := Options{SpecPath: specPath, BaseDir: filepath.Dir(specPath), JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs")}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("first run: %v", err)
	}
	resumed := options
	resumed.Resume = true
	report, err := Run(context.Background(), resumed)
	if err == nil {
		t.Fatal("a completed run was resumed")
	}
	if report.Verdict != VerdictRefused {
		t.Fatalf("verdict %s, want refused", report.Verdict)
	}
	if !strings.Contains(report.Error, "already complete") {
		t.Fatalf("the refusal does not say the run is complete: %s", report.Error)
	}
}

func TestVerifyDetectsTamperedOutput(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journal, RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Outputs) != 1 {
		t.Fatalf("expected one output, got %+v", report.Outputs)
	}
	// A verifier that only re-read the journal would still say "unchanged".
	// Rewriting the output is what separates a real re-observation from a
	// copied claim.
	if err := os.WriteFile(report.Outputs[0].Path, []byte("customer\tquantity\tamount_jpy\nx\t1\t2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(VerifyOptions{SpecPath: specPath, JournalPath: journal, RunKey: "run-one",
		BaseDir: filepath.Dir(specPath)})
	if err != nil {
		t.Fatal(err)
	}
	if verified.OK {
		t.Fatal("verify reported ok after the output bytes changed")
	}
	joined := strings.Join(verified.Problems, " ")
	if !strings.Contains(joined, "changed") {
		t.Fatalf("verify did not name the changed output: %v", verified.Problems)
	}
	if !strings.Contains(joined, "publication") {
		t.Fatalf("verify did not re-read the publication: %v", verified.Problems)
	}
}

func TestVerifyReportsCleanPublication(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	if _, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journal, RunDirRoot: filepath.Join(t.TempDir(), "runs")}); err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(VerifyOptions{SpecPath: specPath, JournalPath: journal, RunKey: "run-one",
		BaseDir: filepath.Dir(specPath)})
	if err != nil {
		t.Fatal(err)
	}
	if !verified.OK {
		t.Fatalf("a clean run did not verify: %v", verified.Problems)
	}
	if len(verified.Checks) < 4 {
		t.Fatalf("verify did not report the separate checks: %+v", verified.Checks)
	}
}

func TestResumeRefusesAChangedDefinition(t *testing.T) {
	prior := RunRecord{
		SchemaVersion: JournalSchemaVersion, RunKey: "run-one", SpecID: "orders-etl",
		SpecRevision: "1", SpecDigest: "sha256:old", Attempt: 1, Verdict: VerdictFailed,
		Steps: []StepRecord{{ID: "summary", Kind: KindETL, Status: StepFailed}},
	}
	_, err := decideResume(Spec{}, "sha256:new", prior, Options{Resume: true})
	if err == nil || !strings.Contains(err.Error(), "changed definition") {
		t.Fatalf("the refusal does not name the definition change: %v", err)
	}
}

// TestJobflowCommandHelper is the child process of the command-step tests. It
// exits 0 only when the marker file exists, so the first attempt fails without
// applying anything and the resumed attempt succeeds.
func TestJobflowCommandHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_HELPER") != "1" {
		t.Skip("helper process")
	}
	marker := os.Getenv("JOBFLOW_HELPER_MARKER")
	if _, err := os.Stat(marker); err != nil {
		fmt.Fprintln(os.Stderr, "marker absent")
		os.Exit(1)
	}
	fmt.Println("helper-ok")
	os.Exit(0)
}

func TestACrashRunningRecordIsNotRerunAsIfItNeverRan(t *testing.T) {
	// A crash between the step's effect and the next journal record leaves
	// status "running". Resuming must treat that as an unknown effect, not
	// silently run the command again.
	prior := RunRecord{
		SchemaVersion: JournalSchemaVersion, RunKey: "crash-one", SpecID: "flaky-command",
		SpecRevision: "1", SpecDigest: "sha256:same", Attempt: 1, Verdict: VerdictRunning,
		Steps: []StepRecord{{ID: "flaky", Kind: KindCommand, Status: StepRunning}},
	}
	_, err := decideResume(Spec{ID: "flaky-command", Revision: "1"}, "sha256:same", prior, Options{Resume: true})
	if err == nil || !strings.Contains(err.Error(), "look each one up") {
		t.Fatalf("a running command step was resumed without a lookup: %v", err)
	}
	// A pure-conversion step is safe to rerun, so the same record does not
	// block an ETL step.
	prior.Steps[0].Kind = KindETL
	returned, err := decideResume(Spec{ID: "etl", Revision: "1"}, "sha256:same", prior, Options{Resume: true})
	if err != nil {
		t.Fatalf("an ETL running step was blocked: %v", err)
	}
	if !returned.restart["flaky"] {
		t.Fatal("the ETL running step was not marked for safe restart")
	}
}

func TestLockReleaseRemovesTheLockItTook(t *testing.T) {
	stateDir := t.TempDir()
	lock, held, _, err := AcquireLock(stateDir, "tick:release", 0)
	if err != nil || held {
		t.Fatalf("acquire: %v held=%t", err, held)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	second, held, stale, err := AcquireLock(stateDir, "tick:release", 0)
	if err != nil || held || stale {
		t.Fatalf("the released lock was not available again: err=%v held=%t stale=%t", err, held, stale)
	}
	second.Release()
}

func TestTEIStepUsesTheConfiguredBinaryAndArguments(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "marker.txt")
	if err := os.WriteFile(marker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "tei-step-probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "tei-one"},
  "steps": [
    {"id": "call-tei", "kind": "tei",
     "args": ["-test.run=TestJobflowCommandHelper"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}
  ]
}`, marker)
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs"),
		TeiBinary: os.Args[0]})
	if err != nil {
		t.Fatalf("tei step: %v", err)
	}
	if report.Verdict != VerdictComplete || report.Steps[0].Status != StepSucceeded {
		t.Fatalf("the tei step did not succeed: %+v", report.Steps[0])
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	if !strings.Contains(joined, "program:"+os.Args[0]) {
		t.Fatalf("the configured tei binary was not used: %s", joined)
	}
}

func TestResolutionAppliedIsUsableAndDoesNotRerun(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "marker.txt")
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "resolved-command",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "resolved-one"},
  "steps": [
    {"id": "once", "kind": "command", "program": %q,
     "args": ["-test.run=TestJobflowCommandHelper"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}
  ]
}`, os.Args[0], marker)
	specPath := writeSpec(t, directory, "spec.json", body)
	options := Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")}
	first, err := Run(context.Background(), options)
	if err != nil || first.Verdict == VerdictComplete {
		t.Fatalf("setup run: err=%v verdict=%s", err, first.Verdict)
	}
	// The helper would fail again; if the runner reruns it the verdict stays
	// failed. "applied" must be carried, not re-executed.
	withApplied := options
	withApplied.Resume = true
	withApplied.Resolutions = map[string]string{"once": "applied"}
	report, err := Run(context.Background(), withApplied)
	if err != nil {
		t.Fatalf("resume applied: %v", err)
	}
	if report.Verdict != VerdictComplete {
		t.Fatalf("applied resolution did not complete the run: %s / %+v", report.Error, report.Steps)
	}
	if report.Steps[0].Detail != "resolved-applied" {
		t.Fatalf("the step was not carried as resolved-applied: %+v", report.Steps[0])
	}
	if report.Steps[0].EffectState != "resolved-applied" {
		t.Fatalf("the carried effect state still blocks a later resume: %+v", report.Steps[0])
	}
}

func TestRunLockRefusesASecondAttempt(t *testing.T) {
	specPath := etlSpec(t)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	lock, held, _, err := AcquireLockFile(journal+".run.lock", "run-one", 0)
	if err != nil || held {
		t.Fatalf("acquire run lock: %v held=%t", err, held)
	}
	defer lock.Release()
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: filepath.Dir(specPath),
		JournalPath: journal, RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err == nil || !strings.Contains(report.Error, "already running") {
		t.Fatalf("a run continued while the run lock was held: %v / %s", err, report.Error)
	}
}

func TestMaxDurationIsEnforced(t *testing.T) {
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "bounded",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "bounded-one"},
  "limits": {"maxDuration": "1ns"},
  "steps": [{"id": "slow", "kind": "command", "program": "go", "args": ["version"]}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	report, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"), RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil {
		t.Fatalf("bounded run: %v", err)
	}
	if report.Verdict == VerdictComplete {
		t.Fatal("limits.maxDuration 1ns did not stop the run")
	}
}

func TestVerifyRefusesAFailedAttempt(t *testing.T) {
	directory := t.TempDir()
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "failed-probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "failed-one"},
  "steps": [{"id": "fail", "kind": "command", "program": %q,
    "args": ["-test.run=TestJobflowCommandHelper"],
    "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}]
}`, os.Args[0], filepath.Join(directory, "absent-marker"))
	specPath := writeSpec(t, directory, "spec.json", body)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	first, err := Run(context.Background(), Options{SpecPath: specPath, BaseDir: directory,
		JournalPath: journal, RunDirRoot: filepath.Join(t.TempDir(), "runs")})
	if err != nil || first.Verdict == VerdictComplete {
		t.Fatalf("setup: err=%v verdict=%s", err, first.Verdict)
	}
	// A failed attempt cannot be made "ok" by rewriting its record to failed
	// with outputs that happen to match; the verifier checks the verdict.
	verified, err := Verify(VerifyOptions{SpecPath: specPath, JournalPath: journal, RunKey: "failed-one",
		BaseDir: directory})
	if err != nil {
		t.Fatal(err)
	}
	if verified.OK {
		t.Fatal("verify reported ok for a failed attempt")
	}
}

func TestUnknownEffectBlocksResumeUntilResolved(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "marker.txt")
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "flaky-command",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "flaky-one"},
  "steps": [
    {"id": "flaky", "kind": "command", "program": %q,
     "args": ["-test.run=TestJobflowCommandHelper"],
     "env": {"JOBFLOW_HELPER": "1", "JOBFLOW_HELPER_MARKER": %q}}
  ]
}`, os.Args[0], marker)
	specPath := writeSpec(t, directory, "spec.json", body)
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	options := Options{SpecPath: specPath, BaseDir: directory, JournalPath: journal,
		RunDirRoot: filepath.Join(t.TempDir(), "runs")}
	first, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.Verdict == VerdictComplete {
		t.Fatal("a command that exited 1 was reported complete")
	}
	// The effect of a non-zero command is unknown, so a resume without a
	// lookup must refuse; a lookup of "not-applied" lets it try again.
	resumed := options
	resumed.Resume = true
	resumeReport, err := Run(context.Background(), resumed)
	if err == nil || !strings.Contains(resumeReport.Error, "look each one up") {
		t.Fatalf("resume without a lookup did not refuse the unknown effect: %v / %s", err, resumeReport.Error)
	}
	if err := os.WriteFile(marker, []byte("now exists"), 0o644); err != nil {
		t.Fatal(err)
	}
	withResolution := options
	withResolution.Resume = true
	withResolution.Resolutions = map[string]string{"flaky": "not-applied"}
	report, err := Run(context.Background(), withResolution)
	if err != nil {
		t.Fatalf("resume with a resolution: %v", err)
	}
	if report.Verdict != VerdictComplete {
		t.Fatalf("resumed verdict %s, want complete (%s)", report.Verdict, report.Error)
	}
	if len(report.Steps) != 1 || report.Steps[0].Status != StepSucceeded {
		t.Fatalf("the resolved step did not succeed: %+v", report.Steps)
	}
}
