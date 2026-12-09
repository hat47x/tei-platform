package etlbatchslice_test

import (
	"strings"
	"testing"

	"tei/internal/failure"
	"tei/internal/runlog"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The expectations below are written from design §9.2 (the resume conditions)
// and §13's negative cases, not from this package's output.
//
// Every case states which condition it exercises, so a failure names the rule
// that broke rather than only the value that differed.
//
// These tests cover only the ETL slice's own decision. The journal's revision
// columns belong to #1130; this package compares a Version it is given and does
// not assume that API.

func version() etlbatchslice.Version {
	return etlbatchslice.Version{
		Plan:   "plan-v1",
		Source: "source-A",
		Input:  "input-A",
		Output: "gen-A",
	}
}

// aRunningRequest builds a request whose checkpoint agrees with the attempt, so
// each case changes exactly the one thing it is about.
func aRunningRequest(class etlbatchslice.ResumeClass) etlbatchslice.ResumeRequest {
	recorded := version()
	return etlbatchslice.ResumeRequest{
		Class:              class,
		RunKey:             "run-key",
		Version:            version(),
		RecordedVersion:    &recorded,
		Attempt:            1,
		FenceEpoch:         1,
		RecordedAttempt:    1,
		RecordedFenceEpoch: 1,
		RecordedRunKey:     "run-key",
		RecordedStatus:     runlog.Running,
		Found:              true,
	}
}

// A run that never started may start, for every class. "No checkpoint" is not
// "unsafe": nothing has run.
func TestARunThatNeverStartedMayStart(t *testing.T) {
	for _, class := range []etlbatchslice.ResumeClass{
		etlbatchslice.ClassPureConversion,
		etlbatchslice.ClassIdempotentWrite,
		etlbatchslice.ClassNonIdempotentEffect,
		etlbatchslice.ClassEffectUnknown,
	} {
		decision := etlbatchslice.DecideResume(etlbatchslice.ResumeRequest{Class: class, RunKey: "run-key"})
		if decision.Action != runlog.Start {
			t.Errorf("class %s: action=%s, want start (nothing has run)", class, decision.Action)
		}
		if decision.Attempt != 1 || decision.FenceEpoch != 1 {
			t.Errorf("class %s: a fresh run got attempt=%d fence=%d, want 1/1",
				class, decision.Attempt, decision.FenceEpoch)
		}
	}
}

// N-10: the existence of a checkpoint is not a safety argument. A pure
// conversion whose checkpoint disagrees on the source revision is refused even
// though the checkpoint exists and says "running".
func TestACheckpointAloneDoesNotAuthorizeAResume(t *testing.T) {
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	stale := version()
	stale.Source = "source-old"
	req.RecordedVersion = &stale

	decision := etlbatchslice.DecideResume(req)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse: the checkpoint exists but its source revision is stale", decision.Action)
	}
	if !contains(decision.FailedConditions, etlbatchslice.ConditionSourceRevision) {
		t.Fatalf("failedConditions=%v does not name %q", decision.FailedConditions, etlbatchslice.ConditionSourceRevision)
	}
}

// N-04: a resume starts from the unfinished range. When the recorded inputs all
// agree, the decision is resume with the next attempt and fence.
func TestAResumeStartsAfterTheFinishedSteps(t *testing.T) {
	decision := etlbatchslice.DecideResume(aRunningRequest(etlbatchslice.ClassPureConversion))
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%s, want resume; reason=%s", decision.Action, decision.Reason)
	}
	if decision.Attempt != 2 || decision.FenceEpoch != 2 {
		t.Fatalf("attempt/fence=%d/%d, want 2/2 (one past the checkpoint)",
			decision.Attempt, decision.FenceEpoch)
	}
}

// An idempotent write may also resume when its recorded inputs agree, but its
// effect is still not observable from the checkpoint.
func TestAnIdempotentWriteMayResumeButItsEffectIsNotObservable(t *testing.T) {
	decision := etlbatchslice.DecideResume(aRunningRequest(etlbatchslice.ClassIdempotentWrite))
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%s, want resume for an idempotent write", decision.Action)
	}
	if decision.EffectState != etlbatchslice.EffectNotObservable {
		t.Fatalf("effectState=%q, want %q: a repeat does not prove the earlier write landed",
			decision.EffectState, etlbatchslice.EffectNotObservable)
	}
}

