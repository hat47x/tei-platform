package main

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/periodstate"
	"tei/internal/runlog"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// runPlanResult is the `result` body of `tei run-plan`.
type runPlanResult struct {
	Preflight execution.Preflight `json:"preflight"`
	// Plans names every plan the Workspace declares, so a caller reading a
	// successful answer can see the other plans without opening the Source. A
	// failed answer names them in the error message instead, because it stays
	// one envelope with one error.
	Plans []runPlanSummary `json:"plans"`
	// PeriodState names where the runtime period states came from, because a
	// preflight that read no state and one that read "open" can reach the same
	// answer for different reasons.
	PeriodState runPlanPeriodState `json:"periodState"`
	// WorldFingerprint and SourceIndexFingerprint identify the version this
	// answer was read from, with the same computation every other read-only
	// command uses. They are observations of the read version, not proof that
	// the Workspace is valid.
	WorldFingerprint       string `json:"worldFingerprint"`
	SourceIndexFingerprint string `json:"sourceIndexFingerprint"`
}

// runPlanSummary is one declared plan, as a caller needs to name it.
type runPlanSummary struct {
	ID         string   `json:"id"`
	Operations []string `json:"operations"`
	Key        []string `json:"key"`
	Autonomy   string   `json:"autonomy,omitempty"`
	Resume     string   `json:"resume,omitempty"`
}

// runPlanPeriodState says which period states the preflight used.
type runPlanPeriodState struct {
	Source string            `json:"source"`
	States map[string]string `json:"states,omitempty"`
}

// runPlanInputs is what `tei run-plan` reads. Every field is an input; nothing
// here is written.
type runPlanInputs struct {
	Workspace  string
	Plan       string
	Inputs     []string
	Periods    string
	PeriodFile string
	RunLogPath string
}

// runRunPlanCommand answers what a declared run plan would do, without doing
// it. The decision, the recorded-step skip and the unattended stop condition
// are the same code the runner uses (execution.PreflightRun), so the command
// cannot describe a run it would not perform.
func runRunPlanCommand(inputs runPlanInputs, out io.Writer) (int, error) {
	if strings.TrimSpace(inputs.Workspace) == "" {
		return resultInvalidArgument(out, "run-plan", "run-plan requires -workspace")
	}
	if strings.TrimSpace(inputs.Plan) == "" {
		return resultInvalidArgument(out, "run-plan", "run-plan requires -run-plan (a declared ID, or its short name)")
	}

	loaded, err := workspace.Load(inputs.Workspace)
	if err != nil {
		return resultLoadFailure(out, "run-plan", err)
	}
	index, err := workspace.BuildSourceIndex(inputs.Workspace, loaded)
	if err != nil {
		return emitResult(out, resultFailure("run-plan", resultCodeSourceIndexFailed, err), 2)
	}
	worldFingerprint, sourceFingerprint, err := operations.WorkspaceProjectionFingerprints(loaded.World, index)
	if err != nil {
		return emitResult(out, resultFailure("run-plan", resultCodeSourceIndexFailed, err), 2)
	}

	plan, err := execution.FindRunPlan(loaded.World, strings.TrimSpace(inputs.Plan))
	if err != nil {
		// A caller that guessed a name needs the exact spellings. The list is
		// in the error message rather than in a second result shape, so a
		// failed call stays one envelope with one error.
		return emitResult(out, resultFailure("run-plan", "RUN_PLAN_UNKNOWN_PLAN",
			fmt.Errorf("%w; %s", err, declaredPlanSentence(loaded.World))), 2)
	}

	keyValues, err := execution.KeyValuesFromInputs(plan, parseRunPlanInputs(inputs.Inputs))
	if err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}

	// The journal is read, never appended. Without -run-log the run state is
	// not given at all, and the preflight says so instead of guessing that no
	// earlier attempt exists.
	var journal execution.Journal
	if strings.TrimSpace(inputs.RunLogPath) != "" {
		journal = runlog.File{Path: inputs.RunLogPath}
	}

	states, source, err := runPlanPeriodStates(inputs.Periods, inputs.PeriodFile)
	if err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}
	preconditions := execution.CombinePreconditions(
		execution.PeriodPreconditions(operations.DeriveOperationSurface(loaded.World, ""), states),
		execution.EffectPreconditions(declaredEffectRules(loaded.World), nil),
	)

	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          plan,
		KeyValues:     keyValues,
		Journal:       journal,
		Preconditions: preconditions,
	})
	if err != nil {
		return emitResult(out, resultFailure("run-plan", "RUN_PLAN_PREFLIGHT_FAILED", err), 1)
	}

	body := runPlanResult{
		Preflight:              preflight,
		Plans:                  runPlanSummaries(loaded.World),
		PeriodState:            runPlanPeriodState{Source: source, States: renderedPeriodStates(states)},
		WorldFingerprint:       worldFingerprint,
		SourceIndexFingerprint: sourceFingerprint,
	}
	return emitResult(out, resultEnvelopeWithWorkspace("run-plan", "preflight", body, workspaceIdentityPointer(loaded)), 0)
}

