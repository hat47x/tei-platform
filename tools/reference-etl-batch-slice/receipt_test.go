package etlbatchslice

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
)

// lookupFromAnswersは、固定の答えからEffectLookupを組み立てる。答えに無いstepは
// unknownを返す——照会が答えられないときの正しい振る舞いである。
func lookupFromAnswers(answers map[string]EffectObservation) EffectLookup {
	return func(step string) EffectObservation {
		if observation, ok := answers[step]; ok {
			return observation
		}
		return EffectObservation{State: ObservationUnknown, Source: "no answer"}
	}
}

func unresolvedRequest(class ResumeClass, steps ...string) ResumeRequest {
	return ResumeRequest{
		Class:              class,
		RunKey:             "run-1",
		Found:              true,
		RecordedRunKey:     "run-1",
		RecordedStatus:     runlog.Running,
		RecordedAttempt:    1,
		RecordedFenceEpoch: 1,
		Attempt:            1,
		FenceEpoch:         1,
		RecordedVersion:    &Version{Plan: "p1", Source: "s1"},
		Version:            Version{Plan: "p1", Source: "s1"},
		RecordedUnresolved: steps,
	}
}

func observation(state, source string) EffectObservation {
	return EffectObservation{State: state, Source: source}
}

// 純粋変換のUnresolved stepが「not-applied」と観測されたとき、runはresumeできる。
// 再実行は同じ出力を作るので、観測された効果の状態は受理の理由に載る。
func TestReceiptLookupNotAppliedResumesAPureConversion(t *testing.T) {
	req := unresolvedRequest(ClassPureConversion, "step-transform")
	lookup := lookupFromAnswers(map[string]EffectObservation{
		"step-transform": observation(ObservationNotApplied, "the published output is absent"),
	})
	decision := DecideResumeWithLookup(req, lookup)
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q; not-appliedと観測された純粋変換はresumeできる: %+v", decision.Action, decision)
	}
	if decision.EffectState != EffectReported {
		t.Fatalf("effectState=%q; 観測の答えはEffectReportedとして載る: %+v", decision.EffectState, decision)
	}
	if !strings.Contains(decision.Reason, "step-transform=not-applied") {
		t.Fatalf("reason does not name the observation: %s", decision.Reason)
	}
}

// 純粋変換で「applied」と観測されたときもresumeできる。両級は繰り返しても
// 終端状態が変わらない（級の定義そのもの）。観測は受理の理由に載る。
func TestReceiptLookupAppliedAlsoResumesAPureConversion(t *testing.T) {
	req := unresolvedRequest(ClassPureConversion, "step-transform")
	lookup := lookupFromAnswers(map[string]EffectObservation{
		"step-transform": observation(ObservationApplied, "the published output exists with the recorded digest"),
	})
	decision := DecideResumeWithLookup(req, lookup)
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q; appliedでも両級は繰り返し安全: %+v", decision.Action, decision)
	}
	if decision.EffectState != EffectReported {
		t.Fatalf("effectState=%q: %+v", decision.EffectState, decision)
	}
}

// 冪等な書込みのUnresolved stepも、観測で解決されればresumeできる。
func TestReceiptLookupResumesAnIdempotentWrite(t *testing.T) {
	req := unresolvedRequest(ClassIdempotentWrite, "step-write")
	lookup := lookupFromAnswers(map[string]EffectObservation{
		"step-write": observation(ObservationNotApplied, "the slice row is absent"),
	})
	decision := DecideResumeWithLookup(req, lookup)
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q: %+v", decision.Action, decision)
	}
	if decision.EffectState != EffectReported {
		t.Fatalf("effectState=%q: %+v", decision.EffectState, decision)
	}
}