// N-06: a changed source revision invalidates the checkpoint. The run key and
// plan may match, but the inputs the earlier attempt read are not the inputs
// this attempt would read.
func TestAChangedSourceRevisionRefusesTheResume(t *testing.T) {
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	req.Version.Source = "source-B"
	decision := etlbatchslice.DecideResume(req)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse on a changed source revision", decision.Action)
	}
	if !contains(decision.FailedConditions, etlbatchslice.ConditionSourceRevision) {
		t.Fatalf("failedConditions=%v does not name the source revision", decision.FailedConditions)
	}
}

// A checkpoint that does not say what it read refuses a resume; it must not
// authorize one.
func TestACheckpointWithoutAVersionRefusesTheResume(t *testing.T) {
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	req.RecordedVersion = nil
	decision := etlbatchslice.DecideResume(req)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse: a record without a version does not say what it read", decision.Action)
	}
	for _, want := range []string{
		etlbatchslice.ConditionSourceRevision,
		etlbatchslice.ConditionInputDigest,
		etlbatchslice.ConditionOutputVersion,
	} {
		if !contains(decision.FailedConditions, want) {
			t.Errorf("failedConditions=%v lacks %q", decision.FailedConditions, want)
		}
	}
}

// A completed run is refused rather than resumed: repeating it needs a
// different business key, and that is runlog's rule, not a second one here.
func TestACompletedRunIsNotResumed(t *testing.T) {
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	req.RecordedStatus = runlog.Completed
	if decision := etlbatchslice.DecideResume(req); decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse for a completed run", decision.Action)
	}
}

// N-05/N-07: the two effect-bearing classes never get a resume decision from a
// checkpoint. The answer is refuse + lookup, and the effect is never reported as
// applied or not applied.
func TestAnEffectBearingClassIsNeverResumedFromACheckpoint(t *testing.T) {
	for _, class := range []etlbatchslice.ResumeClass{
		etlbatchslice.ClassNonIdempotentEffect,
		etlbatchslice.ClassEffectUnknown,
	} {
		// A checkpoint that matches every recorded condition: the decision
		// must still refuse, because matching inputs say nothing about whether
		// the earlier effect happened.
		decision := etlbatchslice.DecideResume(aRunningRequest(class))
		if decision.Action != runlog.Refuse {
			t.Errorf("class %s: action=%s, want refuse even with a matching checkpoint", class, decision.Action)
		}
		if !decision.LookupRequired {
			t.Errorf("class %s: lookupRequired=false; the effect must be looked up before any resend", class)
		}
		if decision.EffectState != etlbatchslice.EffectNotObservable {
			t.Errorf("class %s: effectState=%q, want %q", class, decision.EffectState, etlbatchslice.EffectNotObservable)
		}
		// The decision must not claim the effect happened or did not happen.
		if decision.EffectState == "applied" || decision.EffectState == "not-applied" {
			t.Errorf("class %s: the decision rounded an unknown effect to %q", class, decision.EffectState)
		}
	}
}

// A pure conversion performs no external effect, so the decision says so
// instead of leaving the field empty.
func TestAPureConversionReportsNoEffect(t *testing.T) {
	decision := etlbatchslice.DecideResume(etlbatchslice.ResumeRequest{
		Class: etlbatchslice.ClassPureConversion, RunKey: "run-key",
	})
	if decision.EffectState != etlbatchslice.EffectNoEffect {
		t.Fatalf("effectState=%q, want %q", decision.EffectState, etlbatchslice.EffectNoEffect)
	}
}

