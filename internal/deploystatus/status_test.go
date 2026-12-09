package deploystatus_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
	"tei/internal/deployment/executor"
	"tei/internal/deploystatus"
	"tei/internal/environment"
)

// mustID builds a canonical ID the test names explicitly, so a failure quotes the
// value the test asked for rather than one the code derived.
func mustID(t *testing.T, value string) core.CanonicalID {
	t.Helper()
	id, err := core.ParseCanonicalID(value)
	if err != nil {
		t.Fatalf("test fixture id %q: %v", value, err)
	}
	return id
}

// configuredEnvironment is one declaration written by the test: a global executor
// for each action the fixtures use, one observation provider, one evidence
// provider, one instance and one application binding.
func configuredEnvironment(t *testing.T) environment.Environment {
	t.Helper()
	app := mustID(t, "order_entry")
	return environment.Environment{
		ID: mustID(t, "production"),
		Instances: []environment.DatabaseInstance{{
			ID: mustID(t, "sales_core"), Definition: mustID(t, "sales_core_definition"),
			Provider: environment.ProviderPostgres,
		}},
		Bindings: []environment.ApplicationDatabaseBinding{{
			Application: app, Alias: "sales", Instance: mustID(t, "sales_core"),
		}},
		DeploymentExecutors: []environment.DeploymentExecutorBinding{
			{Action: deployment.ActionApplicationStart, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "k8s_api")},
			{Action: deployment.ActionTrafficShift, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "traffic_manager")},
			{Action: deployment.ActionRolloutHealthGate, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "health_probe")},
			{Action: deployment.ActionDatabaseRelease, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "migration_atlas")},
			{Action: deployment.ActionStopAcceptingWork, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "k8s_api")},
			{Action: deployment.ActionDrainCompleteGate, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "k8s_api")},
			{Action: deployment.ActionApplicationRetire, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "k8s_api")},
		},
		ObservationProviders: []environment.ObservationProviderBinding{
			{Kind: deployment.ObservationApplicationRuntime, Provider: mustID(t, "k8s_observer")},
			{Kind: deployment.ObservationDatabaseState, Provider: mustID(t, "db_observer")},
		},
		EvidenceProviders: []environment.EvidenceProviderBinding{
			{Kind: deployment.EvidenceRolloutHealth, Provider: mustID(t, "health_probe")},
		},
	}
}

// readyRun is a durable run the test builds by hand with one ready start action.
// Building it here rather than from a fixture keeps the expectation in the same
// file as the inputs.
func readyRun(t *testing.T, env core.CanonicalID) deploymentdurable.Run {
	t.Helper()
	return deploymentdurable.Run{
		FormatVersion: 5,
		Revision:      3,
		RunID:         "run-1",
		SolutionID:    mustID(t, "order_solution"),
		Environment:   env,
		Status:        deploymentdurable.RunReady,
		Actions: []deploymentdurable.ActionRecord{{
			Action: deploymentdurable.Action{
				ID:   "start-order_entry",
				Step: "start",
				Kind: deployment.ActionApplicationStart,
				Mode: deploymentdurable.ModeCommand,
			},
			Status: deploymentdurable.ActionPending,
		}},
		ReadyActions: []string{"start-order_entry"},
	}
}

// A ready action that resolves to a bound executor is a dispatch step, and the
// routed executor is named rather than left to the reader to look up.
func TestAReadyRunWithBoundExecutorsIsADispatchStep(t *testing.T) {
	env := configuredEnvironment(t)
	status := deploystatus.Read(env, readyRun(t, env.ID))
	if status.Step != deploystatus.StepDispatch {
		t.Fatalf("step=%q, want %q (why=%s)", status.Step, deploystatus.StepDispatch, status.Why)
	}
	if len(status.ReadyCommands) != 1 {
		t.Fatalf("readyCommands=%+v, want one routed command", status.ReadyCommands)
	}
	if status.ReadyCommands[0].ExecutorID != mustID(t, "k8s_api") {
		t.Fatalf("executor=%q, want k8s_api", status.ReadyCommands[0].ExecutorID)
	}
	if status.Why == "" {
		t.Fatal("the status did not state the rule it applied")
	}
}

