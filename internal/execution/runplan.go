package execution

import (
	"context"
	"fmt"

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
	// EffectUnknown marks a step whose attempt ended without saying whether its
	// effect was applied. The run must not process it again until a lookup
	// answers that; the design's rule is "resolve the unknown before
	// reprocessing", and repeating a write that may have landed makes a
	// duplicate.
	EffectUnknown bool `json:"effectUnknown,omitempty"`
}

// StepFunc performs one operation. A failure is reported in the result, not as
// an error, so the plan can decide how to record it.
type StepFunc func(ctx context.Context, operation core.CanonicalID) StepResult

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
func RunPlan(ctx context.Context, plan semantic.RunPlan, keyValues []string, journal Journal, step StepFunc, preconditions PreconditionFunc) (runlog.Decision, []StepResult, error) {
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	last, found, err := journal.Last(runKey)
	if err != nil {
		return runlog.Decision{}, nil, err
	}
	decision := runlog.Decide(plan.Resume, last, found)
	if decision.Action == runlog.Refuse {
		return decision, nil, nil
	}
	var done []string
	var unresolved []string
	if decision.Action == runlog.Resume {
		done = append([]string(nil), last.Steps...)
		unresolved = append([]string(nil), last.Unresolved...)
	}

	record := runlog.Record{
		RunKey:     runKey,
		PlanID:     string(plan.ID),
		Key:        append([]string(nil), keyValues...),
		Attempt:    decision.Attempt,
		FenceEpoch: decision.FenceEpoch,
		Status:     runlog.Running,
		Steps:      append([]string(nil), done...),
		Unresolved: append([]string(nil), unresolved...),
	}
	if err := journal.Append(record); err != nil {
		return decision, nil, err
	}

	var results []StepResult
	for _, operation := range plan.Operations {
		if containsStep(done, string(operation)) {
			results = append(results, StepResult{Operation: string(operation), Status: "resolved", Detail: "already finished in an earlier attempt"})
			continue
		}
		// A step whose earlier attempt left the effect unknown must not run
		// again before a lookup answers what happened. Repeating it would
		// either duplicate the effect or, worse, report success for a second
		// application nobody counted. The run stops here and says which step
		// needs the lookup.
		if containsStep(unresolved, string(operation)) {
			results = append(results, StepResult{
				Operation: string(operation),
				Status:    "blocked",
				Detail:    reasonUnresolvedEffect,
			})
			record.Status = runlog.Blocked
			if err := appendIfOwned(journal, record, results); err != nil {
				return decision, results, err
			}
			return decision, results, nil
		}
		// An unattended run cannot ask anyone, so it stops when a precondition is
		// not met. An attended run keeps the previous behaviour: a person is
		// present to handle the operation's refusal.
		if plan.Autonomy == "unattended" {
			reason := reasonNoPreconditionCheck
			if preconditions != nil {
				reason = preconditions(operation)
			}
			if reason != "" {
				results = append(results, StepResult{Operation: string(operation), Status: "blocked", Detail: reason})
				record.Status = runlog.Blocked
				if err := appendIfOwned(journal, record, results); err != nil {
					return decision, results, err
				}
				return decision, results, nil
			}
		}
		result := step(ctx, operation)
		// An attended run does not stop on an unmet precondition: a person is
		// present to handle the operation's refusal. The reason is still written
		// to the result, because otherwise "the step ran" and "the step ran while
		// a precondition was unmet" look the same to whoever reads the record. A
		// precondition is a declared rule, and whether it held is a fact about
		// the step that the record must carry.
		if result.Status == "resolved" && preconditions != nil {
			if reason := preconditions(operation); reason != "" {
				result.Detail = joinDetail(result.Detail, reason)
			}
		}
		results = append(results, result)
		if result.Status != "resolved" {
			record.Status = runlog.Failed
			// A step that ended without saying whether its effect landed is
			// recorded as unresolved, so the next attempt stops before it
			// instead of reprocessing it blind.
			if result.EffectUnknown {
				record.Unresolved = appendUnique(record.Unresolved, string(operation))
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
	if err := journal.Append(record); err != nil {
		return err
	}
	return nil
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

// PreconditionFunc reports whether an operation may run. It returns a reason
// when the precondition is not met; an empty reason means it is met. A nil
// function means nothing is known, which for an unattended run is not enough.
type PreconditionFunc func(operation core.CanonicalID) string

// PeriodPreconditions adapts the period guard to the run plan: a capability
// whose period refuses it returns the refusal as the reason, so an unattended
// run stops before it reaches the capability.
func PeriodPreconditions(surface operations.OperationSurface, states map[string]operations.PeriodState) PreconditionFunc {
	return func(capabilityID core.CanonicalID) string {
		rejection, refused := operations.GuardCapability(surface, states, capabilityID)
		if !refused {
			return ""
		}
		return rejection.Detail
	}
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
// When every check is nil there is nothing to verify, so the result is nil and an
// unattended run stops for lack of a check.
func CombinePreconditions(checks ...PreconditionFunc) PreconditionFunc {
	present := false
	for _, check := range checks {
		if check != nil {
			present = true
			break
		}
	}
	if !present {
		return nil
	}
	return func(capabilityID core.CanonicalID) string {
		for _, check := range checks {
			if check == nil {
				continue
			}
			if reason := check(capabilityID); reason != "" {
				return reason
			}
		}
		return ""
	}
}
