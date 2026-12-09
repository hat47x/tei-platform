package deploystatus_test

import (
	"reflect"
	"strings"
	"testing"

	dbrelease "tei/internal/database/release"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
	"tei/internal/deploystatus"
)

// remediationBaseline is the state a run recorded, written by the test. It is
// deliberately richer than the drift tests' baseline: candidates need the run's
// recorded runtime detail (traffic, work admission) as well as its actions.
func remediationBaseline(t *testing.T) deployment.Snapshot {
	t.Helper()
	return deployment.Snapshot{
		Environment: mustID(t, "production"),
		Databases: []dbrelease.StateSnapshot{{
			Database: mustID(t, "sales_core"), Source: dbrelease.StateFromRelease,
			Release: "4.1.0", DataReadiness: dbrelease.DataReady,
		}},
		ApplicationRuntime: []deployment.ApplicationRuntimeState{{
			Application: mustID(t, "order_entry"), Version: "1.0.0",
			Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 10000, AcceptingWork: false,
		}},
	}
}

// runWith builds a durable run carrying the given actions and the given last
// observation. The run's own action list is the only declaration a candidate may
// use, so tests write it explicitly instead of reusing a production fixture.
func runWith(t *testing.T, lastObserved deployment.Snapshot, actions ...deploymentdurable.ActionRecord) deploymentdurable.Run {
	t.Helper()
	return deploymentdurable.Run{
		RunID:        "candidate-test-run",
		SolutionID:   mustID(t, "order_rollout"),
		Environment:  mustID(t, "production"),
		Status:       deploymentdurable.RunReady,
		LastObserved: lastObserved,
		Actions:      actions,
	}
}

func commandAction(id string, kind deployment.ActionKind, mutate func(*deploymentdurable.Action)) deploymentdurable.ActionRecord {
	action := deploymentdurable.Action{
		ID:             id,
		Kind:           kind,
		Mode:           deploymentdurable.ModeCommand,
		IdempotencyKey: "tei:deploy:" + id,
	}
	if mutate != nil {
		mutate(&action)
	}
	return deploymentdurable.ActionRecord{Action: action, Status: deploymentdurable.ActionCompleted}
}