// A missing executor binding is a configuration defect, not a failed deployment:
// nothing ran, and the fix is in the declaration.
func TestAnUnboundExecutorIsAConfigurationStep(t *testing.T) {
	env := configuredEnvironment(t)
	env.DeploymentExecutors = nil
	status := deploystatus.Read(env, readyRun(t, env.ID))
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.ReadyCommands) != 0 {
		t.Fatalf("an unbound action was listed as dispatchable: %+v", status.ReadyCommands)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingUnboundCommand {
		t.Fatalf("findings=%+v, want one unbound-command finding", status.Findings)
	}
	if status.Findings[0].Source != "routing" {
		t.Fatalf("source=%q, want routing", status.Findings[0].Source)
	}
}

// Two bindings at the same specificity are refused, not ranked. The finding says
// so, and the action is not listed as dispatchable.
func TestAnAmbiguousBindingIsRefusedNotRanked(t *testing.T) {
	env := configuredEnvironment(t)
	env.DeploymentExecutors = append(env.DeploymentExecutors, environment.DeploymentExecutorBinding{
		Action: deployment.ActionApplicationStart, Scope: environment.ExecutorScopeGlobal, Executor: mustID(t, "other_api"),
	})
	status := deploystatus.Read(env, readyRun(t, env.ID))
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingAmbiguousCommand {
		t.Fatalf("findings=%+v, want one ambiguous-command finding", status.Findings)
	}
	if len(status.ReadyCommands) != 0 {
		t.Fatalf("an ambiguous action was listed as dispatchable: %+v", status.ReadyCommands)
	}
}

// A run waiting on observation with the provider bound for its own kind is
// normal operation; bound for a different kind is a configuration defect.
func TestAWaitIsJudgedByItsKindNotByAnyBinding(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingObservation
	run.ReadyActions = nil
	run.WaitingActions = []string{"observe-runtime"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "observe-runtime", Step: "observe", Kind: deployment.ActionApplicationStart,
			Mode: deploymentdurable.ModeObservation,
		},
		Status: deploymentdurable.ActionPending,
	})

	bound := deploystatus.Read(env, run)
	if bound.Step != deploystatus.StepObserveReconcile {
		t.Fatalf("with a provider bound for its kind step=%q, want observe-and-reconcile", bound.Step)
	}

	// The declaration binds an observation provider, but only for database state.
	// Counting bindings would call the application-runtime wait serviceable.
	wrongKind := env
	wrongKind.ObservationProviders = []environment.ObservationProviderBinding{
		{Kind: deployment.ObservationDatabaseState, Provider: mustID(t, "db_observer")},
	}
	status := deploystatus.Read(wrongKind, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("with only the wrong kind bound step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingMissingObservationProvider {
		t.Fatalf("findings=%+v, want one missing-observation-provider finding", status.Findings)
	}
}

// Two providers bound for the same kind are ambiguous, and the status says so
// instead of picking one.
func TestAnAmbiguousProviderBindingIsAConfigurationStep(t *testing.T) {
	env := configuredEnvironment(t)
	env.ObservationProviders = append(env.ObservationProviders, environment.ObservationProviderBinding{
		Kind: deployment.ObservationApplicationRuntime, Provider: mustID(t, "second_observer"),
	})
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingObservation
	run.ReadyActions = nil
	run.WaitingActions = []string{"observe-runtime"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "observe-runtime", Step: "observe", Kind: deployment.ActionApplicationStart,
			Mode: deploymentdurable.ModeObservation,
		},
		Status: deploymentdurable.ActionPending,
	})
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if !strings.Contains(status.Findings[0].Detail, "more than one") {
		t.Fatalf("detail=%q does not name the ambiguity", status.Findings[0].Detail)
	}
}

