package etlbatchslice_test

import (
	"path/filepath"
	"testing"

	"tei/internal/runlog"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The journal bridge is the half W7 needs beyond the pure decision: a real
// runlog.File read into the ETL decision's shape. These tests use the real file
// so the round trip from "an attempt recorded this" to "the resume decision
// refuses it" is measured rather than assumed.

// aRequest builds a request whose attempt would use the given versions.
func aRequest(plan, source string) etlbatchslice.ResumeRequest {
	return etlbatchslice.ResumeRequest{
		Class:              etlbatchslice.ClassPureConversion,
		Version:            etlbatchslice.Version{Plan: plan, Source: source},
		Attempt:            1,
		FenceEpoch:         1,
		RecordedAttempt:    1,
		RecordedFenceEpoch: 1,
	}
}

// A record the journal holds is read into the decision, and matching revisions
// resume from it.
func TestTheBridgeReadsARealJournalAndResumes(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	const runKey = "etl.first-slice\x1fkey"
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "etl.first-slice",
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		Steps:          []string{"read"},
		PlanRevision:   "plan-v1",
		SourceRevision: "source-A",
	}); err != nil {
		t.Fatalf("append: %v", err)
	}

	decision, err := etlbatchslice.DecideResumeFromJournal(journal, runKey, aRequest("plan-v1", "source-A"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%s, want resume; reason=%s", decision.Action, decision.Reason)
	}
	if decision.Attempt != 2 || decision.FenceEpoch != 2 {
		t.Fatalf("attempt/fence=%d/%d, want 2/2", decision.Attempt, decision.FenceEpoch)
	}
}

// The bridge fills the recorded fields from the journal, so a caller does not
// have to, and a stale source after the write refuses the resume.
func TestTheBridgeRefusesAChangedSource(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	const runKey = "etl.first-slice\x1fkey"
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "etl.first-slice",
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		PlanRevision: "plan-v1", SourceRevision: "source-A",
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	decision, err := etlbatchslice.DecideResumeFromJournal(journal, runKey, aRequest("plan-v1", "source-B"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse after the source changed", decision.Action)
	}
	if !contains(decision.FailedConditions, etlbatchslice.ConditionSourceRevision) {
		t.Fatalf("failedConditions=%v does not name the source revision", decision.FailedConditions)
	}
}

// A record written before the run log kept revisions carries none, so the bridge
// reports no recorded version and the decision refuses rather than authorizing.
func TestTheBridgeTreatsAnOldRecordAsUnrecorded(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	const runKey = "etl.first-slice\x1fkey"
	// No PlanRevision and no SourceRevision: the shape an older writer produced.
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "etl.first-slice",
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	if version := etlbatchslice.JournalVersion(runlog.Record{}); version != nil {
		t.Fatalf("an empty record produced a version: %+v", version)
	}
	decision, err := etlbatchslice.DecideResumeFromJournal(journal, runKey, aRequest("plan-v1", "source-A"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse: the record does not say what it read", decision.Action)
	}
	if !contains(decision.FailedConditions, etlbatchslice.ConditionSourceRevision) {
		t.Fatalf("failedConditions=%v does not name the missing source revision", decision.FailedConditions)
	}
}

// A run key the journal has never seen starts, and the bridge reports it as a
// start rather than a refusal.
func TestTheBridgeStartsAnUnknownRun(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	decision, err := etlbatchslice.DecideResumeFromJournal(journal, "etl.first-slice\x1fnew", aRequest("plan-v1", "source-A"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Start {
		t.Fatalf("action=%s, want start", decision.Action)
	}
}

// A journal that cannot be read is an error, not "no checkpoint". Treating a
// read failure as "nothing ran" would start a second attempt over an unknown
// first one.
func TestTheBridgeReportsAnUnreadableJournalAsAnError(t *testing.T) {
	// A directory where a file is expected: reading it fails.
	journal := runlog.File{Path: t.TempDir()}
	if _, err := etlbatchslice.DecideResumeFromJournal(journal, "run-key", aRequest("plan-v1", "source-A")); err == nil {
		t.Fatal("an unreadable journal produced a decision instead of an error")
	}
}

// The bridge does not invent the two Version fields the run log does not store.
// A caller that needs the input digest or the output generation compares them
// itself; the bridge must not report them as matching.
func TestTheBridgeDoesNotInventUnstoredVersions(t *testing.T) {
	version := etlbatchslice.JournalVersion(runlog.Record{
		PlanRevision: "plan-v1", SourceRevision: "source-A",
	})
	if version == nil {
		t.Fatal("a record with revisions produced no version")
	}
	if version.Plan != "plan-v1" || version.Source != "source-A" {
		t.Fatalf("version=%+v, want plan-v1/source-A", version)
	}
	if version.Input != "" || version.Output != "" {
		t.Fatalf("the bridge invented an unstored version field: %+v", version)
	}
}

// A record whose earlier attempt left a step unresolved carries the recovery
// rule's durable state, and the bridge reads it into the decision. The class
// the caller claims does not unsay it: the recovery rule
// (internal/execution.RunPlan's recovery, runlog.Record.Unresolved) stops the
// next attempt until a lookup answers, and this decision repeats that stop
// instead of bypassing it (#4411 W7 acceptance).
func TestTheBridgeCarriesUnresolvedStepsIntoTheDecision(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	const runKey = "etl.first-slice\x1fkey"
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "etl.first-slice",
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		PlanRevision:   "plan-v1",
		SourceRevision: "source-A",
		// The recovery rule wrote this list: the earlier attempt ended without
		// saying whether the step's effect was applied.
		Unresolved: []string{"etl.send_notice"},
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	decision, err := etlbatchslice.DecideResumeFromJournal(journal, runKey, aRequest("plan-v1", "source-A"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse while the recorded attempt left a step unresolved", decision.Action)
	}
	if !decision.LookupRequired {
		t.Fatal("lookupRequired=false; the unresolved step must be looked up first")
	}
	if !contains(decision.FailedConditions, etlbatchslice.ConditionUnresolvedSteps) {
		t.Fatalf("failedConditions=%v does not name the unresolved steps", decision.FailedConditions)
	}
}

// A granted resume over a real journal names the conditions the decision did
// not compare: the journal's revision columns carry the plan and source
// revisions, not the input digest or the output generation, so the decision
// grants the resume on what it compared and reports the rest.
func TestTheBridgeNamesTheConditionsItDidNotCompare(t *testing.T) {
	journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
	const runKey = "etl.first-slice\x1fkey"
	if err := journal.Append(runlog.Record{
		RunKey: runKey, PlanID: "etl.first-slice",
		Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
		PlanRevision:   "plan-v1",
		SourceRevision: "source-A",
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	decision, err := etlbatchslice.DecideResumeFromJournal(journal, runKey, aRequest("plan-v1", "source-A"))
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%s, want resume; reason=%s", decision.Action, decision.Reason)
	}
	if !contains(decision.NotCompared, etlbatchslice.ConditionInputDigest) ||
		!contains(decision.NotCompared, etlbatchslice.ConditionOutputVersion) {
		t.Fatalf("notCompared=%v does not name the unstored conditions", decision.NotCompared)
	}
	// The not-compared conditions are not failures: the refusal list must stay
	// free of them.
	for _, condition := range decision.NotCompared {
		if contains(decision.FailedConditions, condition) {
			t.Fatalf("the not-compared condition %q was also reported as a failure", condition)
		}
	}
}
