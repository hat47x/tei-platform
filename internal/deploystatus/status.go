// Package deploystatus answers one operational question about a deployment: for
// this durable run, in this environment, what does the declared configuration
// establish, and what does it leave unresolved?
//
// It joins three things TEI already has and that are read separately today:
//
//   - the durable deployment run (what was intended, what was attempted, what
//     was observed),
//   - the environment declaration (which executors and observation providers are
//     bound), and
//   - the routing between them (which binding an action resolves to).
//
// It adds no state. Every answer is derived from those three, and the answer
// says which of them a conclusion came from.
//
// # Differences are not repairs
//
// CompareObserved states differences and stops. SuggestRemediation derives a
// candidate repair for each difference only from a command action the run
// already declares whose target matches what the run recorded. A difference with
// no such action is reported as underived with the declaration fact that leaves
// it without one: TEI does not invent an inverse action, create a missing
// database, or promote an observation gate to a command. A candidate is a
// proposal, not a dispatch and not proof that the recorded state can be restored.
//
// # Configuration gaps are not deployment failures
//
// A ready action that resolves to no executor binding is a configuration defect:
// nothing ran, and nothing could have run. Reporting it as a failed deployment
// sends an operator to look at the deployed system instead of the declaration.
// The two are separated here because they are fixed in different places.
//
// # A run's status is not the operator's next step
//
// "waiting-observation" is a state of the run. "Observe the environment and
// reconcile" is what a person does next. The status read reports both, and the
// step is derived from the state plus the configuration, never from severity.
package deploystatus

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/deployment/durable"
	"tei/internal/deployment/executor"
	"tei/internal/deployment/routing"
	"tei/internal/environment"
)

// FindingKind classifies one conclusion of the read.
type FindingKind string

const (
	// FindingUnboundCommand means a ready action resolves to no executor
	// binding. Nothing was attempted and nothing could be; this is fixed in the
	// environment declaration.
	FindingUnboundCommand FindingKind = "unbound-command"
	// FindingAmbiguousCommand means more than one binding claims the action at
	// the same specificity. TEI refuses to guess, so the action cannot run until
	// the declaration is made unambiguous.
	FindingAmbiguousCommand FindingKind = "ambiguous-command"
	// FindingMissingObservationProvider means the run waits for observation or
	// evidence and the environment binds no provider for it.
	FindingMissingObservationProvider FindingKind = "missing-observation-provider"
	// FindingMissingEvidenceProvider means an evidence gate waits and the
	// environment binds no provider for it.
	FindingMissingEvidenceProvider FindingKind = "missing-evidence-provider"
	// FindingRunNeedsRecovery means the run stopped in a state that requires an
	// explicit recovery decision.
	FindingRunNeedsRecovery FindingKind = "run-needs-recovery"
	// FindingRecoveryUnstarted means a recovery was planned but no recovery run
	// is linked yet.
	FindingRecoveryUnstarted FindingKind = "recovery-unstarted"
	// FindingRunTerminal means the run reached a state with no next deployment
	// step. It is a conclusion, not a problem.
	FindingRunTerminal FindingKind = "run-terminal"
	// FindingRunPinMismatch means the run is pinned to an implementation set
	// (plugin lock or runtime policy) that the current declaration does not
	// resolve. The deployment commands refuse to continue the run until the
	// decision is explicit.
	FindingRunPinMismatch FindingKind = "run-pin-mismatch"
)

// Finding is one conclusion, with the evidence it rests on.
type Finding struct {
	Kind FindingKind `json:"kind"`
	// Detail names the action, provider, or state the conclusion is about.
	Detail string `json:"detail"`
	// Source names where the conclusion came from: "environment", "run", or
	// "routing". It is stated so a reader knows which declaration to open.
	Source string `json:"source"`
}

// Step is the operator's next step, derived from the run state and the findings.
type Step string

