package opstimeline_test

import (
	"strings"
	"testing"

	"tei/internal/opstimeline"
)

// These journals carry no time. When two records support different states, the
// diagnosis reports the state an operator must act on first and names the other
// as also-supported, so a reader does not mistake the winner for the only fact.
func TestDisagreeingRecordsAreBothReported(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true,"observed":false}`+"\n"),
		AccessJournal: writeJournal(t, dir, "access.jsonl",
			`{"capability":"c1","allowed":false}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationCapability, "c1")
	if diagnosis.State != opstimeline.StateUnknown {
		t.Fatalf("state=%q, want unknown to win over the refusal", diagnosis.State)
	}
	if len(diagnosis.Also) != 1 || diagnosis.Also[0] != opstimeline.StateRefused {
		t.Fatalf("also=%v, want the refusal reported as also supported", diagnosis.Also)
	}
}

// When every record agrees there is nothing to report as also-supported, and an
// empty list stays out of the JSON rather than appearing as a false difference.
func TestAgreeingRecordsDoNotReportAnAlsoState(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		EffectJournal: writeJournal(t, dir, "effects.jsonl",
			`{"ruleId":"r1","stage":"after-commit","capability":"c1","succeeded":true,"observed":false}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRule, "r1")
	if len(diagnosis.Also) != 0 {
		t.Fatalf("also=%v, want none when the records agree", diagnosis.Also)
	}
}

// A blocked run has no effect to look up, so the next action is to read the
// precondition rather than to go looking for a result that cannot exist.
func TestABlockedRunIsInvestigatedNotLookedUp(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog: writeJournal(t, dir, "runs.jsonl",
			`{"runKey":"k","planId":"p","attempt":1,"fenceEpoch":1,"status":"blocked"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRunKey, "k")
	if diagnosis.State != opstimeline.StateBlocked || diagnosis.Next != opstimeline.ActionInvestigate {
		t.Fatalf("diagnosis=%+v, want blocked/investigate", diagnosis)
	}
	if len(diagnosis.Findings) != 1 || diagnosis.Findings[0].Retry != "not_retryable" {
		t.Fatalf("findings=%+v, want a blocked run recorded as not retryable", diagnosis.Findings)
	}
}

// The diagnosis must not claim success from a run that is still running: the
// running status supports none of the states it reports.
func TestARunningAttemptIsNotReportedAsCompleted(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog: writeJournal(t, dir, "runs.jsonl",
			`{"runKey":"k","planId":"p","attempt":1,"fenceEpoch":1,"status":"running"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRunKey, "k")
	if diagnosis.State == opstimeline.StateCompleted {
		t.Fatalf("a running attempt was reported completed: %+v", diagnosis)
	}
	if diagnosis.Next == opstimeline.ActionNone {
		t.Fatalf("a running attempt was told that no step follows: %+v", diagnosis)
	}
	// The record is still a finding: what was recorded is that the attempt is
	// running, and that is not nothing.
	if len(diagnosis.Findings) != 1 || !strings.Contains(diagnosis.Findings[0].Claim, "running") {
		t.Fatalf("findings=%+v, want the running record", diagnosis.Findings)
	}
}

// A grant issuance on its own establishes no operational state; it is a finding
// that an operator can read, and the diagnosis says it establishes none of the
// states rather than inventing one.
func TestAnIssuanceAloneEstablishesNoState(t *testing.T) {
	dir := t.TempDir()
	timeline, err := opstimeline.Read(opstimeline.Paths{
		IssueLog: writeJournal(t, dir, "issues.jsonl",
			`{"runKey":"k","issuer":"owner-a","capability":"cap.a","permission":{"kind":"filesystem","access":"write","scope":"/tei/migration"},"basis":"the rollout needs the workdir"}`+"\n"),
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationRunKey, "k")
	if diagnosis.State != opstimeline.StateNoEvidence {
		t.Fatalf("state=%q, want no-evidence (an issuance is not an outcome)", diagnosis.State)
	}
	if len(diagnosis.Findings) != 1 || !strings.Contains(diagnosis.Findings[0].Claim, "the rollout needs the workdir") {
		t.Fatalf("findings=%+v, want the issuance and its basis", diagnosis.Findings)
	}
}

// An access record that cannot be read establishes neither an allowance nor a
// refusal. Folding it into either is the same mistake as treating a missing
// journal as an empty one: a read failure becomes a clean check.
func TestAnUnreadableAccessRecordIsNotReadAsNoRefusal(t *testing.T) {
	dir := t.TempDir()
	// The first line is valid JSON but not an access record: `allowed` is a
	// string where the record expects a bool. The read stops there, and the
	// diagnosis must say the answer is short rather than call the check clean.
	path := writeJournal(t, dir, "access.jsonl",
		`{"capability":"cap.a","allowed":"yes"}`+"\n"+
			`{"capability":"cap.a","allowed":false}`+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{AccessJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationCapability, "cap.a")
	// The state must not be "refused" from a record that was never read, and must
	// not be "completed" from an unreadable one either.
	if diagnosis.State == opstimeline.StateRefused {
		t.Fatalf("a refusal was reported from a record that was not read: %+v", diagnosis)
	}
	// The unreadable record is named as a gap in the answer, not hidden.
	if !strings.Contains(strings.Join(diagnosis.Gaps, "|"), "access-journal") {
		t.Fatalf("gaps=%v do not name the access journal", diagnosis.Gaps)
	}
}

// A readable refusal alongside an allowance wins: a refusal is the answer an
// operator must respect, and one allowance does not cancel it.
func TestARefusalWinsOverAnAllowance(t *testing.T) {
	dir := t.TempDir()
	path := writeJournal(t, dir, "access.jsonl",
		`{"capability":"cap.a","allowed":true}`+"\n"+
			`{"capability":"cap.a","allowed":false}`+"\n")
	timeline, err := opstimeline.Read(opstimeline.Paths{AccessJournal: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationCapability, "cap.a")
	if len(diagnosis.Findings) != 2 {
		t.Fatalf("findings=%+v, want both records", diagnosis.Findings)
	}
	if diagnosis.State != opstimeline.StateRefused {
		t.Fatalf("state=%q, want refused when a refusal is recorded", diagnosis.State)
	}
}