// 照会がunknownを返したとき、それを成功/失敗へ丸めず拒否する（N-07）。
func TestReceiptLookupUnknownIsNeverRounded(t *testing.T) {
	req := unresolvedRequest(ClassPureConversion, "step-transform")
	lookup := lookupFromAnswers(map[string]EffectObservation{
		"step-transform": observation(ObservationUnknown, "the external system is unreachable"),
	})
	decision := DecideResumeWithLookup(req, lookup)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%q; unknownは丸められない（N-07）: %+v", decision.Action, decision)
	}
	if decision.EffectState != EffectNotObservable {
		t.Fatalf("effectState=%q; unknownのまま: %+v", decision.EffectState, decision)
	}
	if !strings.Contains(decision.Reason, "step-transform") {
		t.Fatalf("reason does not name the step: %s", decision.Reason)
	}
}

// 負例: 外部作用級・Commit結果不明級は、lookupが供給されても照会しない。
// receiptの正本は外部（#1174）にあり、このsliceは観測を持たない。
func TestReceiptLookupIsNeverLocalForTheExternalClasses(t *testing.T) {
	for _, class := range []ResumeClass{ClassNonIdempotentEffect, ClassEffectUnknown} {
		req := unresolvedRequest(class, "step-send")
		// 過大に答えるlookupを渡す: これが効いてしまうと、外部のreceiptなしで
		// resumeが許されることになる。
		lookup := lookupFromAnswers(map[string]EffectObservation{
			"step-send": observation(ObservationNotApplied, "an over-eager local answer"),
		})
		decision := DecideResumeWithLookup(req, lookup)
		if decision.Action != runlog.Refuse {
			t.Fatalf("%s: action=%q; 外部級はlookupがあっても照会せず拒否する: %+v", class, decision.Action, decision)
		}
		if decision.EffectState != EffectNotObservable {
			t.Fatalf("%s: effectState=%q", class, decision.EffectState)
		}
		if !strings.Contains(decision.Reason, "#1174") {
			t.Fatalf("%s: reason does not name the external receipt boundary: %s", class, decision.Reason)
		}
	}
}

// lookupが供給されなければ、現行どおり拒否する（既存の呼び手の契約を壊さない）。
func TestReceiptLookupNilKeepsTheExistingRefusal(t *testing.T) {
	req := unresolvedRequest(ClassPureConversion, "step-transform")
	decision := DecideResumeWithLookup(req, nil)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%q; lookup無しでは現行どおり拒否する: %+v", decision.Action, decision)
	}
	if decision.EffectState != EffectNotObservable {
		t.Fatalf("effectState=%q: %+v", decision.EffectState, decision)
	}
}

// Unresolvedを持つjournal記録は、次のattemptの判定にそのまま届く（W7の配線）。
func TestJournalCarriesUnresolvedToTheNextDecision(t *testing.T) {
	record := RunRecord{
		SchemaVersion:   "tei.reference.etl-batch-slice.run/v0",
		PlanID:          "plan-1",
		RunKey:          "run-1",
		Attempt:         1,
		FenceEpoch:      1,
		Verdict:         VPartial,
		InputDigest:     "sha256:input",
		MeaningRevision: "m1",
		SourceRevision:  "s1",
		Unresolved:      []string{"step-transform"},
	}
	converted := JournalRecord(record)
	if len(converted.Unresolved) != 1 || converted.Unresolved[0] != "step-transform" {
		t.Fatalf("journal unresolved=%v; 記録が落ちるすると次の判定が状態を見失う", converted.Unresolved)
	}

	journal := filepath.Join(t.TempDir(), "run-journal.jsonl")
	if err := AppendJournal(journal, record); err != nil {
		t.Fatal(err)
	}
	req := unresolvedRequest(ClassPureConversion, "step-transform")
	decision, err := DecideResumeFromJournal(runlog.File{Path: journal}, "run-1", req)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%q; journalにUnresolvedが在ればlookup無しでは拒否する: %+v", decision.Action, decision)
	}
	if !strings.Contains(decision.Reason, "step-transform") {
		t.Fatalf("reason does not name the unresolved step: %s", decision.Reason)
	}
}