// renderedPeriodStates stringifies the states for the payload. An empty map is
// omitted, so "no state was given" reads as an absence rather than as an empty
// object a caller might take for "every period is open".
func renderedPeriodStates(states map[string]operations.PeriodState) map[string]string {
	if len(states) == 0 {
		return nil
	}
	out := make(map[string]string, len(states))
	for period, state := range states {
		out[period] = string(state)
	}
	return out
}

// declaredEffectRules lists every effect rule the World declares, ordered by
// ID so composition does not depend on namespace order.
func declaredEffectRules(world ir.World) []semantic.EffectRule {
	var rules []semantic.EffectRule
	for _, namespace := range world.Semantics {
		rules = append(rules, namespace.EffectRules...)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return rules
}

// declaredPlanSentence names every plan the World declares, for an error
// message that has to tell a caller what it could have typed instead. A
// Workspace that declares none says so, rather than ending the sentence after
// a colon: an empty list and a truncated message look the same otherwise.
func declaredPlanSentence(world ir.World) string {
	ids := declaredPlanIDs(world)
	if len(ids) == 0 {
		return "the Workspace declares no run plan"
	}
	return "the Workspace declares: " + strings.Join(ids, ", ")
}

// declaredPlanIDs lists the declared plan IDs in sorted order.
func declaredPlanIDs(world ir.World) []string {
	plans := execution.DeclaredRunPlans(world)
	ids := make([]string, 0, len(plans))
	for _, plan := range plans {
		ids = append(ids, string(plan.ID))
	}
	return ids
}

// runPlanSummaries lists every declared plan.
func runPlanSummaries(world ir.World) []runPlanSummary {
	plans := execution.DeclaredRunPlans(world)
	out := make([]runPlanSummary, 0, len(plans))
	for _, plan := range plans {
		summary := runPlanSummary{
			ID:         string(plan.ID),
			Operations: make([]string, 0, len(plan.Operations)),
			Key:        make([]string, 0, len(plan.Key)),
			Autonomy:   plan.Autonomy,
			Resume:     plan.Resume,
		}
		for _, operation := range plan.Operations {
			summary.Operations = append(summary.Operations, string(operation))
		}
		for _, key := range plan.Key {
			summary.Key = append(summary.Key, string(key))
		}
		out = append(out, summary)
	}
	return out
}

// parseRunPlanInputs reads the repeatable `name=value` pairs that identify a
// run. A pair without a name, or a name given twice, is refused: a misspelling
// would otherwise build a different run key and report success.
func parseRunPlanInputs(pairs []string) map[string]string {
	values := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		index := strings.IndexByte(pair, '=')
		if index <= 0 {
			// Keep the malformed pair; KeyValuesFromInputs reports every name
			// it cannot place, so the caller sees which pair is wrong.
			values[pair] = ""
			continue
		}
		values[pair[:index]] = pair[index+1:]
	}
	return values
}

// runPlanPeriodStates merges the `period=state` flag with an optional state
// file, the same way `tei periods` does, so the two commands read one state.
func runPlanPeriodStates(flagValue, stateFile string) (map[string]operations.PeriodState, string, error) {
	states, err := parsePeriodStates(flagValue)
	if err != nil {
		return nil, "", err
	}
	source := "none"
	if len(states) > 0 {
		source = "flag"
	}
	if strings.TrimSpace(stateFile) == "" {
		return states, source, nil
	}
	fileStates, err := periodstate.File{Path: stateFile}.PeriodStates(context.Background(), "")
	if err != nil {
		return nil, "", fmt.Errorf("-period-state-file: %w", err)
	}
	for period, state := range fileStates {
		states[period] = state
	}
	return states, "flag+file", nil
}