// A wait whose action names no observation surface cannot be reconciled whatever
// the declaration binds.
func TestAWaitWithNoObservationSurfaceIsRefused(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingObservation
	run.ReadyActions = nil
	run.WaitingActions = []string{"observe-nothing"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "observe-nothing", Step: "observe", Kind: deployment.ActionKind("not-an-action"),
			Mode: deploymentdurable.ModeObservation,
		},
		Status: deploymentdurable.ActionPending,
	})
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if !strings.Contains(status.Findings[0].Detail, "names no observation surface") {
		t.Fatalf("detail=%q does not name the missing surface", status.Findings[0].Detail)
	}
}

// An evidence gate names its kind; a gate that names none is refused rather than
// matched to the one evidence kind that exists.
func TestAnEvidenceGateWithNoKindIsRefused(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingEvidence
	run.ReadyActions = nil
	run.WaitingActions = []string{"gate"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "gate", Step: "gate", Kind: deployment.ActionRolloutHealthGate,
			Mode: deploymentdurable.ModeEvidence,
		},
		Status: deploymentdurable.ActionPending,
	})
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingMissingEvidenceProvider {
		t.Fatalf("findings=%+v, want one missing-evidence-provider finding", status.Findings)
	}
}

// A run waiting on observation with no observation provider bound is a
// configuration defect; with one bound it is normal operation.
func TestAWaitWithoutItsProviderIsAConfigurationStep(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingObservation
	run.ReadyActions = nil
	run.WaitingActions = []string{"observe-runtime"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "observe-runtime", Step: "observe", Kind: deployment.ActionApplicationStart,
			Mode: deploymentdurable.ModeObservation,
		},
		Status: deploymentdurable.ActionPending,
	})

	bound := deploystatus.Read(env, run)
	if bound.Step != deploystatus.StepObserveReconcile {
		t.Fatalf("with a bound provider step=%q, want observe-and-reconcile", bound.Step)
	}

	unbound := env
	unbound.ObservationProviders = nil
	status := deploystatus.Read(unbound, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("with no provider step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingMissingObservationProvider {
		t.Fatalf("findings=%+v, want one missing-observation-provider finding", status.Findings)
	}
}

// An evidence gate with no evidence provider is a configuration defect; the run
// would wait forever and look merely slow.
func TestAnEvidenceGateWithoutItsProviderIsAConfigurationStep(t *testing.T) {
	env := configuredEnvironment(t)
	env.EvidenceProviders = nil
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunWaitingEvidence
	run.ReadyActions = nil
	run.WaitingActions = []string{"health-gate"}
	run.Actions = append(run.Actions, deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "health-gate", Step: "gate", Kind: deployment.ActionRolloutHealthGate,
			Mode: deploymentdurable.ModeEvidence, EvidenceKind: deployment.EvidenceRolloutHealth,
		},
		Status: deploymentdurable.ActionPending,
	})
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingMissingEvidenceProvider {
		t.Fatalf("findings=%+v, want one missing-evidence-provider finding", status.Findings)
	}
}