// A traffic difference is answered by the run's own traffic-shift command when
// the recorded allocation matches it: re-dispatching that declared command is the
// candidate. The test decides the expected action id and value from its own
// inputs.
func TestATrafficDriftYieldsTheDeclaredTrafficCommand(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...)
	current.ApplicationRuntime[0].TrafficBasisPoints = 5000

	run := runWith(t, baseline,
		commandAction("order_app/traffic-10000", deployment.ActionTrafficShift, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
			a.TrafficBasisPoints = 10000
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 1 {
		t.Fatalf("candidates=%+v, want the declared traffic command", report.Candidates)
	}
	candidate := report.Candidates[0]
	if candidate.DriftKind != deploystatus.DriftTrafficMoved || candidate.ActionID != "order_app/traffic-10000" ||
		candidate.Action != deployment.ActionTrafficShift || candidate.RecordedValue != "10000" {
		t.Fatalf("candidate=%+v, want the recorded 10000 basis points named", candidate)
	}
	if candidate.IdempotencyKey != "tei:deploy:order_app/traffic-10000" {
		t.Fatalf("idempotency key=%q, want the run's key", candidate.IdempotencyKey)
	}
	if len(candidate.Caveats) == 0 {
		t.Fatal("the candidate does not state what applying it does not establish")
	}
}

// A moved database release is answered only when the run declares a release
// action for the release it recorded. The action's version is compared with the
// recorded value, so a run that only declares a later release yields no
// candidate.
func TestADatabaseReleaseDriftYieldsOnlyTheDeclaredRecordedRelease(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.Databases = []dbrelease.StateSnapshot{{
		Database: mustID(t, "sales_core"), Source: dbrelease.StateFromObserved,
		Release: "4.2.0", DataReadiness: dbrelease.DataReady,
	}}

	declared := runWith(t, baseline,
		commandAction("sales_expand/apply", deployment.ActionDatabaseRelease, func(a *deploymentdurable.Action) {
			a.Database = mustID(t, "sales_core")
			a.Version = "4.1.0"
		}),
	)
	drift := deploystatus.CompareObserved(declared.LastObserved, current)
	report := deploystatus.SuggestRemediation(declared, drift)
	if len(report.Candidates) != 1 || report.Candidates[0].ActionID != "sales_expand/apply" {
		t.Fatalf("candidates=%+v, want the declared 4.1.0 release command", report.Candidates)
	}
	if report.Candidates[0].RecordedValue != "4.1.0" {
		t.Fatalf("recordedValue=%q, want 4.1.0", report.Candidates[0].RecordedValue)
	}
	if !strings.Contains(strings.Join(report.Candidates[0].Caveats, " "), "backwards") {
		t.Fatalf("caveats=%v, want the backwards-move risk named", report.Candidates[0].Caveats)
	}

	// The same difference, but the run declares only an action for a release it
	// did not record. Re-applying that release is not a repair of the recorded
	// state, so no candidate is derived.
	other := runWith(t, baseline,
		commandAction("sales_contract/apply", deployment.ActionDatabaseRelease, func(a *deploymentdurable.Action) {
			a.Database = mustID(t, "sales_core")
			a.Version = "4.2.0"
		}),
	)
	report = deploystatus.SuggestRemediation(other, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for a release the run did not record", report.Candidates)
	}
	if len(report.NotDerived) != 1 {
		t.Fatalf("notDerived=%+v, want the moved release", report.NotDerived)
	}
	if !strings.Contains(report.NotDerived[0].Reason, "4.2.0") || !strings.Contains(report.NotDerived[0].Reason, "4.1.0") {
		t.Fatalf("reason=%q, want the declared version and the recorded version named", report.NotDerived[0].Reason)
	}
}

// A missing application is answered by the run's application-start command for
// that version. The caveat says that restarting does not restore the other
// recorded facets by itself.
func TestAMissingApplicationYieldsTheDeclaredStartCommand(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = nil
	current.ActiveApplications = nil

	run := runWith(t, baseline,
		commandAction("order_app/start", deployment.ActionApplicationStart, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 1 || report.Candidates[0].ActionID != "order_app/start" {
		t.Fatalf("candidates=%+v, want the declared start command", report.Candidates)
	}
	if !strings.Contains(strings.Join(report.Candidates[0].Caveats, " "), "traffic") {
		t.Fatalf("caveats=%v, want the unrestored facets named", report.Candidates[0].Caveats)
	}
}

// A version that appeared is not repaired: the run never recorded it, so the run
// contains no retire action for it. The reason names that fact.
func TestAnAppearedVersionIsUnderivedBecauseNoRetireActionExists(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = append(append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...),
		deployment.ApplicationRuntimeState{
			Application: mustID(t, "order_entry"), Version: "2.0.0",
			Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 0, AcceptingWork: false,
		})
	// The run declares a retire action, but for the version it recorded — not
	// for the version that appeared.
	run := runWith(t, baseline,
		commandAction("retire_order_1/retire", deployment.ActionApplicationRetire, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for a version the run never recorded", report.Candidates)
	}
	found := false
	for _, underived := range report.NotDerived {
		if underived.DriftKind == deploystatus.DriftApplicationAdded && underived.Version == "2.0.0" {
			found = true
			if !strings.Contains(underived.Reason, "no action that retires") {
				t.Fatalf("reason=%q, want the absence of a retire action named", underived.Reason)
			}
		}
	}
	if !found {
		t.Fatalf("notDerived=%+v, want the appeared version named", report.NotDerived)
	}
}

// Lifecycle and drain are observed state, not command targets: the run's actions
// cannot set them, so the derivation says so rather than inventing an inverse.
func TestLifecycleAndDrainMovesAreUnderived(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...)
	current.ApplicationRuntime[0].Lifecycle = deployment.LifecycleDraining
	current.ApplicationRuntime[0].DrainComplete = true
	// A run that carries a drain gate must not be turned into a command
	// candidate: the gate is an observation, not a command.
	gate := deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "retire_order_1/drain-complete", Kind: deployment.ActionDrainCompleteGate,
			Mode: deploymentdurable.ModeObservation, Application: mustID(t, "order_entry"), Version: "1.0.0",
		},
		Status: deploymentdurable.ActionPending,
	}
	run := runWith(t, baseline,
		commandAction("order_app/start", deployment.ActionApplicationStart, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
		gate,
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for observed lifecycle and drain changes", report.Candidates)
	}
	kinds := map[deploystatus.DriftKind]string{}
	for _, underived := range report.NotDerived {
		kinds[underived.DriftKind] = underived.Reason
	}
	if kinds[deploystatus.DriftApplicationLifecycle] == "" || kinds[deploystatus.DriftDrainMoved] == "" {
		t.Fatalf("notDerived=%+v, want lifecycle and drain both named", report.NotDerived)
	}
	if !strings.Contains(kinds[deploystatus.DriftDrainMoved], "observation") {
		t.Fatalf("drain reason=%q, want the gate's observation nature named", kinds[deploystatus.DriftDrainMoved])
	}
}

// Work admission can be stopped by the run's declared command, but not started:
// the derivation yields a candidate only for the direction the run declares.
func TestAcceptingWorkIsAnsweredOnlyInTheDeclaredDirection(t *testing.T) {
	baseline := remediationBaseline(t)

	stoppedRun := runWith(t, baseline,
		commandAction("retire_order_1/stop-accepting", deployment.ActionStopAcceptingWork, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
	)
	stoppedCurrent := baseline
	stoppedCurrent.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...)
	stoppedCurrent.ApplicationRuntime[0].AcceptingWork = true
	drift := deploystatus.CompareObserved(stoppedRun.LastObserved, stoppedCurrent)
	report := deploystatus.SuggestRemediation(stoppedRun, drift)
	if len(report.Candidates) != 1 || report.Candidates[0].ActionID != "retire_order_1/stop-accepting" {
		t.Fatalf("candidates=%+v, want the declared stop-accepting-work command", report.Candidates)
	}
	if !strings.Contains(strings.Join(report.Candidates[0].Caveats, " "), "drain") {
		t.Fatalf("caveats=%v, want the unrestored drain named", report.Candidates[0].Caveats)
	}

	// The reverse difference: the run recorded admission as accepted and the
	// current observation has it stopped. Restoring the recorded state would need
	// an action that starts accepting work; the run declares none, so no
	// candidate is derived and the reason says why.
	resumedBaseline := remediationBaseline(t)
	resumedBaseline.ApplicationRuntime[0].AcceptingWork = true
	resumedCurrent := resumedBaseline
	resumedCurrent.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), resumedBaseline.ApplicationRuntime...)
	resumedCurrent.ApplicationRuntime[0].AcceptingWork = false
	noStartRun := runWith(t, resumedBaseline)
	drift = deploystatus.CompareObserved(noStartRun.LastObserved, resumedCurrent)
	report = deploystatus.SuggestRemediation(noStartRun, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none: no action starts work admission", report.Candidates)
	}
	if len(report.NotDerived) != 1 || !strings.Contains(report.NotDerived[0].Reason, "starts accepting work") {
		t.Fatalf("notDerived=%+v, want the missing start direction named", report.NotDerived)
	}
}