const (
	// StepDispatch means the run has ready commands and every one of them
	// resolves to exactly one bound executor.
	StepDispatch Step = "dispatch-ready-commands"
	// StepObserveReconcile means the run waits for observed state or gate
	// evidence; the operator observes the environment and records what is there.
	StepObserveReconcile Step = "observe-and-reconcile"
	// StepFixConfiguration means the run cannot proceed until the environment
	// declaration is corrected. Dispatching or observing would not change it.
	StepFixConfiguration Step = "fix-environment-configuration"
	// StepDecideRecovery means the run needs an explicit recovery decision.
	StepDecideRecovery Step = "decide-recovery"
	// StepStartPlannedRecovery means a recovery plan exists and its run is not
	// linked yet.
	StepStartPlannedRecovery Step = "start-planned-recovery"
	// StepResume means the run is paused and nothing blocks resuming it.
	StepResume Step = "resume-run"
	// StepNone means the run reached a terminal state.
	StepNone Step = "none"
	// StepStartNewRun means the run cannot be continued under the current
	// declaration because its pins moved. Starting a new run records the
	// current pins; it is an explicit operator decision.
	StepStartNewRun Step = "start-new-run"
)

// Status is the answer for one run in one environment.
type Status struct {
	Environment core.CanonicalID  `json:"environment"`
	RunID       string            `json:"runId"`
	RunStatus   durable.RunStatus `json:"runStatus"`
	Revision    int               `json:"revision"`
	Step        Step              `json:"step"`
	// Why states the rule that produced Step, so a reader can disagree with the
	// rule instead of guessing at it.
	Why string `json:"why"`
	// ReadyCommands are the actions the run would dispatch now, with the
	// executor each resolves to. An action that does not resolve appears in
	// Findings as an unbound or ambiguous command instead; it is never listed
	// here with an empty executor.
	ReadyCommands []routing.RoutedCommand `json:"readyCommands"`
	// History is what the run itself recorded, in the run's own sequence. It is
	// the only place an operator can see how the run reached its state: the step
	// names where the run is, and this names how it got there. The events are the
	// run's record, not a re-derivation, so each message is quoted as written.
	History []durable.Event `json:"history"`
	// Attempts are the executor acknowledgements the run recorded. They are kept
	// apart from History because an acknowledgement is not an observation: the run
	// records what an executor said it did, and reconciles it against what is
	// observed.
	Attempts []executor.Result `json:"attempts,omitempty"`
	Findings []Finding         `json:"findings"`
	// Pins states whether the run is pinned to the implementation set the
	// current declaration resolves. It is present when the caller supplied the
	// current side (or when the run records pins but nothing was supplied, so a
	// reader can see that the comparison did not run).
	Pins *PinReport `json:"pins,omitempty"`
	// Unchecked names what this read did not verify. A configuration read cannot
	// establish that a bound executor is reachable, that a provider answers, or
	// that an observed state is current.
	Unchecked []string `json:"unchecked"`
}