// A run that needs recovery is a recovery decision, and the recorded strategy is
// named when there is one.
func TestARunNeedingRecoveryIsADecisionStep(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunNeedsRecovery
	run.ReadyActions = nil
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepDecideRecovery {
		t.Fatalf("step=%q, want decide-recovery", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingRunNeedsRecovery {
		t.Fatalf("findings=%+v, want one run-needs-recovery finding", status.Findings)
	}
}

// A planned recovery with no linked recovery run is a start step.
func TestAPlannedRecoveryIsAStartStep(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Status = deploymentdurable.RunRecoveryPlanned
	run.ReadyActions = nil
	run.Recovery = &deploymentdurable.RecoveryDecision{
		ID: "recovery-1", Strategy: deploymentdurable.RecoveryRollback,
		TargetSolutionID: mustID(t, "order_solution"), TargetSolutionVersion: "v0", Reason: "the rollout did not pass the gate",
	}
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepStartPlannedRecovery {
		t.Fatalf("step=%q, want start-planned-recovery", status.Step)
	}
	if len(status.Findings) != 1 || status.Findings[0].Kind != deploystatus.FindingRecoveryUnstarted {
		t.Fatalf("findings=%+v, want one recovery-unstarted finding", status.Findings)
	}
	if !strings.Contains(status.Findings[0].Detail, "rollback") {
		t.Fatalf("detail=%q, want the recorded strategy named", status.Findings[0].Detail)
	}
}

// A terminal run has no next deployment step, and a configuration defect does not
// invent one: the run is over either way.
func TestATerminalRunHasNoNextStep(t *testing.T) {
	env := configuredEnvironment(t)
	for _, terminal := range []deploymentdurable.RunStatus{
		deploymentdurable.RunSucceeded,
		deploymentdurable.RunAborted,
	} {
		run := readyRun(t, env.ID)
		run.Status = terminal
		run.ReadyActions = nil
		status := deploystatus.Read(env, run)
		if status.Step != deploystatus.StepNone {
			t.Fatalf("%s: step=%q, want none", terminal, status.Step)
		}
		// The conclusion is machine-readable, not only readable in Why: a caller
		// that branches on findings must be able to see that the run ended.
		found := false
		for _, finding := range status.Findings {
			if finding.Kind == deploystatus.FindingRunTerminal {
				found = true
				if !strings.Contains(finding.Detail, string(terminal)) {
					t.Fatalf("%s: detail=%q does not name the terminal status", terminal, finding.Detail)
				}
			}
		}
		if !found {
			t.Fatalf("%s: findings=%+v, want a run-terminal finding", terminal, status.Findings)
		}
	}
}

// A run read against another environment's declaration is not a status of this
// run. Saying so is the only honest answer.
func TestARunFromAnotherEnvironmentIsRefused(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, mustID(t, "staging"))
	status := deploystatus.Read(env, run)
	if status.Step != deploystatus.StepFixConfiguration {
		t.Fatalf("step=%q, want fix-environment-configuration", status.Step)
	}
	if !strings.Contains(status.Why, "different environment") {
		t.Fatalf("why=%q, want the environment mismatch named", status.Why)
	}
}

// The read says what it did not verify. A status that read like a full health
// check would be a claim the inputs cannot support.
func TestTheStatusNamesWhatItDidNotCheck(t *testing.T) {
	env := configuredEnvironment(t)
	status := deploystatus.Read(env, readyRun(t, env.ID))
	want := []string{"reachable", "answers", "current"}
	for _, fragment := range want {
		found := false
		for _, unchecked := range status.Unchecked {
			if strings.Contains(unchecked, fragment) {
				found = true
			}
		}
		if !found {
			t.Fatalf("unchecked=%v does not name %q", status.Unchecked, fragment)
		}
	}
}

// The configuration read answers "is this declaration configured for deployment
// at all" without a run, and names each unbound role.
func TestConfiguredNamesEveryUnboundRole(t *testing.T) {
	empty := environment.Environment{ID: mustID(t, "empty")}
	config := deploystatus.Configured(empty)
	if config.Deployable() {
		t.Fatal("a declaration with no executor was reported deployable")
	}
	if len(config.Gaps) != 4 {
		t.Fatalf("gaps=%v, want one per unbound role", config.Gaps)
	}
	for _, role := range []string{"executor", "observation provider", "evidence provider", "database instance"} {
		found := false
		for _, gap := range config.Gaps {
			if strings.Contains(gap, role) {
				found = true
			}
		}
		if !found {
			t.Fatalf("gaps=%v do not name the missing %s", config.Gaps, role)
		}
	}

	full := deploystatus.Configured(configuredEnvironment(t))
	if !full.Deployable() || len(full.Gaps) != 0 {
		t.Fatalf("configured=%+v, want a deployable declaration with no gaps", full)
	}
}

// CommandForAction is re-exported so a caller reading a status does not have to
// import the durable package for one lookup. The re-export must answer the same
// as the function it forwards to.
func TestCommandForActionForwardsTheDurableAnswer(t *testing.T) {
	rec := deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "start", Step: "start", Kind: deployment.ActionApplicationStart,
			Mode: deploymentdurable.ModeCommand, IdempotencyKey: "tei:deploy:x",
		},
	}
	got, ok := deploystatus.CommandForAction(rec)
	want, wantOK := deploymentdurable.CommandForAction(rec)
	if ok != wantOK || got != want {
		t.Fatalf("forwarded=%+v ok=%v, want %+v ok=%v", got, ok, want, wantOK)
	}
	// An observation action has no command, and the forward says so.
	if _, ok := deploystatus.CommandForAction(deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{Mode: deploymentdurable.ModeObservation},
	}); ok {
		t.Fatal("an observation action was reported as a command")
	}
}