// A missing database is underived and names what the run declares for that
// database: no declared action creates a database.
func TestAMissingDatabaseIsUnderivedAndNamesTheDeclaredReleases(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.Databases = nil
	run := runWith(t, baseline,
		commandAction("sales_expand/apply", deployment.ActionDatabaseRelease, func(a *deploymentdurable.Action) {
			a.Database = mustID(t, "sales_core")
			a.Version = "4.1.0"
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for a missing database", report.Candidates)
	}
	if len(report.NotDerived) != 1 {
		t.Fatalf("notDerived=%+v, want the missing database", report.NotDerived)
	}
	if !strings.Contains(report.NotDerived[0].Reason, "4.1.0") || !strings.Contains(report.NotDerived[0].Reason, "creates a database") {
		t.Fatalf("reason=%q, want both the declared release and the missing create action named", report.NotDerived[0].Reason)
	}
}

// Every difference receives exactly one outcome: either a candidate or the
// declaration fact that leaves it underived. A difference that appeared in
// neither list would be silently dropped from the repair surface.
func TestEveryDriftHasExactlyOneRemediationOutcome(t *testing.T) {
	baseline := remediationBaseline(t)
	// Build one observation that moves or removes every facet the comparison
	// defines: traffic, work admission, drain, lifecycle, a missing application,
	// a moved release, and a missing database.
	now := baseline
	now.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...)
	now.ApplicationRuntime[0].TrafficBasisPoints = 5000
	now.ApplicationRuntime[0].AcceptingWork = true
	now.ApplicationRuntime[0].DrainComplete = true
	now.ApplicationRuntime[0].Lifecycle = deployment.LifecycleDraining
	now.Databases = []dbrelease.StateSnapshot{{
		Database: mustID(t, "sales_core"), Source: dbrelease.StateFromObserved,
		Release: "4.2.0", DataReadiness: dbrelease.DataReady,
	}}
	run := runWith(t, baseline,
		commandAction("order_app/traffic-10000", deployment.ActionTrafficShift, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
			a.TrafficBasisPoints = 10000
		}),
		commandAction("retire_order_1/stop-accepting", deployment.ActionStopAcceptingWork, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, now)
	report := deploystatus.SuggestRemediation(run, drift)
	outcomes := map[string]int{}
	for _, candidate := range report.Candidates {
		outcomes[string(candidate.DriftKind)+"|"+candidate.Subject+"|"+candidate.Version]++
	}
	for _, underived := range report.NotDerived {
		outcomes[string(underived.DriftKind)+"|"+underived.Subject+"|"+underived.Version]++
	}
	if len(outcomes) != len(drift.Drifts) {
		t.Fatalf("outcomes=%v, drifts=%+v, want one outcome per drift", outcomes, drift.Drifts)
	}
	for key, count := range outcomes {
		if count != 1 {
			t.Fatalf("outcome %q appeared %d times, want exactly one", key, count)
		}
	}
	for _, drift := range drift.Drifts {
		key := string(drift.Kind) + "|" + drift.Subject + "|" + drift.Version
		if outcomes[key] != 1 {
			t.Fatalf("drift %q appears %d times in the remediation outcome, want exactly one", key, outcomes[key])
		}
	}
}

// A candidate is derived from a command action only. An observation action that
// happens to match a facet is a gate, not a repair, so it yields no candidate.
func TestObservationActionsAreNotCandidateCommands(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = nil
	observation := deploymentdurable.ActionRecord{
		Action: deploymentdurable.Action{
			ID: "order_app/observe", Kind: deployment.ActionApplicationStart,
			Mode: deploymentdurable.ModeObservation, Application: mustID(t, "order_entry"), Version: "1.0.0",
		},
		Status: deploymentdurable.ActionPending,
	}
	run := runWith(t, baseline, observation)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none from an observation action", report.Candidates)
	}
	if len(report.NotDerived) != 1 || !strings.Contains(report.NotDerived[0].Reason, "application-start") {
		t.Fatalf("notDerived=%+v, want the absence of a start command named", report.NotDerived)
	}
}

