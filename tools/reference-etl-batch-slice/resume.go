package etlbatchslice

import (
	"fmt"

	"tei/internal/failure"
	"tei/internal/runlog"
)

// ResumeClass is which of the four re-execution classes a Batch belongs to.
//
// The design (ﾂｧ9.1, ﾂｧ14 W7) separates them because they have different safe
// answers, and because "the checkpoint exists" is not a safety argument for any
// of them. A class is a property of what the Batch does, not of how far it got.
type ResumeClass string

const (
	// ClassPureConversion is a deterministic transformation with no external
	// effect. Re-running it is safe because nothing outside the run changed.
	ClassPureConversion ResumeClass = "pure-conversion"
	// ClassIdempotentWrite may be repeated without changing the end state, and
	// the run can prove the repeat by its own key.
	ClassIdempotentWrite ResumeClass = "idempotent-write"
	// ClassNonIdempotentEffect appends or sends: repeating it changes the
	// result. A resume needs an explicit reason that the earlier attempt did
	// not take effect.
	ClassNonIdempotentEffect ResumeClass = "non-idempotent-effect"
	// ClassEffectUnknown is a class whose commit result is not known. No resume
	// decision may round it to success or failure.
	ClassEffectUnknown ResumeClass = "effect-unknown"
)

// Version is what one attempt was bound to. It is the ETL slice's own value
// rather than a field on runlog.Record, because the journal's revision columns
// belong to the run-plan work (#1130) and this package must not assume the shape
// of an API another change is still settling.
//
// The design's resume conditions that a checkpoint can carry are separate
// strings, not one digest, because a refusal has to name which one changed.
type Version struct {
	// Plan is the Batch's operation list and order.
	Plan string `json:"plan,omitempty"`
	// Source is the input source's revision, when the run has a revisable file
	// or query source.
	Source string `json:"source,omitempty"`
	// Input is the digest of the input bytes the attempt read.
	Input string `json:"input,omitempty"`
	// Output is the generation of the output the attempt wrote, when it wrote
	// one.
	Output string `json:"output,omitempty"`
}

// ResumeRequest is everything the resume decision is allowed to read.
type ResumeRequest struct {
	// Class is how the Batch behaves on a repeat.
	Class ResumeClass

	// RunKey is the identity of the run (plan and key values).
	RunKey string
	// Version is what this attempt would read. It is compared with the
	// checkpoint's recorded version.
	Version Version
	// RecordedVersion is what the earlier attempt recorded it read, when the
	// checkpoint carries one. A nil value means "the checkpoint does not say",
	// which refuses a resume rather than authorizing one.
	RecordedVersion *Version

	// Attempt and FenceEpoch are the values this attempt would use. They decide
	// who currently owns the run, not whether it is safe to resume.
	Attempt    int
	FenceEpoch int
	// RecordedAttempt and RecordedFenceEpoch are the checkpoint's own values.
	RecordedAttempt    int
	RecordedFenceEpoch int

	// RecordedRunKey and RecordedStatus are the checkpoint's identity and state.
	RecordedRunKey string
	RecordedStatus runlog.Status

	// Found is whether a journal entry was found. Its presence is deliberately
	// not sufficient.
	Found bool
}

// ResumeDecision is the answer.
type ResumeDecision struct {
	// Action is start, resume, or refuse, using runlog's own vocabulary so a
	// caller does not learn a second one.
	Action runlog.Action `json:"action"`
	// Class is copied from the request.
	Class ResumeClass `json:"class"`
	// Attempt and FenceEpoch are the values the next attempt would use.
	Attempt    int `json:"attempt"`
	FenceEpoch int `json:"fenceEpoch"`

	// Reason is why the action was chosen, naming the failed condition when the
	// action is refuse.
	Reason string `json:"reason"`
	// FailedConditions names every condition that did not hold, so a caller
	// that wants all the reasons gets them instead of the first one.
	FailedConditions []string `json:"failedConditions,omitempty"`

	// LookupRequired is true when the class is effect-unknown or
	// non-idempotent-effect. A resume in those classes must first ask the
	// external system what happened; it must not resend, and must not treat
	// the absence of a record as "did not happen".
	LookupRequired bool `json:"lookupRequired"`
	// EffectState is how certain the decision is about the earlier attempt's
	// external effect. It is never "applied" or "not-applied" for an unknown
	// class.
	EffectState string `json:"effectState"`
}