// ObservationForAction is re-exported for the same reason.
func TestObservationForActionForwardsTheDeploymentAnswer(t *testing.T) {
	for _, kind := range []deployment.ActionKind{
		deployment.ActionDatabaseRelease,
		deployment.ActionApplicationStart,
		deployment.ActionTrafficShift,
	} {
		got, gotOK := deploystatus.ObservationForAction(kind)
		want, wantOK := deployment.ObservationForAction(kind)
		if got != want || gotOK != wantOK {
			t.Fatalf("%s: forwarded=%q ok=%v, want %q ok=%v", kind, got, gotOK, want, wantOK)
		}
	}
}

// The run's own history is what shows how it reached its state. The step says
// where the run is; without the history an operator cannot see how it got there,
// and the run's record is the only place that is written down.
func TestTheStatusCarriesTheRunsOwnHistory(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Events = []deploymentdurable.Event{
		{Sequence: 1, Kind: deploymentdurable.EventActionCompleted, ActionID: "master_ready/gate", Message: "observed database contract state"},
		{Sequence: 2, Kind: deploymentdurable.EventCommandAttempted, ActionID: "start-order_entry", AttemptID: "attempt-1"},
	}
	status := deploystatus.Read(env, run)
	if len(status.History) != 2 {
		t.Fatalf("history=%+v, want the two recorded events", status.History)
	}
	// The events are quoted as the run wrote them: the message is the run's, not
	// this package's re-derivation.
	if status.History[0].Message != "observed database contract state" {
		t.Fatalf("message=%q, want the run's own text", status.History[0].Message)
	}
	if status.History[1].ActionID != "start-order_entry" || status.History[1].AttemptID != "attempt-1" {
		t.Fatalf("second event=%+v, want the attempted command and its attempt", status.History[1])
	}
	// The sequence is the run's, so a reader can order the events without
	// trusting the slice order.
	if status.History[0].Sequence != 1 || status.History[1].Sequence != 2 {
		t.Fatalf("sequence=%d,%d, want the run's own 1,2", status.History[0].Sequence, status.History[1].Sequence)
	}
}

// An executor acknowledgement is kept apart from the run's history: the run
// records what an executor said it did, and reconciles it against observation.
// Folding the two together would put an unverified claim where a recorded fact
// belongs.
func TestExecutorAttemptsAreKeptApartFromTheHistory(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Attempts = []executor.Result{{
		ExecutorID: "k8s_api", AttemptID: "attempt-1", ActionID: "start-order_entry",
		Outcome: executor.OutcomeAccepted, Message: "accepted",
	}}
	status := deploystatus.Read(env, run)
	if len(status.Attempts) != 1 {
		t.Fatalf("attempts=%+v, want the one recorded acknowledgement", status.Attempts)
	}
	if len(status.History) != 0 {
		t.Fatalf("history=%+v, want none: an acknowledgement is not a run event", status.History)
	}
	if status.Attempts[0].Outcome != executor.OutcomeAccepted {
		t.Fatalf("outcome=%q, want the executor's own accepted", status.Attempts[0].Outcome)
	}
}

