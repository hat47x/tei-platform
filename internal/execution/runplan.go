package execution

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// Journal is what the plan runner needs to record and read runs.
type Journal interface {
	Append(runlog.Record) error
	Last(string) (runlog.Record, bool, error)
}

// reasonNoPreconditionCheck is why an unattended run stops when the caller
// supplied no check at all. It lives here as one value so the runner and the
// preflight cannot describe the same condition in two different words.
const reasonNoPreconditionCheck = "no precondition check is configured"

// reasonUnresolvedEffect is why a run stops before a step whose earlier attempt
// ended without telling whether its effect was applied. It is one value for the
// same reason as the one above.
const reasonUnresolvedEffect = "an earlier attempt ended without telling whether this operation was applied; look its result up before reprocessing"

// StepResult is the outcome of one operation in the plan.
type StepResult struct {
	Operation string `json:"operation"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
	// Decision carries what the operation decided, when the boundary reported
	// it: the effect the capability declared and applied, and the independent
	// observer's confirmation. A step that failed at the request has none,
	// which reads as "no decision", not as "decision unknown".
	Decision *DecisionContents `json:"decision,omitempty"`
	// EffectUnknown marks a step whose attempt ended without saying whether its
	// effect was applied. The run must not process it again until a lookup
	// answers that; the design's rule is "resolve the unknown before
	// reprocessing", and repeating a write that may have landed makes a
	// duplicate.
	EffectUnknown bool `json:"effectUnknown,omitempty"`
	// Reads are the declared inputs the step read, and the value each had when
	// it was read. They are what the DAP would show as variables. A step that
	// read nothing, or whose runner did not record what it read, leaves this
	// nil: an absent list is "not recorded", not "no inputs".
	Reads []ReadValue `json:"reads,omitempty"`
}

// ReadValue is one declared input as the step read it.
//
// The value is carried as a string, because the wire for the observation is
// text: the reader that knows the input's type reads the value, and the
// answer records what was read. A value that was not read at all is recorded
// as Unread, which is a different statement from a value that was read as
// empty.
type ReadValue struct {
	// Name is the declared input's name.
	Name string `json:"name"`
	// Type is the declared input's type, as the capability declares it.
	Type string `json:"type,omitempty"`
	// Value is what the step read, when it read something.
	Value string `json:"value,omitempty"`
	// Unread is true when the step did not read this input. "Not read" is a
	// different state from a value that was read as empty, and the design
	// keeps the two apart.
	Unread bool `json:"unread,omitempty"`
}

// DecisionContents is what the operation decided, as the command boundary
// reported it: the data effect the capability declared and applied, and the
// independent observer's confirmation that the effect landed. The fields are
// the boundary's own words, carried rather than re-interpreted.
type DecisionContents struct {
	// EffectKind is the declared effect kind (create, update, delete).
	EffectKind string `json:"effectKind,omitempty"`
	// EffectData is the data the effect touches.
	EffectData string `json:"effectData,omitempty"`
	// Persistence is the independent observer's confirmation, as the boundary
	// reported it (confirmed, absent, …). Empty means the boundary did not
	// report one, which is different from "not confirmed".
	Persistence string `json:"persistence,omitempty"`
}

// StepFunc performs one operation. A failure is reported in the result, not as
// an error, so the plan can decide how to record it.
type StepFunc func(ctx context.Context, operation core.CanonicalID) StepResult

// Resolution is what a lookup of an earlier attempt's effect concluded.
//
// It is a closed set because "we looked and could not tell" is the answer a
// run must act on, and a free-form string would let a resolver's typo read as
// a decision.
type Resolution string

const (
	// ResolutionApplied means the earlier attempt's effect was applied. The
	// step is recorded as finished and is not run again.
	ResolutionApplied Resolution = "applied"
	// ResolutionNotApplied means the earlier attempt's effect was not
	// applied. The step is cleared and may run in this attempt.
	ResolutionNotApplied Resolution = "not-applied"
	//
	// There is no third word. A lookup that cannot decide returns an error,
	// and the run blocks with the resolver's own words in the detail: "we
	// looked and could not tell" is a reason to stop, not a second answer
	// (#6962 C4).
)

// StepResolver looks up the result of an earlier attempt of one operation. It
// is how the design's "resolve the unknown before reprocessing" rule is
// satisfied: the run itself cannot look an effect up, so the caller supplies
// the operation-specific lookup (a command lifecycle, a receipt lookup, a
// business reading).
//
// A resolver that fails keeps the step unresolved. It never becomes a
// permission to run. There is no "unknown" answer: a resolver that cannot
// decide returns an error, and the run blocks with the resolver's own words
// (#6962 C4).
type StepResolver func(ctx context.Context, operation core.CanonicalID) (Resolution, error)

// RunPlan identifies the run, applies the start/resume/refuse rules, and runs the
// operations in the declared order. The refusal is returned as a decision, not an
// error.
//
// Resuming continues after the steps the previous attempt recorded: the plan
// writes the finished operations to the journal after each step, so a resumed
// attempt does not repeat work that is already done. The comment here used to
// say resuming was unimplemented; by the time the steps were journaled that was
// false, and the tests below pin the actual behaviour (a finished step is
// reported as resolved, not run again).
//
// A step whose earlier attempt ended without saying whether its effect landed is
// not run again: the run stops unless a resolver answers the lookup. See
// RunPlanWithResolution for the form that supplies one.
func RunPlan(ctx context.Context, plan semantic.RunPlan, keyValues []string, journal Journal, step StepFunc, preconditions PreconditionFunc) (runlog.Decision, []StepResult, error) {
	return RunPlanWithResolution(ctx, plan, keyValues, journal, step, preconditions, nil)
}

// RunPlanWithResolution is RunPlan with the lookup that clears an unresolved
// step.
//
// The design's rule is "resolve the unknown before reprocessing", which needs
// two halves: the run must stop (RunPlan already does that) and something must
// be able to answer. resolve is that second half. It is asked only about steps
// recorded unresolved, and only once per run, before the step would run.
//
// A nil resolve is not a permission to proceed: the run stops exactly as it
// does without one. There is no default lookup, because "what would tell me
// whether this landed" is operation-specific: a command lifecycle, a receipt,
// a business reading. Inventing a general one would be a second rule.
func RunPlanWithResolution(ctx context.Context, plan semantic.RunPlan, keyValues []string, journal Journal, step StepFunc, preconditions PreconditionFunc, resolve StepResolver) (runlog.Decision, []StepResult, error) {
	return RunPlanBound(ctx, plan, keyValues, journal, step, preconditions, resolve, runlog.Binding{})
}

// RunPlanBound is RunPlanWithResolution with the declaration the attempt runs
// under. The binding is compared with the recorded attempt's: a plan or source
// change since the earlier attempt refuses the resume, because "continue after
// step N" then describes a sequence the earlier steps did not run.
//
// The binding is also written into the record, so the next attempt can make the
// same comparison. An empty binding claims nothing and keeps the previous
// behaviour.
// stepDisposition is C2's single answer, for one operation, to the three
// questions both callers ask in the same order: is it already recorded as
// finished, does its earlier attempt need a lookup, or does a stop condition
// refuse it before it starts. RunPlanBound and PreflightRun both read this
// answer, so the order of the questions is stated once and a caller cannot
// silently reorder them.
//
// The lookup itself is not part of the answer: the runner acts on NeedsLookup
// (it may settle the step or clear it), while the preflight only reports what
// a resolver said — it never settles a step, never clears the unresolved
// record, and never claims the run may proceed past it.
type stepDisposition int

const (
	// dispositionRecorded means the operation finished in an earlier attempt.
	// The runner reports it as settled and does not run it; the preflight
	// reports it as settled too.
	dispositionRecorded stepDisposition = iota
	// dispositionNeedsLookup means the earlier attempt ended without saying
	// whether the effect landed. The runner asks its resolver; the preflight
	// reports the same question as read-only answers.
	dispositionNeedsLookup
	// dispositionBlocked means a stop condition refuses the operation before
	// it starts. Reason carries the refusal in the caller's own words.
	dispositionBlocked
	// dispositionReady means nothing stops the operation in this attempt.
	dispositionReady
)

// dispositionFor decides one operation's disposition. The unattended gate is
// part of the third question: an unattended run stops on an unmet
// precondition, and preconditions must be asked per operation, in order, not
// batched — an earlier step may change the business data a later
// precondition reads.
func dispositionFor(operation core.CanonicalID, done, unresolved []string, preconditions PreconditionFunc, unattended bool) (stepDisposition, string) {
	if containsStep(done, string(operation)) {
		return dispositionRecorded, ""
	}
	if containsStep(unresolved, string(operation)) {
		return dispositionNeedsLookup, ""
	}
	if unattended {
		reason := reasonNoPreconditionCheck
		if preconditions != nil {
			reason = preconditions(operation)
		}
		if reason != "" {
			return dispositionBlocked, reason
		}
	}
	return dispositionReady, ""
}

func RunPlanBound(ctx context.Context, plan semantic.RunPlan, keyValues []string, journal Journal, step StepFunc, preconditions PreconditionFunc, resolve StepResolver, binding runlog.Binding) (runlog.Decision, []StepResult, error) {
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	last, found, err := journal.Last(runKey)
	if err != nil {
		return runlog.Decision{}, nil, err
	}
	decision := runlog.DecideFor(plan.Resume, last, found, binding)
	if decision.Action == runlog.Refuse {
		return decision, nil, nil
	}
	var done []string
	var unresolved []string
	// unresolvedAt names the attempt that left each unresolved operation's
	// effect unknown. It travels with the unresolved list so a later lookup asks
	// the attempt that actually sent, not merely the latest attempt: an attempt
	// may do nothing but look, and asking it would find nothing.
	unresolvedAt := map[string]int{}
	if decision.Action == runlog.Resume {
		done = append([]string(nil), last.Steps...)
		unresolved = append([]string(nil), last.Unresolved...)
		for _, operation := range unresolved {
			// The record names the attempt that sent when it can. A record
			// written before the field existed offers only its own attempt,
			// and the resolver reports that it could not tell the sender.
			if attempt := last.UnresolvedAttempts[operation]; attempt > 0 {
				unresolvedAt[operation] = attempt
			}
		}
	}

	record := runlog.Record{
		RunKey:         runKey,
		PlanID:         string(plan.ID),
		Key:            append([]string(nil), keyValues...),
		Attempt:        decision.Attempt,
		FenceEpoch:     decision.FenceEpoch,
		Status:         runlog.Running,
		Steps:          append([]string(nil), done...),
		PlanRevision:   binding.PlanRevision,
		SourceRevision: binding.SourceRevision,
	}
	keepUnresolved(&record, unresolved, unresolvedAt)
	if err := journal.Append(record); err != nil {
		return decision, nil, err
	}

	var results []StepResult
	for _, operation := range plan.Operations {
		// C2: the three questions are asked in one place, in one order, by both
		// callers of this decision.
		disposition, reason := dispositionFor(operation, done, unresolved, preconditions, plan.Autonomy == "unattended")
		switch disposition {
		case dispositionRecorded:
			// C3: the step finished in an earlier attempt. That is preflight's
			// "settled", not this attempt's success: "resolved" stays reserved
			// for what this attempt ran.
			results = append(results, StepResult{Operation: string(operation), Status: string(StepSettled), Detail: "already finished in an earlier attempt"})
			continue
		case dispositionNeedsLookup:
			// A step whose earlier attempt left the effect unknown must not run
			// again before a lookup answers what happened. Repeating it would
			// either duplicate the effect or, worse, report success for a second
			// application nobody counted.
			answer := resolveUnresolved(ctx, resolve, operation)
			if answer.settled {
				// The effect landed. Record the step as finished so it is not
				// asked about again, and report it as settled rather than run.
				done = appendUnique(done, string(operation))
				unresolved = removeStep(unresolved, string(operation))
				record.Steps = append([]string(nil), done...)
				keepUnresolved(&record, unresolved, unresolvedAt)
				results = append(results, StepResult{
					Operation: string(operation),
					Status:    string(StepSettled),
					Detail:    "the earlier attempt's effect was found applied by the lookup",
				})
				continue
			}
			if answer.cleared {
				// The effect did not land. Clearing it lets this attempt run
				// the step normally.
				unresolved = removeStep(unresolved, string(operation))
				keepUnresolved(&record, unresolved, unresolvedAt)
				break
			}
			// Nothing was learned: the run stops again. C4 keeps the reason in
			// the detail 窶・the resolver's own words, or the standing reason for
			// a run with no lookup 窶・instead of a second word that means the
			// same thing. The unresolved record stays: nothing was learned.
			results = append(results, StepResult{
				Operation: string(operation),
				Status:    string(StepBlocked),
				Detail:    answer.detail,
			})
			record.Status = runlog.Blocked
			keepUnresolved(&record, unresolved, unresolvedAt)
			if err := appendIfOwned(journal, record, results); err != nil {
				return decision, results, err
			}
			return decision, results, nil
		case dispositionBlocked:
			// An unattended run cannot ask anyone, so it stops when a
			// precondition is not met. An attended run never reaches this
			// disposition: a person is present to handle the operation's
			// refusal.
			results = append(results, StepResult{Operation: string(operation), Status: string(StepBlocked), Detail: reason})
			record.Status = runlog.Blocked
			if err := appendIfOwned(journal, record, results); err != nil {
				return decision, results, err
			}
			return decision, results, nil
		}
		// A breakpoint is the design's "pause here" specification: it is a stop
		// the caller asked for, so it applies to an attended run too 窶・that is
		// what makes it a breakpoint rather than a refusal.
		if reason := breakpointStops(operation, preconditions); reason != "" {
			results = append(results, StepResult{Operation: string(operation), Status: string(StepBlocked), Detail: reason})
			record.Status = runlog.Blocked
			if err := appendIfOwned(journal, record, results); err != nil {
				return decision, results, err
			}
			return decision, results, nil
		}
		result := step(ctx, operation)
		// An attended run does not stop on an unmet precondition: a person is
		// present to handle the operation's refusal. The reason is still written
		// to the result, because otherwise "the step ran" and "the step ran while
		// a precondition was unmet" look the same to whoever reads the record. A
		// precondition is a declared rule, and whether it held is a fact about
		// the step that the record must carry.
		if result.Status == string(StepResolved) && preconditions != nil {
			if reason := preconditions(operation); reason != "" {
				result.Detail = joinDetail(result.Detail, reason)
			}
		}
		results = append(results, result)
		if result.Status != string(StepResolved) {
			record.Status = runlog.Failed
			// A step that ended without saying whether its effect landed is
			// recorded as unresolved, so the next attempt stops before it
			// instead of reprocessing it blind.
			if result.EffectUnknown {
				record.Unresolved = appendUnique(record.Unresolved, string(operation))
				unresolvedAt[string(operation)] = record.Attempt
				keepUnresolved(&record, record.Unresolved, unresolvedAt)
			}
			if err := appendIfOwned(journal, record, results); err != nil {
				return decision, results, err
			}
			return decision, results, nil
		}
		record.Steps = append(record.Steps, string(operation))
		record.Status = runlog.Running
		if err := appendIfOwned(journal, record, results); err != nil {
			return decision, results, err
		}
	}
	record.Status = runlog.Completed
	if err := appendIfOwned(journal, record, results); err != nil {
		return decision, results, err
	}
	return decision, results, nil
}

// keepUnresolved writes the unresolved list and the attempt each entry came
// from, so a later lookup asks the attempt that sent rather than the latest one.
func keepUnresolved(record *runlog.Record, unresolved []string, unresolvedAt map[string]int) {
	record.Unresolved = append([]string(nil), unresolved...)
	if len(unresolved) == 0 {
		record.UnresolvedAttempts = nil
		return
	}
	attempts := map[string]int{}
	for _, operation := range unresolved {
		if attempt := unresolvedAt[operation]; attempt > 0 {
			attempts[operation] = attempt
		}
	}
	record.UnresolvedAttempts = attempts
}

// joinDetail appends a reason to a step's detail without losing what the step
// itself reported. A step that says nothing keeps only the reason; a step that
// already explained itself keeps both, separated so neither is read as part of
// the other.
func joinDetail(existing, reason string) string {
	if existing == "" {
		return reason
	}
	return existing + "; " + reason
}

// appendIfOwned writes the attempt's record only while the attempt still holds
// the run.
// The fence epoch is the mechanism that lets a resumed attempt take over from a
// stale one. Nothing enforced it before: `runlog.Owns` existed and only the
// tests called it, so a superseded attempt could keep appending records after a
// resume, and its late "completed" would overwrite the newer attempt's state.
// The check is made against the journal itself rather than against a value
// captured at the start, because the takeover happens by writing to that journal.
//
// A lost fence is an error, not a decision: the attempt did not finish, and the
// caller must not read the run as finished.
func appendIfOwned(journal Journal, record runlog.Record, results []StepResult) error {
	last, found, err := journal.Last(record.RunKey)
	if err != nil {
		return err
	}
	if found && !runlog.Owns(last, record.Attempt, record.FenceEpoch) {
		return fmt.Errorf("attempt %d (fence %d) no longer owns run %s: recorded attempt %d (fence %d) took it over",
			record.Attempt, record.FenceEpoch, record.RunKey, last.Attempt, last.FenceEpoch)
	}
	// Mirror what each operation answered into the record, so the journal
	// carries the answers a reader of the observation needs. The answer is
	// what the runner said, not a proof that an effect landed; the outcome is
	// carried through and the detail is what the runner said about it.
	//
	// A step that finished in an earlier attempt is reported as resolved with
	// that as the detail, so the answers and the finished steps stay in step.
	record.StepResults = stepResultsFrom(results)
	if err := journal.Append(record); err != nil {
		return err
	}
	return nil
}

// stepResultsFrom projects the runner's answers into the journal's form.
//
// The outcome is carried through unchanged: the runner's three-valued answer
// is the same vocabulary the observation reports. An outcome the runner did
// not say fails the whole record when it is read, because reporting a made-up
// outcome would state something the attempt did not.
func stepResultsFrom(results []StepResult) []runlog.StepResult {
	if len(results) == 0 {
		return nil
	}
	out := make([]runlog.StepResult, 0, len(results))
	for _, result := range results {
		journal := runlog.StepResult{
			Operation: result.Operation,
			Outcome:   result.Status,
			Detail:    result.Detail,
		}
		// The decision contents are carried through with the answer: a reader
		// of the observation sees what the operation decided, not only that it
		// answered.
		if result.Decision != nil {
			journal.Decision = &runlog.DecisionContents{
				EffectKind:  result.Decision.EffectKind,
				EffectData:  result.Decision.EffectData,
				Persistence: result.Decision.Persistence,
			}
		}
		// The reads are carried through with the answer: a reader of the
		// observation sees the value each declared input had when the step
		// read it, not only that the step answered.
		for _, read := range result.Reads {
			journal.Reads = append(journal.Reads, runlog.ReadValue{
				Name:   read.Name,
				Type:   read.Type,
				Value:  read.Value,
				Unread: read.Unread,
			})
		}
		out = append(out, journal)
	}
	return out
}

// containsStep reports whether an operation already finished in this run.
func containsStep(steps []string, operation string) bool {
	for _, step := range steps {
		if step == operation {
			return true
		}
	}
	return false
}

// appendUnique adds a value once. The unresolved list is read to decide
// whether a step may run, so a repeat in it must not change the answer.
func appendUnique(values []string, value string) []string {
	if containsStep(values, value) {
		return values
	}
	return append(values, value)
}

// removeStep removes one value. Removing a step that is absent leaves the list
// unchanged, so clearing an unresolved step twice is not an error.
func removeStep(values []string, value string) []string {
	out := make([]string, 0, len(values))
	for _, existing := range values {
		if existing == value {
			continue
		}
		out = append(out, existing)
	}
	return out
}

// resolveUnresolved asks the resolver about one step. A nil resolver answers
// With nothing to look the effect up with, "not applied" is
// not available, and the caller must not read the absence as permission.
// lookupAnswer is what the resolver half of C2 produces for one unresolved
// step. The three answers map to what both callers do with them:
//
//   - settled: the effect was found applied; the step is recorded finished.
//   - cleared: the effect was found not applied; the step may run.
//   - blocked: nothing was learned (no resolver, a failed lookup, or an
//     unchecked word); the run stops with detail carrying the reason.
type lookupAnswer struct {
	settled bool
	cleared bool
	detail  string
}

// resolveUnresolved asks the resolver about one unresolved step. A nil
// resolver has nothing to ask, so the answer is a stop with the standing
// reason — "not applied" is not available, and the absence of a lookup must
// not be read as a permission.
func resolveUnresolved(ctx context.Context, resolve StepResolver, operation core.CanonicalID) lookupAnswer {
	if resolve == nil {
		return lookupAnswer{detail: reasonUnresolvedEffect}
	}
	outcome, err := resolve(ctx, operation)
	if err != nil {
		// C4: the resolver's own words are the answer the run carries. A
		// lookup that cannot decide says so with an error, and the detail
		// keeps those words instead of a second word that means the same
		// thing.
		return lookupAnswer{detail: "the lookup failed: " + err.Error()}
	}
	switch outcome {
	case ResolutionApplied:
		return lookupAnswer{settled: true}
	case ResolutionNotApplied:
		return lookupAnswer{cleared: true}
	default:
		// An unchecked word is not a decision. Refusing to read it as "not
		// applied" keeps a resolver's typo from unlocking a write.
		return lookupAnswer{detail: fmt.Sprintf("the resolver returned %q, which is not a resolution", string(outcome))}
	}
}

// PreconditionFunc reports whether an operation may run. It returns a reason
// when the precondition is not met; an empty reason means it is met. A nil
// function means nothing is known, which for an unattended run is not enough.
type PreconditionFunc func(operation core.CanonicalID) string

// PeriodPreconditions adapts the period guard to the run plan: a capability
// whose period refuses it returns the refusal as the reason, so an unattended
// run stops before it reaches the capability.
//
// A capability that reaches more than one period is refused rather than guessed
// at. GuardCapability returns the first operation it finds for the capability,
// so a surface holding two applications that bind the same capability to
// different periods would answer with whichever came first. That is not a
// period rule, it is an ordering accident, and an unattended run must not act on
// one. The caller narrows the surface (one application) to get an answer.
func PeriodPreconditions(surface operations.OperationSurface, states map[string]operations.PeriodState) PreconditionFunc {
	periods := periodsByCapability(surface)
	return func(capabilityID core.CanonicalID) string {
		declared := periods[string(capabilityID)]
		if len(declared) > 1 {
			return "the capability is bound to more than one period (" +
				strings.Join(declared, ", ") +
				"); the run cannot tell which period governs it"
		}
		rejection, refused := operations.GuardCapability(surface, states, capabilityID)
		if !refused {
			return ""
		}
		return rejection.Detail
	}
}

// periodsByCapability maps a capability to the distinct periods the surface
// binds it to, sorted so the answer does not depend on operation order.
func periodsByCapability(surface operations.OperationSurface) map[string][]string {
	seen := map[string]map[string]bool{}
	for _, operation := range surface.Operations {
		if operation.Binding == "" || operation.Period == "" {
			continue
		}
		if seen[operation.Binding] == nil {
			seen[operation.Binding] = map[string]bool{}
		}
		seen[operation.Binding][operation.Period] = true
	}
	out := make(map[string][]string, len(seen))
	for capability, periods := range seen {
		names := make([]string, 0, len(periods))
		for period := range periods {
			names = append(names, period)
		}
		sort.Strings(names)
		out[capability] = names
	}
	return out
}

// EffectPreconditions adapts the effect rules to the run plan: a capability with
// an effect that runs outside the transaction needs an observer, because the
// invocation result cannot witness that effect. An unattended run stops when the
// effect cannot be observed.
func EffectPreconditions(rules []semantic.EffectRule, observer EffectObserver) PreconditionFunc {
	return func(capabilityID core.CanonicalID) string {
		for _, rule := range rules {
			if rule.OnCapability != capabilityID {
				continue
			}
			if rule.Stage != "after-commit" && rule.Stage != "compensation" {
				continue
			}
			if observer == nil {
				return "the effect " + string(rule.ID) + " runs outside the transaction and cannot be observed"
			}
			return ""
		}
		return ""
	}
}

// CombinePreconditions runs each check and reports the first reason. Checks are
// independent, so an unmet period and an unobservable effect both stop the run.
// No checks, or any nil check, means a requested observation is missing.
// Omit an irrelevant check instead of passing nil. An unattended run must
// stop rather than treat the remaining checks as complete.
func CombinePreconditions(checks ...PreconditionFunc) PreconditionFunc {
	if len(checks) == 0 {
		return nil
	}
	for _, check := range checks {
		if check == nil {
			return nil
		}
	}
	return func(capabilityID core.CanonicalID) string {
		for _, check := range checks {
			if reason := check(capabilityID); reason != "" {
				return reason
			}
		}
		return ""
	}
}