// The class-to-failure mapping reuses internal/failure's vocabulary. An
// effect-bearing class is "lookup first": retrying without looking is the stop
// condition of #4411.
func TestTheFailureMappingReusesTheExistingVocabulary(t *testing.T) {
	if got := etlbatchslice.RetryPolicyForClass(etlbatchslice.ClassPureConversion); got != failure.Retryable {
		t.Errorf("pure conversion retry policy=%s, want %s", got, failure.Retryable)
	}
	for _, class := range []etlbatchslice.ResumeClass{
		etlbatchslice.ClassNonIdempotentEffect,
		etlbatchslice.ClassEffectUnknown,
	} {
		if got := etlbatchslice.RetryPolicyForClass(class); got != failure.LookupFirst {
			t.Errorf("class %s retry policy=%s, want %s", class, got, failure.LookupFirst)
		}
		if got := etlbatchslice.FailureKindForClass(class); got != failure.PartialSuccess {
			t.Errorf("class %s failure kind=%s, want %s", class, got, failure.PartialSuccess)
		}
	}
}

// Every failed condition is reported, not only the first, so a caller fixing a
// stale checkpoint sees all the disagreements at once.
func TestEveryFailedConditionIsReported(t *testing.T) {
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	req.RunKey = "run-key-B"
	req.Version = etlbatchslice.Version{Plan: "plan-B", Source: "source-B", Input: "input-B", Output: "gen-B"}
	req.Attempt = 3
	req.FenceEpoch = 9

	decision := etlbatchslice.DecideResume(req)
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse", decision.Action)
	}
	for _, want := range []string{
		etlbatchslice.ConditionRunKey,
		etlbatchslice.ConditionPlanRevision,
		etlbatchslice.ConditionSourceRevision,
		etlbatchslice.ConditionInputDigest,
		etlbatchslice.ConditionOutputVersion,
		etlbatchslice.ConditionAttemptFence,
	} {
		if !contains(decision.FailedConditions, want) {
			t.Errorf("failedConditions=%v lacks %q", decision.FailedConditions, want)
		}
	}
	if decision.Reason == "" {
		t.Error("a refusal has no reason")
	}
}

// A required version that one or both sides leave blank is not a match: a
// blank claims nothing, so two blanks are not "both read the same" (#4411 W7
// acceptance). The refusal names the condition, not just "mismatch".
func TestARequiredVersionBlankOnEitherSideIsNotAMatch(t *testing.T) {
	cases := []struct {
		name      string
		change    func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest
		condition string
	}{
		{
			name: "both sides leave the plan revision blank",
			change: func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest {
				req.Version.Plan = ""
				recorded := *req.RecordedVersion
				recorded.Plan = ""
				req.RecordedVersion = &recorded
				return req
			},
			condition: etlbatchslice.ConditionPlanRevision,
		},
		{
			name: "only the request names a plan revision",
			change: func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest {
				req.Version.Plan = ""
				return req
			},
			condition: etlbatchslice.ConditionPlanRevision,
		},
		{
			name: "only the checkpoint names a plan revision",
			change: func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest {
				recorded := *req.RecordedVersion
				recorded.Plan = ""
				req.RecordedVersion = &recorded
				return req
			},
			condition: etlbatchslice.ConditionPlanRevision,
		},
		{
			name: "both sides leave the source revision blank",
			change: func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest {
				req.Version.Source = ""
				recorded := *req.RecordedVersion
				recorded.Source = ""
				req.RecordedVersion = &recorded
				return req
			},
			condition: etlbatchslice.ConditionSourceRevision,
		},
		{
			name: "only the checkpoint names a source revision",
			change: func(req etlbatchslice.ResumeRequest) etlbatchslice.ResumeRequest {
				recorded := *req.RecordedVersion
				recorded.Source = ""
				req.RecordedVersion = &recorded
				return req
			},
			condition: etlbatchslice.ConditionSourceRevision,
		},
	}
	for _, tc := range cases {
		req := tc.change(aRunningRequest(etlbatchslice.ClassPureConversion))
		decision := etlbatchslice.DecideResume(req)
		if decision.Action != runlog.Refuse {
			t.Errorf("%s: action=%s, want refuse: a blank required version is not a match", tc.name, decision.Action)
		}
		if !contains(decision.FailedConditions, tc.condition) {
			t.Errorf("%s: failedConditions=%v does not name %q", tc.name, decision.FailedConditions, tc.condition)
		}
	}
}