// Effect states a resume decision can report. There is deliberately no
// "applied" or "not-applied" beyond what an observation can support: an
// unknown class never reaches those two.
const (
	// EffectNoEffect means the class performs no external effect.
	EffectNoEffect = "no-effect"
	// EffectNotObservable means the earlier attempt's effect cannot be decided
	// from the checkpoint. It is not "not applied".
	EffectNotObservable = "not-observable"
	// EffectReported is set only when the caller supplied an observation. This
	// slice never sets it: it observes nothing external.
	EffectReported = "reported-by-observation"
)

// The design's resume conditions, named by what they compare.
const (
	ConditionRunKey         = "run-key"
	ConditionPlanRevision   = "plan-revision"
	ConditionSourceRevision = "source-revision"
	ConditionInputDigest    = "input-digest"
	ConditionOutputVersion  = "output-generation"
	ConditionAttemptFence   = "attempt-fence"
)

// DecideResume decides whether an attempt may start, resume, or be refused.
//
// The rule is the design's resume conditions, all of which must hold. The
// checkpoint's presence is checked only as the last step: a run with no journal
// entry starts, and a run whose journal entry disagrees on any condition is
// refused whatever the checkpoint says.
//
// The function never rounds an unknown effect to a decision. When the class is
// effect-unknown, the action is refuse with LookupRequired, because this slice
// has no observation to look up with.
func DecideResume(req ResumeRequest) ResumeDecision {
	decision := ResumeDecision{
		Class:       req.Class,
		Attempt:     1,
		FenceEpoch:  1,
		Action:      runlog.Start,
		EffectState: EffectNoEffect,
	}
	if req.Class == ClassEffectUnknown || req.Class == ClassNonIdempotentEffect {
		decision.EffectState = EffectNotObservable
	}

	if !req.Found {
		// No checkpoint: the run has not started. Starting is not a resume and
		// is allowed for every class, because nothing has run yet.
		decision.Reason = "the run has not started"
		return decision
	}

	// A finished run is refused rather than resumed: repeating it needs a
	// different business key, and that is runlog's rule, not a second one here.
	if req.RecordedStatus == runlog.Completed {
		decision.Action = runlog.Refuse
		decision.Reason = "the run is already completed; repeating it needs a different business key"
		decision.FailedConditions = []string{"run-completed"}
		if decision.EffectState == EffectNotObservable {
			decision.LookupRequired = true
		}
		return decision
	}

	// Classes whose effect is not observable stop here, before any condition is
	// read as a safety argument: a matching checkpoint does not make a resent
	// effect safe.
	if req.Class == ClassEffectUnknown || req.Class == ClassNonIdempotentEffect {
		decision.Action = runlog.Refuse
		decision.Reason = "the earlier attempt's external effect cannot be decided from the checkpoint; look it up before resuming"
		decision.LookupRequired = true
		decision.FailedConditions = []string{"effect-not-observable"}
		return decision
	}

	// The conditions must all hold. A checkpoint that does not say what it read
	// refuses a resume rather than authorizing one: "I do not know what it
	// read" is not "it read the same".
	var failed []string
	if req.RecordedRunKey != req.RunKey {
		failed = append(failed, ConditionRunKey)
	}
	if req.RecordedVersion == nil {
		failed = append(failed, ConditionPlanRevision, ConditionSourceRevision, ConditionInputDigest, ConditionOutputVersion)
	} else {
		if req.RecordedVersion.Plan != req.Version.Plan {
			failed = append(failed, ConditionPlanRevision)
		}
		if req.RecordedVersion.Source != req.Version.Source {
			failed = append(failed, ConditionSourceRevision)
		}
		if req.RecordedVersion.Input != req.Version.Input {
			failed = append(failed, ConditionInputDigest)
		}
		if req.RecordedVersion.Output != req.Version.Output {
			failed = append(failed, ConditionOutputVersion)
		}
	}
	if req.RecordedAttempt != req.Attempt || req.RecordedFenceEpoch != req.FenceEpoch {
		failed = append(failed, ConditionAttemptFence)
	}
	if len(failed) > 0 {
		decision.Action = runlog.Refuse
		decision.Reason = fmt.Sprintf("the checkpoint disagrees with this attempt on %s; resuming would use inputs the earlier attempt did not read", joinConditions(failed))
		decision.FailedConditions = failed
		return decision
	}

	// A pure conversion or an idempotent write may repeat, and the recorded
	// inputs agree. Nothing here observes the provider, so the decision says
	// only that the recorded inputs agree -- not that the earlier attempt ran.
	decision.Action = runlog.Resume
	decision.Attempt = req.RecordedAttempt + 1
	decision.FenceEpoch = req.RecordedFenceEpoch + 1
	decision.Reason = "the checkpoint agrees with this attempt on every recorded condition"
	if req.Class == ClassIdempotentWrite {
		decision.EffectState = EffectNotObservable
	}
	return decision
}

