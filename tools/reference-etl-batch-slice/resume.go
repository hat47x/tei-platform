package etlbatchslice

import (
	"fmt"
	"sort"
	"strings"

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

	// RecordedUnresolved is the Unresolved list the checkpoint's record carries,
	// when it does. The recovery rule (runlog.Record.Unresolved, carried out by
	// internal/execution.RunPlan) keeps a step whose earlier attempt ended
	// without saying whether its effect was applied out of the next attempt
	// until a lookup answers for it. A resume decision must not bypass that
	// durable state, whatever class the caller claims for itself.
	RecordedUnresolved []string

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
	// NotCompared names the conditions the decision could not compare because
	// one or both sides left them blank. It is different from failed: a
	// condition that did not hold refuses the resume, a condition that was not
	// compared grants it without vouching for it. An output the class does not
	// produce and an output the checkpoint did not record are both blank, and
	// the decision refuses to say they matched — "not needed" and "not
	// observed" are different claims, and this field is where the difference
	// stays visible (#4411 W7 acceptance: a required version left blank on
	// both sides is not treated as a match).
	NotCompared []string `json:"notCompared,omitempty"`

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
	// ConditionUnresolvedSteps names the recovery rule's own state, not a
	// version comparison: the checkpoint's record carries steps whose earlier
	// attempt ended without saying whether their effect was applied
	// (runlog.Record.Unresolved). The stop is the recovery rule's, carried
	// out by internal/execution.RunPlan; this decision repeats it so a
	// caller that consults only this answer does not bypass it.
	ConditionUnresolvedSteps = "unresolved-steps"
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

	// The recovery rule's durable state outranks the declared class: if the
	// recorded attempt left steps unresolved, the journal says their effects
	// are unaccounted for, and a class claim does not unsay that. The rule
	// (internal/execution.RunPlan's recovery, runlog.Record.Unresolved) stops
	// before such a step until a lookup answers for each; this decision
	// refuses rather than letting a resume skip the lookup.
	if len(req.RecordedUnresolved) > 0 {
		decision.Action = runlog.Refuse
		decision.Reason = fmt.Sprintf("the recorded attempt left %d step(s) unresolved; look each one up before reprocessing (%s)",
			len(req.RecordedUnresolved), strings.Join(req.RecordedUnresolved, ", "))
		decision.LookupRequired = true
		decision.EffectState = EffectNotObservable
		decision.FailedConditions = []string{ConditionUnresolvedSteps}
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
	var failed, notCompared []string
	if req.RecordedRunKey != req.RunKey {
		failed = append(failed, ConditionRunKey)
	}
	if req.RecordedVersion == nil {
		failed = append(failed, ConditionPlanRevision, ConditionSourceRevision, ConditionInputDigest, ConditionOutputVersion)
	} else {
		// The plan and source revisions are required: this slice's journal
		// records both, and a resume over a run whose declaration or input
		// either side does not name would continue work the earlier attempt
		// did not describe. A blank on either side fails the condition —
		// "neither side says" is not "both read the same" (#4411 W7
		// acceptance).
		if !versionsAgree(req.Version.Plan, req.RecordedVersion.Plan) {
			failed = append(failed, ConditionPlanRevision)
		}
		if !versionsAgree(req.Version.Source, req.RecordedVersion.Source) {
			failed = append(failed, ConditionSourceRevision)
		}
		// The input digest and output generation are compared only when both
		// sides carry them. The journal's revision columns do not include
		// them (that shape belongs to #1130), so the usual resume over this
		// slice's journal cannot vouch for them here — the disagreement must
		// not be manufactured, and neither may the agreement.
		if input, recorded := req.Version.Input, req.RecordedVersion.Input; comparableVersion(input, recorded) {
			if input != recorded {
				failed = append(failed, ConditionInputDigest)
			}
		} else {
			notCompared = append(notCompared, ConditionInputDigest)
		}
		if output, recorded := req.Version.Output, req.RecordedVersion.Output; comparableVersion(output, recorded) {
			if output != recorded {
				failed = append(failed, ConditionOutputVersion)
			}
		} else {
			notCompared = append(notCompared, ConditionOutputVersion)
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
	if len(notCompared) > 0 {
		decision.NotCompared = notCompared
		decision.Reason += "; not compared because one or both sides do not record them: " + joinConditions(notCompared)
	}
	if req.Class == ClassIdempotentWrite {
		decision.EffectState = EffectNotObservable
	}
	return decision
}

// versionsAgree reports whether a required version holds: both sides must name
// one, and the two names must be equal. A blank on either side fails the
// condition — "neither side says" is not "both read the same".
func versionsAgree(want, recorded string) bool {
	return want != "" && recorded != "" && want == recorded
}

// comparableVersion reports whether a version condition can be decided at all:
// both sides must carry a value. One that cannot is named as not compared,
// which is neither an agreement nor a disagreement.
func comparableVersion(want, recorded string) bool {
	return want != "" && recorded != ""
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
	req.RecordedUnresolved = last.Unresolved
	req.RecordedVersion = JournalVersion(last)
	return DecideResume(req), nil
}

// StepLookupStatus is the outcome of one receipt lookup for one unresolved step.
type StepLookupStatus string

const (
	// LookupApplied means a receipt answers for the step under the same
	// request: the earlier attempt's effect was applied and is accounted for.
	LookupApplied StepLookupStatus = "applied"
	// LookupNotApplied means the receipt store has no record of the step: the
	// earlier attempt did not reach it, so the step still needs reprocessing.
	LookupNotApplied StepLookupStatus = "not-applied"
	// LookupConflict means a receipt answers for the same OperationID under a
	// different request: the caller is asking about a different effect than
	// the one recorded, which the lookup refuses to interpret.
	LookupConflict StepLookupStatus = "conflict"
	// LookupUnavailable means no lookup could answer for the step (no
	// receipt store was reachable, or the caller supplied none). The refusal
	// stands, as it does today.
	LookupUnavailable StepLookupStatus = "unavailable"
)

// StepLookup is one lookup's answer for one unresolved step.
type StepLookup struct {
	// Step is the unresolved step's name, exactly as the journal recorded it.
	Step string
	// Status is the lookup's outcome.
	Status StepLookupStatus
	// ReceiptOperationID is the OperationID of the receipt that answered, when
	// one did. Naming it keeps the answer auditable: the resume decision can
	// say which receipt accounted for which step.
	ReceiptOperationID string
}

// LookupUnresolvedSteps refines a resume decision whose refusal rests on the
// unresolved-steps condition. It takes one answer per unresolved step, and
// returns the decision those answers support:
//
//   - every step answered applied: the earlier attempt's effects are all
//     accounted for, so the refusal lifts to a resume and the receipts are
//     named in the reason;
//   - steps answered not-applied: those steps still need reprocessing, which
//     is what a resume does, so the refusal lifts and the reason names them;
//   - a conflict or a missing answer keeps the refusal, naming the steps the
//     lookup could not account for.
//
// The function does not touch a decision whose refusal rests on anything else
// (a completed run, an attempt fence, versions): those refusals are answers in
// themselves, and a receipt cannot unsay them. A caller that supplies no
// lookups at all gets the decision it brought, unchanged.
func LookupUnresolvedSteps(decision ResumeDecision, req ResumeRequest, lookups []StepLookup) ResumeDecision {
	if decision.Action != runlog.Refuse {
		return decision
	}
	if len(req.RecordedUnresolved) == 0 {
		return decision
	}
	unresolvedOnly := len(decision.FailedConditions) == 1 && decision.FailedConditions[0] == ConditionUnresolvedSteps
	if !unresolvedOnly {
		return decision
	}
	// No lookups supplied: the decision's own reason ("look each one up
	// before reprocessing") already states the gap, and rewriting it would
	// change what existing callers read without new information.
	if len(lookups) == 0 {
		return decision
	}

	byStep := map[string]StepLookup{}
	for _, l := range lookups {
		byStep[l.Step] = l
	}

	var applied, notApplied, unanswered []string
	var receipts []string
	for _, step := range req.RecordedUnresolved {
		answer, answered := byStep[step]
		if !answered {
			unanswered = append(unanswered, step)
			continue
		}
		switch answer.Status {
		case LookupApplied:
			applied = append(applied, step)
			if answer.ReceiptOperationID != "" {
				receipts = append(receipts, step+" <- "+answer.ReceiptOperationID)
			} else {
				receipts = append(receipts, step)
			}
		case LookupNotApplied:
			notApplied = append(notApplied, step)
		case LookupConflict:
			unanswered = append(unanswered, step+" (receipt conflict)")
		default:
			unanswered = append(unanswered, step)
		}
	}

	if len(unanswered) > 0 {
		sort.Strings(unanswered)
		decision.Reason = fmt.Sprintf(
			"the lookup answered for %d of %d unresolved step(s); still unanswered: %s",
			len(req.RecordedUnresolved)-len(unanswered), len(req.RecordedUnresolved),
			strings.Join(unanswered, ", "))
		return decision
	}

	decision.Action = runlog.Resume
	decision.LookupRequired = false
	if len(applied) > 0 && len(notApplied) == 0 {
		decision.Reason = fmt.Sprintf(
			"the lookup answered for every unresolved step: %s were applied and are accounted for by their receipts",
			strings.Join(applied, ", "))
		if len(receipts) > 0 {
			decision.Reason += " (" + strings.Join(receipts, ", ") + ")"
		}
		return decision
	}
	sort.Strings(notApplied)
	decision.Reason = fmt.Sprintf(
		"the lookup answered for every unresolved step: %s were applied and accounted for; %s were not applied and are the work this resume reprocesses",
		strings.Join(applied, ", "), strings.Join(notApplied, ", "))
	if len(receipts) > 0 {
		decision.Reason += " (" + strings.Join(receipts, ", ") + ")"
	}
	return decision
}