// Read derives the status of one run against one environment declaration.
//
// It does not execute anything, observe anything, or write anything. A run that
// the caller loaded from disk is judged as loaded; a stale run file and a current
// one look the same here, which Unchecked says.
func Read(env environment.Environment, run durable.Run) Status {
	status := Status{
		Environment:   env.ID,
		RunID:         run.RunID,
		RunStatus:     run.Status,
		Revision:      run.Revision,
		ReadyCommands: []routing.RoutedCommand{},
		// The history is copied so a caller cannot mutate the run through the
		// status, and so a status built from a run loaded from disk answers with
		// exactly what that file recorded. An empty history is an empty list
		// rather than nil: after decoding, nil and a missing field look the same,
		// and "the run recorded nothing" is not "this read did not look".
		History:  copyEvents(run.Events),
		Attempts: copyAttempts(run.Attempts),
		Findings: []Finding{},
		Unchecked: []string{
			"whether a bound executor is reachable or currently able to act",
			"whether a bound observation or evidence provider answers",
			"whether the observed state recorded in the run is still current",
		},
	}
	if env.ID != run.Environment {
		// A run read against another environment's configuration is not a status
		// of this run. Saying so is the only honest answer.
		status.Step = StepFixConfiguration
		status.Why = "the run names a different environment than the declaration, so this declaration does not describe the run"
		status.Findings = append(status.Findings, Finding{
			Kind:   FindingUnboundCommand,
			Detail: fmt.Sprintf("run environment %s, declaration environment %s", run.Environment, env.ID),
			Source: "environment",
		})
		return status
	}

	configProblem := false
	for _, command := range durable.ReadyCommands(run) {
		routed, err := routing.RouteCommand(env, command)
		if err != nil {
			// The two routing failures an operator can fix in the declaration are
			// a missing binding and an ambiguous one. Routing returns a message,
			// not a code, so the message decides which finding is reported; a
			// failure that is neither is still a finding, because the action is
			// not dispatchable either way.
			kind := FindingUnboundCommand
			if isAmbiguous(err) {
				kind = FindingAmbiguousCommand
			}
			status.Findings = append(status.Findings, Finding{Kind: kind, Detail: fmt.Sprintf("%s: %v", command.ActionID, err), Source: "routing"})
			configProblem = true
			continue
		}
		status.ReadyCommands = append(status.ReadyCommands, routed)
	}
	sort.Slice(status.ReadyCommands, func(i, j int) bool {
		return status.ReadyCommands[i].Command.ActionID < status.ReadyCommands[j].Command.ActionID
	})

	// Waits are configuration problems only when the environment binds no usable
	// provider for them: a run waiting on a provider that is bound for that kind is
	// normal operation. The kind matters: a declaration that binds only an
	// application-runtime observer cannot reconcile a database-state wait, and
	// counting the bindings instead of matching the kind would report that wait as
	// serviceable.
	for _, actionID := range run.WaitingActions {
		rec, ok := actionRecord(run, actionID)
		if !ok {
			continue
		}
		switch rec.Mode {
		case durable.ModeObservation:
			kind, ok := deployment.ObservationForAction(rec.Kind)
			if !ok {
				// The action names no observation surface, so nothing can be
				// reconciled for it regardless of what the declaration binds.
				status.Findings = append(status.Findings, Finding{
					Kind:   FindingMissingObservationProvider,
					Detail: fmt.Sprintf("action %s waits for observation but names no observation surface", actionID),
					Source: "run",
				})
				configProblem = true
				continue
			}
			binding, err := observationBinding(env, kind)
			if err != nil {
				status.Findings = append(status.Findings, Finding{
					Kind:   FindingMissingObservationProvider,
					Detail: fmt.Sprintf("action %s waits for %s observation and the environment binds no usable provider for it (%v)", actionID, kind, err),
					Source: "environment",
				})
				configProblem = true
				continue
			}
			_ = binding
		case durable.ModeEvidence:
			binding, err := evidenceBinding(env, rec.EvidenceKind)
			if err != nil {
				status.Findings = append(status.Findings, Finding{
					Kind:   FindingMissingEvidenceProvider,
					Detail: fmt.Sprintf("action %s is an %s evidence gate and the environment binds no usable provider for it (%v)", actionID, rec.EvidenceKind, err),
					Source: "environment",
				})
				configProblem = true
				continue
			}
			_ = binding
		}
	}

	if run.Status == durable.RunNeedsRecovery {
		status.Findings = append(status.Findings, Finding{Kind: FindingRunNeedsRecovery, Detail: recoveryDetail(run), Source: "run"})
	}
	if run.Status == durable.RunRecoveryPlanned && run.RecoveryOf == nil {
		status.Findings = append(status.Findings, Finding{Kind: FindingRecoveryUnstarted, Detail: recoveryDetail(run), Source: "run"})
	}
	if run.Status == durable.RunSucceeded || run.Status == durable.RunAborted {
		// A terminal run gets a finding so the conclusion is machine-readable, not
		// only readable in Why. It is not a problem: the kind says the run ended,
		// and the step says no deployment action follows.
		status.Findings = append(status.Findings, Finding{
			Kind:   FindingRunTerminal,
			Detail: fmt.Sprintf("run %s is %s", run.RunID, run.Status),
			Source: "run",
		})
	}

	status.Step, status.Why = decideStep(run, status, configProblem)
	return status
}

// ReadWithPins is Read plus the run's pinned implementation set compared with
// the current declaration.
//
// A pin mismatch makes the run's continuation refused by the deployment
// commands (resume, dispatch and reconcile all check the pins). When the run
// would otherwise be dispatched, observed/reconciled or resumed, the step
// becomes start-new-run: a new run under the current declaration is the next
// explicit decision. Recovery steps are not overridden because a recovery run
// may explicitly bind a different implementation set.
//
// An unchecked observation adds what was not compared to Unchecked and changes
// no step: not comparing is not a mismatch.
func ReadWithPins(env environment.Environment, run durable.Run, observation PinObservation) Status {
	status := Read(env, run)
	pins := ComparePins(run, observation)
	status.Pins = &pins
	if !pins.Checked {
		status.Unchecked = append(status.Unchecked,
			"whether the run's pinned implementation set matches the current declaration (no current plugin lock was supplied)")
		return status
	}
	if len(pins.Drifts) == 0 {
		return status
	}
	status.Findings = append(status.Findings, Finding{
		Kind:   FindingRunPinMismatch,
		Detail: pinMismatchDetail(pins),
		Source: "run",
	})
	switch status.Step {
	case StepDispatch, StepObserveReconcile, StepResume:
		status.Step = StepStartNewRun
		status.Why = "the run is pinned to an implementation set the current declaration does not resolve, so the run's next step would be refused; a new run under the current declaration is the next explicit decision"
	}
	return status
}