// FailureKindForClass maps a class to the failure kind a failure in it would
// carry. It reuses internal/failure's constants instead of defining a second
// classification: the point of the mapping is that the two vocabularies are the
// same one.
func FailureKindForClass(class ResumeClass) failure.Kind {
	switch class {
	case ClassPureConversion, ClassIdempotentWrite:
		return failure.TechnicalFailure
	case ClassNonIdempotentEffect, ClassEffectUnknown:
		return failure.PartialSuccess
	default:
		return failure.TechnicalFailure
	}
}

// RetryPolicyForClass maps a class to what a caller may do after a failure.
// "lookup-first" is the only policy an effect-bearing class gets: retrying
// without looking is what #4411's stop condition forbids.
func RetryPolicyForClass(class ResumeClass) failure.RetryPolicy {
	switch class {
	case ClassPureConversion, ClassIdempotentWrite:
		return failure.Retryable
	case ClassNonIdempotentEffect, ClassEffectUnknown:
		return failure.LookupFirst
	default:
		return failure.NotRetryable
	}
}

func joinConditions(conditions []string) string {
	out := ""
	for i, condition := range conditions {
		if i > 0 {
			out += ", "
		}
		out += condition
	}
	return out
}

// JournalVersion is the Version a record carries, read from the two revision
// fields the run log keeps. It returns nil when the record names neither, so a
// checkpoint written before those fields existed stays "does not say what it
// read" rather than becoming an empty version that compares equal to an empty
// expectation.
//
// The run log stores the plan and source revisions but not the input digest or
// the output generation, so those two Version fields are absent here. A caller
// that needs them compares them itself; this function does not invent them.
func JournalVersion(record runlog.Record) *Version {
	if record.PlanRevision == "" && record.SourceRevision == "" {
		return nil
	}
	return &Version{Plan: record.PlanRevision, Source: record.SourceRevision}
}

// VersionForJournal returns the version columns a journal record carries, for
// a caller outside the package that wants to compare them the way the resume
// decision does. It is JournalVersion under an exported name, so the CLI and
// the tests read the same columns instead of re-deriving the mapping.
func VersionForJournal(record runlog.Record) *Version {
	return JournalVersion(record)
}

// DecideResumeFromJournal reads a run's last record from a journal and decides
// whether the attempt described by req may start, resume, or must be refused.
//
// It is the wiring W7 needs: DecideResume is pure, and this is the one call that
// turns a journal path into a decision. The request's Recorded* fields are filled
// from the record, so a caller cannot forget one and accidentally compare against
// zero values.
//
// A journal that cannot be read is an error and not "no checkpoint": treating a
// read failure as "nothing ran" would start a second attempt over an unknown
// first one.
func DecideResumeFromJournal(journal runlog.File, runKey string, req ResumeRequest) (ResumeDecision, error) {
	last, found, err := journal.Last(runKey)
	if err != nil {
		return ResumeDecision{}, fmt.Errorf("read the run log: %w", err)
	}
	req.RunKey = runKey
	req.Found = found
	req.RecordedRunKey = last.RunKey
	req.RecordedStatus = last.Status
	req.RecordedAttempt = last.Attempt
	req.RecordedFenceEpoch = last.FenceEpoch
	req.RecordedVersion = JournalVersion(last)
	return DecideResume(req), nil
}