// A condition neither side carries is not decided either way. The decision
// grants the resume on the conditions it did compare and names the ones it did
// not, so "output not needed" and "output not observed" stay distinguishable
// instead of both reading as "agreed".
func TestTheDecisionNamesTheConditionsItDidNotCompare(t *testing.T) {
	// The recorded shape the journal actually produces: the plan and source
	// revisions only, no input digest or output generation (the run log's
	// revision columns belong to #1130 and do not include them).
	req := aRunningRequest(etlbatchslice.ClassPureConversion)
	recorded := etlbatchslice.Version{Plan: "plan-v1", Source: "source-A"}
	req.RecordedVersion = &recorded

	decision := etlbatchslice.DecideResume(req)
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%s, want resume; reason=%s", decision.Action, decision.Reason)
	}
	want := []string{etlbatchslice.ConditionInputDigest, etlbatchslice.ConditionOutputVersion}
	if len(decision.NotCompared) != len(want) {
		t.Fatalf("notCompared=%v, want %v", decision.NotCompared, want)
	}
	for _, condition := range want {
		if !contains(decision.NotCompared, condition) {
			t.Errorf("notCompared=%v lacks %q", decision.NotCompared, condition)
		}
	}
	if !strings.Contains(decision.Reason, "not compared") {
		t.Errorf("reason=%q does not say the conditions were not compared", decision.Reason)
	}
	if contains(decision.FailedConditions, etlbatchslice.ConditionInputDigest) ||
		contains(decision.FailedConditions, etlbatchslice.ConditionOutputVersion) {
		t.Fatalf("failedConditions=%v turns a not-compared condition into a failure", decision.FailedConditions)
	}
	// A condition both sides carry is still compared: a disagreement in one of
	// them refuses, whatever the not-compared list says.
	req.Version.Input = "input-B"
	recorded.Input = "input-A"
	req.RecordedVersion = &recorded
	if refused := etlbatchslice.DecideResume(req); refused.Action != runlog.Refuse {
		t.Fatalf("a compared disagreement was granted: action=%s", refused.Action)
	}
}

// The recovery rule's durable state outranks the declared class: a recorded
// attempt that left steps unresolved stops the resume for every class, because
// "my class has no effects" does not unsay what the journal recorded. The
// answer is lookup-first, never a resend (internal/execution.RunPlan's
// recovery rule, runlog.Record.Unresolved).
func TestRecordedUnresolvedStepsStopTheResumeForEveryClass(t *testing.T) {
	for _, class := range []etlbatchslice.ResumeClass{
		etlbatchslice.ClassPureConversion,
		etlbatchslice.ClassIdempotentWrite,
		etlbatchslice.ClassNonIdempotentEffect,
		etlbatchslice.ClassEffectUnknown,
	} {
		req := aRunningRequest(class)
		req.RecordedUnresolved = []string{"etl.send_notice"}
		decision := etlbatchslice.DecideResume(req)
		if decision.Action != runlog.Refuse {
			t.Errorf("class %s: action=%s, want refuse while a step's effect is unresolved", class, decision.Action)
		}
		if !decision.LookupRequired {
			t.Errorf("class %s: lookupRequired=false; the unresolved step must be looked up first", class)
		}
		if decision.EffectState != etlbatchslice.EffectNotObservable {
			t.Errorf("class %s: effectState=%q, want %q; the decision must not round the effect", class, decision.EffectState, etlbatchslice.EffectNotObservable)
		}
		if !contains(decision.FailedConditions, etlbatchslice.ConditionUnresolvedSteps) {
			t.Errorf("class %s: failedConditions=%v does not name the unresolved steps", class, decision.FailedConditions)
		}
		if !strings.Contains(decision.Reason, "etl.send_notice") {
			t.Errorf("class %s: reason=%q does not name the unresolved step", class, decision.Reason)
		}
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