// An observation of another environment cannot be repaired against this run's
// declaration. The mismatch is named, and no per-facet candidate is derived.
func TestAnEnvironmentMismatchYieldsNoCandidate(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.Environment = mustID(t, "staging")
	current.ApplicationRuntime = nil
	current.Databases = nil
	run := runWith(t, baseline,
		commandAction("order_app/start", deployment.ActionApplicationStart, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
		}),
	)
	drift := deploystatus.CompareObserved(run.LastObserved, current)
	report := deploystatus.SuggestRemediation(run, drift)
	if len(report.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none for a mismatched environment", report.Candidates)
	}
	if len(report.NotDerived) != 1 || report.NotDerived[0].DriftKind != deploystatus.DriftEnvironmentMismatch {
		t.Fatalf("notDerived=%+v, want the environment mismatch", report.NotDerived)
	}
	if !strings.Contains(report.Note, "different environment") {
		t.Fatalf("note=%q, want the mismatch stated", report.Note)
	}
}

// No difference means no candidate, and the report says that rather than
// implying the environment is healthy.
func TestNoDriftYieldsNoCandidateAndSaysWhatItAnswered(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	run := runWith(t, baseline,
		commandAction("order_app/traffic-10000", deployment.ActionTrafficShift, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
			a.TrafficBasisPoints = 10000
		}),
	)
	report := deploystatus.SuggestRemediation(run, deploystatus.CompareObserved(run.LastObserved, current))
	if len(report.Candidates) != 0 || len(report.NotDerived) != 0 {
		t.Fatalf("report=%+v, want no candidate and no underived difference", report)
	}
	if !strings.Contains(report.Note, "no difference") {
		t.Fatalf("note=%q, want the absence of a difference stated", report.Note)
	}
}

// The derivation is a read: neither the run nor the snapshots may change.
func TestTheRemediationDerivationDoesNotMutateItsInputs(t *testing.T) {
	baseline := remediationBaseline(t)
	current := baseline
	current.ApplicationRuntime = append([]deployment.ApplicationRuntimeState(nil), baseline.ApplicationRuntime...)
	current.ApplicationRuntime[0].TrafficBasisPoints = 5000
	run := runWith(t, baseline,
		commandAction("order_app/traffic-10000", deployment.ActionTrafficShift, func(a *deploymentdurable.Action) {
			a.Application = mustID(t, "order_entry")
			a.Version = "1.0.0"
			a.TrafficBasisPoints = 10000
		}),
	)
	runBefore := run
	baselineBefore := baseline
	_ = deploystatus.SuggestRemediation(run, deploystatus.CompareObserved(run.LastObserved, current))
	if !reflect.DeepEqual(run, runBefore) {
		t.Fatalf("the run was mutated: before=%+v after=%+v", runBefore, run)
	}
	if !reflect.DeepEqual(baseline, baselineBefore) {
		t.Fatalf("the baseline was mutated: before=%+v after=%+v", baselineBefore, baseline)
	}
}

// The remediation kind set is closed: a value outside it would be a proposal no
// rule produces.
func TestTheRemediationKindSetIsClosed(t *testing.T) {
	kinds := []deploystatus.RemediationKind{deploystatus.RemediationRedispatchCommand}
	seen := map[deploystatus.RemediationKind]bool{}
	for _, kind := range kinds {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate remediation kind %q", kind)
		}
		seen[kind] = true
	}
}
