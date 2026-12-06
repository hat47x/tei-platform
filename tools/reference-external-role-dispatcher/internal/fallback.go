package dispatch

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// FallbackAttempt records one model's turn at a task, successful or not. It is
// the audit trail the role contract requires: 要求ロール／実モデルID／Harness／
// 選択理由. Without it a fallback is invisible, and the next reader cannot tell
// which worker actually did the work.
type FallbackAttempt struct {
	ModelID  string `json:"modelId"`
	Harness  string `json:"harness"`
	Outcome  string `json:"outcome"` // "unavailable" | "task-failed" | "succeeded"
	Reason   string `json:"reason,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	ExitCode int    `json:"exitCode"`
}

// FallbackOutcome is the result of trying a role's models in preference order.
type FallbackOutcome struct {
	// Result is the execution that stopped the chain: the first success, or the
	// first failure that was *not* a worker-unavailable condition.
	Result *RunResult `json:"result,omitempty"`
	// Attempts lists every model that was tried, oldest first.
	Attempts []FallbackAttempt `json:"attempts"`
	// RanOut is true when every eligible model was unavailable. The task never
	// executed, so nothing about it is known: this is not a task failure.
	RanOut bool `json:"ranOut"`
	// Reason explains RanOut.
	Reason string `json:"reason,omitempty"`
}

// executeWithFallback tries each eligible model for the role until one runs.
//
// The stopping rules are the point of this function:
//
//   - A worker that could not start (usage limit, missing key, no credits) is
//     skipped, and the next model for the SAME role is tried. The role does not
//     change, so the task contract does not change.
//   - A task that ran and failed stops the chain immediately. Retrying a real
//     failure on another model would hide it, and the same defect would be
//     reported N times against N workers.
//   - An unrecognised non-zero exit stops the chain too. Silence is not
//     evidence that the worker was unavailable.
//
// It returns an error only for a caller-level mistake (no eligible models).
func (d *Dispatcher) executeWithFallback(ctx context.Context, role string, before func(Model) error, task string) (*FallbackOutcome, error) {
	models, err := ResolveRoleModels(d.cfg, role)
	if err != nil {
		return nil, err
	}

	outcome := &FallbackOutcome{Attempts: []FallbackAttempt{}}
	for i, model := range models {
		if before != nil {
			if err := before(model); err != nil {
				// The claim for this model could not be taken. That is a
				// coordination problem, not a task result; surface it.
				return outcome, fmt.Errorf("prepare model %q: %w", model.ID, err)
			}
		}

		result, execErr := d.harness.Execute(ctx, task, model.ID)
		if execErr != nil {
			// Transport/spawn failure. Treat as unavailable only when the
			// harness also reported a recognised reason; otherwise stop.
			reason, evidence := WorkerUnavailable(result)
			if reason == "" {
				outcome.Attempts = append(outcome.Attempts, FallbackAttempt{
					ModelID: model.ID, Harness: model.Harness, Outcome: "task-failed",
					Evidence: execErr.Error(),
				})
				return outcome, fmt.Errorf("execute task on %q: %w", model.ID, execErr)
			}
			outcome.Attempts = append(outcome.Attempts, FallbackAttempt{
				ModelID: model.ID, Harness: model.Harness, Outcome: "unavailable",
				Reason: reason, Evidence: evidence,
			})
			continue
		}

		if reason, evidence := WorkerUnavailable(result); reason != "" {
			outcome.Attempts = append(outcome.Attempts, FallbackAttempt{
				ModelID: model.ID, Harness: model.Harness, Outcome: "unavailable",
				Reason: reason, Evidence: evidence, ExitCode: result.ExitCode,
			})
			continue
		}

		// The worker ran. From here nothing is retried on another model.
		outcome.Result = result
		verdict := "succeeded"
		if ValidateRunResult(result) != nil {
			verdict = "task-failed"
		}
		outcome.Attempts = append(outcome.Attempts, FallbackAttempt{
			ModelID: model.ID, Harness: model.Harness, Outcome: verdict,
			ExitCode: result.ExitCode,
		})
		// A task failure is NOT returned as an error here. This function's
		// error means "the chain could not be run"; the caller decides what a
		// failed result means (escalate, report, inspect). Returning an error
		// here made the caller unable to tell "prepare failed" from "the task
		// ran and failed", and it dropped the result the first time.
		_ = i
		return outcome, nil
	}

	// Every eligible model refused to start. Nothing was learned about the task.
	outcome.RanOut = true
	reasons := map[string]bool{}
	for _, a := range outcome.Attempts {
		if a.Reason != "" {
			reasons[a.Reason] = true
		}
	}
	outcome.Reason = fmt.Sprintf("all %d model(s) for role %q were unavailable (%s)", len(models), role, joinReasons(reasons))
	return outcome, nil
}

func joinReasons(set map[string]bool) string {
	if len(set) == 0 {
		return "no reason recorded"
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += k
	}
	return out
}

// FallbackLeaseTTL is the lease used while a fallback chain runs. It is the
// configured default TTL; the constant exists so the intent is named at the
// call site that needs it.
func FallbackLeaseTTL(cfg Config) time.Duration {
	ttl, err := time.ParseDuration(cfg.Lease.DefaultTTL)
	if err != nil {
		return 30 * time.Minute
	}
	return ttl
}