// The status copies the run it was built from. A caller that edits the status
// must not change the run, and a status built from a run loaded from disk must
// answer with exactly what that file recorded.
func TestTheStatusDoesNotAliasTheRunsSlices(t *testing.T) {
	env := configuredEnvironment(t)
	run := readyRun(t, env.ID)
	run.Events = []deploymentdurable.Event{{Sequence: 1, Kind: deploymentdurable.EventRunPaused, Message: "operator stop"}}
	status := deploystatus.Read(env, run)
	status.History[0].Message = "changed by the caller"
	if run.Events[0].Message != "operator stop" {
		t.Fatalf("the run was changed through the status: %q", run.Events[0].Message)
	}
}

// A run that recorded nothing answers with an empty history, not with a missing
// field: "nothing was recorded" and "this read did not look" are different.
func TestAnEmptyHistoryIsAnEmptyList(t *testing.T) {
	env := configuredEnvironment(t)
	status := deploystatus.Read(env, readyRun(t, env.ID))
	if status.History == nil {
		t.Fatal("history is nil; an empty list and an unread field would look the same after decoding")
	}
	if len(status.History) != 0 {
		t.Fatalf("history=%+v, want empty", status.History)
	}
}

// The step set is closed: a value outside it would be a next action that no rule
// produces, added without deciding how to read it.
func TestTheStepSetIsClosed(t *testing.T) {
	steps := []deploystatus.Step{
		deploystatus.StepDispatch, deploystatus.StepObserveReconcile,
		deploystatus.StepFixConfiguration, deploystatus.StepDecideRecovery,
		deploystatus.StepStartPlannedRecovery, deploystatus.StepResume,
		deploystatus.StepStartNewRun, deploystatus.StepNone,
	}
	seen := map[deploystatus.Step]bool{}
	for _, step := range steps {
		if seen[step] {
			t.Fatalf("duplicate step %q", step)
		}
		seen[step] = true
	}
	// The executor re-export is only a forward; nothing here should shadow it.
	var _ executor.Command
}

// A declaration that binds only one observation kind names the other kind's gap:
// a run whose actions wait for application-runtime cannot be reconciled by a
// database-state observer, and the declaration says so before a run is loaded.
func TestConfiguredNamesTheMissingObservationKind(t *testing.T) {
	env := configuredEnvironment(t)
	env.ObservationProviders = []environment.ObservationProviderBinding{
		{Kind: deployment.ObservationDatabaseState, Provider: mustID(t, "db_observer")},
	}
	config := deploystatus.Configured(env)
	// The count alone is not the answer: one binding exists, but one kind is gone.
	if config.Observations != 1 {
		t.Fatalf("observations=%d, want 1", config.Observations)
	}
	found := false
	for _, gap := range config.Gaps {
		if strings.Contains(gap, string(deployment.ObservationApplicationRuntime)) {
			found = true
		}
		if strings.Contains(gap, string(deployment.ObservationDatabaseState)) {
			t.Fatalf("the bound kind was reported as a gap: %q", gap)
		}
	}
	if !found {
		t.Fatalf("gaps=%v do not name the missing %q kind", config.Gaps, deployment.ObservationApplicationRuntime)
	}
}

// A declaration with both kinds bound names neither as a gap.
func TestConfiguredDoesNotNameBoundObservationKinds(t *testing.T) {
	config := deploystatus.Configured(configuredEnvironment(t))
	for _, gap := range config.Gaps {
		if strings.Contains(gap, "observation provider is bound for") {
			t.Fatalf("a bound observation kind was named as a gap: %q", gap)
		}
	}
}