// pinMismatchDetail names the pins that moved, without naming a value the
// caller did not supply.
func pinMismatchDetail(report PinReport) string {
	for _, drift := range report.Drifts {
		switch drift.Kind {
		case PinDriftPluginLockMoved:
			return "the run's plugin-lock pin differs from the current declaration's resolved lock"
		case PinDriftRuntimePolicyMoved:
			return "the run's runtime-policy pin differs from the current declaration's resolved policy"
		case PinDriftRunUnpinned:
			return "the run records no implementation-set pin, so it cannot be continued under the current declaration"
		}
	}
	return "the run's pins differ from the current declaration"
}

// observationBinding returns the single provider binding for one observation
// kind. The rule is the one the observation router applies: exactly one binding
// per kind, because a fragment from two providers would be two answers to the
// same question.
func observationBinding(env environment.Environment, kind deployment.ObservationKind) (core.CanonicalID, error) {
	var bound core.CanonicalID
	for _, binding := range env.ObservationProviders {
		if binding.Kind != kind {
			continue
		}
		if bound != "" {
			return "", fmt.Errorf("environment %s binds more than one observation provider for %s", env.ID, kind)
		}
		bound = binding.Provider
	}
	if bound == "" {
		return "", fmt.Errorf("environment %s binds no observation provider for %s", env.ID, kind)
	}
	return bound, nil
}

// evidenceBinding is observationBinding for evidence gates. Health is the only
// evidence kind the model has, so a gate that names no kind is refused rather
// than matched to the one that exists.
func evidenceBinding(env environment.Environment, kind deployment.EvidenceKind) (core.CanonicalID, error) {
	if kind == "" {
		return "", fmt.Errorf("the gate names no evidence kind")
	}
	var bound core.CanonicalID
	for _, binding := range env.EvidenceProviders {
		if binding.Kind != kind {
			continue
		}
		if bound != "" {
			return "", fmt.Errorf("environment %s binds more than one evidence provider for %s", env.ID, kind)
		}
		bound = binding.Provider
	}
	if bound == "" {
		return "", fmt.Errorf("environment %s binds no evidence provider for %s", env.ID, kind)
	}
	return bound, nil
}

// copyEvents copies a run's event list, keeping an empty list empty rather than
// nil. The copy is what stops a caller from editing the run through the status.
func copyEvents(events []durable.Event) []durable.Event {
	out := make([]durable.Event, len(events))
	copy(out, events)
	return out
}

// copyAttempts copies a run's attempt list. An empty list stays empty for the
// same reason as copyEvents.
func copyAttempts(attempts []executor.Result) []executor.Result {
	out := make([]executor.Result, len(attempts))
	copy(out, attempts)
	return out
}

// decideStep applies the precedence: a configuration defect first, because no
// other step can succeed until it is fixed; then the run's own state.
func decideStep(run durable.Run, status Status, configProblem bool) (Step, string) {
	if configProblem {
		return StepFixConfiguration, "an action the run would take resolves to no usable executor or provider in this declaration, so no dispatch or observation can proceed until it is corrected"
	}
	switch run.Status {
	case durable.RunSucceeded:
		return StepNone, "the run succeeded; no deployment step follows"
	case durable.RunAborted:
		return StepNone, "the run was aborted; resuming it would continue a run an operator stopped"
	case durable.RunBlocked:
		return StepFixConfiguration, "the run was blocked on a finding that this declaration still does not satisfy"
	case durable.RunNeedsRecovery:
		return StepDecideRecovery, "the run stopped in a state that needs an explicit recovery decision"
	case durable.RunRecoveryPlanned:
		if run.RecoveryOf != nil {
			return StepNone, "this run is itself a recovery run; its parent carries the recovery state"
		}
		return StepStartPlannedRecovery, "a recovery decision was recorded but no recovery run is linked to it"
	case durable.RunPaused:
		return StepResume, "the run is paused and the declaration satisfies its ready actions"
	case durable.RunReady:
		if len(status.ReadyCommands) == 0 {
			return StepFixConfiguration, "the run is ready but no ready action resolves to an executor, so there is nothing to dispatch"
		}
		return StepDispatch, "the run has ready actions and each resolves to exactly one bound executor"
	default:
		return StepObserveReconcile, "the run waits for observed state or gate evidence, and the environment binds the providers it needs"
	}
}

