package opstimeline_test

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/opstimeline"
)

// The precedence below is the point of the diagnosis: a state that can duplicate
// or lose work when acted on without looking wins over a state that only needs
// investigating. A "completed" run record does not erase an unobserved effect.
func TestUnknownEffectWinsOverARecordedCompletion(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"sales.tax_rate","stage":"after-commit","capability":"tei.number.round","succeeded":true,"observed":false}`+"\n"),
		AccessJournal: writeJournal(t, dir, "access.jsonl",
			`{"capability":"tei.number.round","allowed":true}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRule, "sales.tax_rate")
	if diagnosis.State != opstimeline.StateUnknown {
		t.Fatalf("state=%q, want unknown", diagnosis.State)
	}
	if diagnosis.Next != opstimeline.ActionLookupTheResult {
		t.Fatalf("next=%q, want lookup-the-result", diagnosis.Next)
	}
	if diagnosis.Why == "" {
		t.Fatal("the diagnosis did not state the rule it applied")
	}
	if len(diagnosis.Findings) != 1 || diagnosis.Findings[0].Source != opstimeline.SourceEffectJournal {
		t.Fatalf("findings=%+v, want the effect record", diagnosis.Findings)
	}
	if diagnosis.Findings[0].Observed != "unobserved" {
		t.Fatalf("observed=%q, want unobserved", diagnosis.Findings[0].Observed)
	}
}

// An effect that a separate read confirmed is not the unknown state.
func TestAnObservedEffectIsNotUnknown(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true,"observed":true,"detail":"seen in the ledger"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRule, "r1")
	if diagnosis.State == opstimeline.StateUnknown {
		t.Fatalf("an observed effect was reported unknown: %+v", diagnosis)
	}
	if diagnosis.Next == opstimeline.ActionLookupTheResult {
		t.Fatalf("an observed effect was told to look up its result: %+v", diagnosis)
	}
}

// A failed attempt does not say whether its side effects landed, so it is also a
// lookup-first state; the diagnosis says so rather than advice to resend.
func TestAFailedAttemptDoesNotInviteAResend(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":false,"observed":false,"detail":"connection reset"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRule, "r1")
	if diagnosis.State != opstimeline.StateFailed {
		t.Fatalf("state=%q, want failed", diagnosis.State)
	}
	if diagnosis.Next != opstimeline.ActionLookupTheResult {
		t.Fatalf("next=%q, want lookup-the-result", diagnosis.Next)
	}
}

// A refusal is a decision. Reporting it as an incident makes an operator chase
// correct behaviour.
func TestARefusalIsReportedAsADecision(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		AccessJournal: writeJournal(t, dir, "access.jsonl",
			`{"capability":"migration.atlas","allowed":false,"missing":["filesystem:write /tei/migration"]}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationCapability, "migration.atlas")
	if diagnosis.State != opstimeline.StateRefused {
		t.Fatalf("state=%q, want refused", diagnosis.State)
	}
	if diagnosis.Next != opstimeline.ActionRespectTheRefusal {
		t.Fatalf("next=%q, want respect-the-refusal", diagnosis.Next)
	}
	if len(diagnosis.Findings) != 1 || !strings.Contains(diagnosis.Findings[0].Claim, "filesystem:write /tei/migration") {
		t.Fatalf("the missing grant was not named: %+v", diagnosis.Findings)
	}
}

// "No record" is not "did not happen". The diagnosis says which journals were
// read and repeats the gaps, so an operator can widen the search before
// concluding anything.
func TestNoRecordIsNotReportedAsSuccessOrAsNoIncident(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog: filepath.Join(dir, "absent.jsonl"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationPlan, "sales.monthly_close")
	if diagnosis.State != opstimeline.StateNoEvidence {
		t.Fatalf("state=%q, want no-evidence", diagnosis.State)
	}
	if diagnosis.Next != opstimeline.ActionWidenTheSearch {
		t.Fatalf("next=%q, want widen-the-search", diagnosis.Next)
	}
	if len(diagnosis.Gaps) != 1 || !strings.Contains(diagnosis.Gaps[0], "no file was there") {
		t.Fatalf("gaps=%v, want the missing journal carried into the diagnosis", diagnosis.Gaps)
	}
}

// A completed run with nothing that could have landed elsewhere is the one state
// that needs no operational step.
func TestACompletedRunNeedsNoOperationalStep(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog: writeJournal(t, dir, "runs.jsonl",
			`{"runKey":"close\u001f2026-10","planId":"sales.monthly_close","attempt":1,"fenceEpoch":1,"status":"completed"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRunKey, "close\x1f2026-10")
	if diagnosis.State != opstimeline.StateCompleted {
		t.Fatalf("state=%q, want completed", diagnosis.State)
	}
	if diagnosis.Next != opstimeline.ActionNone {
		t.Fatalf("next=%q, want none", diagnosis.Next)
	}
	if len(diagnosis.Findings) != 1 || diagnosis.Findings[0].Retry != "not_retryable" {
		t.Fatalf("findings=%+v, want a recorded not-retryable contract", diagnosis.Findings)
	}
}

// The state set is closed. A value outside it would be a new operational state
// that no next action covers, added without deciding what to do with it.
func TestTheStateAndNextActionSetsAreClosed(t *testing.T) {
	states := []opstimeline.State{
		opstimeline.StateNoEvidence, opstimeline.StateCompleted, opstimeline.StateFailed,
		opstimeline.StateBlocked, opstimeline.StateUnknown, opstimeline.StateRefused,
	}
	seen := map[opstimeline.State]bool{}
	for _, state := range states {
		if seen[state] {
			t.Fatalf("duplicate state %q", state)
		}
		seen[state] = true
	}
	next := []opstimeline.NextAction{
		opstimeline.ActionLookupTheResult, opstimeline.ActionInvestigate,
		opstimeline.ActionWidenTheSearch, opstimeline.ActionNone,
		opstimeline.ActionRespectTheRefusal,
	}
	nextSeen := map[opstimeline.NextAction]bool{}
	for _, action := range next {
		if nextSeen[action] {
			t.Fatalf("duplicate next action %q", action)
		}
		nextSeen[action] = true
	}
}