// isAmbiguous reports whether a routing failure is the ambiguity case. Routing
// returns one error type with a message; the wording is the only signal, so it is
// matched in one place rather than in every caller.
func isAmbiguous(err error) bool {
	return err != nil && strings.Contains(err.Error(), "ambiguous executor bindings")
}

func actionRecord(run durable.Run, id string) (durable.ActionRecord, bool) {
	for _, rec := range run.Actions {
		if rec.ID == id {
			return rec, true
		}
	}
	return durable.ActionRecord{}, false
}

// recoveryDetail names the recorded recovery state, or the gap that there is none.
func recoveryDetail(run durable.Run) string {
	if run.Recovery == nil {
		return fmt.Sprintf("run %s is %s with no recorded recovery decision", run.RunID, run.Status)
	}
	return fmt.Sprintf("run %s recorded recovery strategy %s for action %s", run.RunID, run.Recovery.Strategy, run.Recovery.ActionID)
}

// EnvironmentConfiguration is the configuration part of the read: what the
// declaration binds, counted by the role each binding plays. It answers "is this
// environment configured for deployment at all" without a run.
type EnvironmentConfiguration struct {
	Environment  core.CanonicalID `json:"environment"`
	Executors    int              `json:"executorBindings"`
	Observations int              `json:"observationProviderBindings"`
	Evidence     int              `json:"evidenceProviderBindings"`
	Applications int              `json:"applicationDatabaseBindings"`
	Instances    int              `json:"databaseInstances"`
	// Gaps name the roles the declaration binds nothing for. TEI never infers an
	// executor or provider from a technology name, so an unbound role has no
	// default and a run action that needs it can never resolve.
	Gaps []string `json:"gaps"`
}

// Configured summarizes one environment declaration without a run.
func Configured(env environment.Environment) EnvironmentConfiguration {
	config := EnvironmentConfiguration{
		Environment:  env.ID,
		Executors:    len(env.DeploymentExecutors),
		Observations: len(env.ObservationProviders),
		Evidence:     len(env.EvidenceProviders),
		Applications: len(env.Bindings),
		Instances:    len(env.Instances),
		Gaps:         []string{},
	}
	if config.Executors == 0 {
		config.Gaps = append(config.Gaps, "no deployment executor is bound, so no deployment action can be dispatched")
	}
	if config.Observations == 0 {
		config.Gaps = append(config.Gaps, "no observation provider is bound, so a run that waits for observed state cannot be reconciled")
	}
	if config.Evidence == 0 {
		config.Gaps = append(config.Gaps, "no evidence provider is bound, so a rollout health gate cannot be collected")
	}
	if config.Instances == 0 {
		config.Gaps = append(config.Gaps, "no database instance is declared, so an application database binding has nothing to point at")
	}
	// Each action kind names the observation surface that reconciles it
	// (deployment.ObservationForAction). A declaration that binds only one kind
	// cannot reconcile a run whose actions need the other, so the kind-level gap
	// is stated here, before a run is loaded: an operator reading the declaration
	// learns what it can support without first building a run.
	if config.Observations > 0 {
		for _, kind := range []deployment.ObservationKind{deployment.ObservationApplicationRuntime, deployment.ObservationDatabaseState} {
			if _, err := observationBinding(env, kind); err != nil {
				config.Gaps = append(config.Gaps, fmt.Sprintf("no observation provider is bound for %s, so a run whose actions wait for it cannot be reconciled", kind))
			}
		}
	}
	return config
}

// Deployable reports whether the declaration can dispatch any action at all.
// It is not a claim that the environment works: only that the declaration has
// something to resolve against.
func (c EnvironmentConfiguration) Deployable() bool { return c.Executors > 0 }

// ObservationForAction is re-exported so a caller reading a status does not have
// to import the deployment package for one lookup.
func ObservationForAction(kind deployment.ActionKind) (deployment.ObservationKind, bool) {
	return deployment.ObservationForAction(kind)
}

// CommandForAction is re-exported for the same reason.
func CommandForAction(rec durable.ActionRecord) (executor.Command, bool) {
	return durable.CommandForAction(rec)
}
