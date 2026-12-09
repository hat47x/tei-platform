package deploystatus

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
)

// RemediationKind is the closed vocabulary of candidate repairs this read can
// derive. It names an intent, never an executed effect.
type RemediationKind string

const (
	// RemediationRedispatchCommand means the run's own plan declares a command
	// action whose target value equals what the run recorded. The candidate is
	// to dispatch that declared command again; this read does not dispatch it.
	RemediationRedispatchCommand RemediationKind = "redispatch-declared-command"
)

// Remediation is one candidate repair for one difference.
//
// It is a proposal derived from the run's own action records. It is not a
// decision that the difference is an incident, not an authorization to act, and
// not evidence that the action will restore the recorded state.
type Remediation struct {
	// DriftKind and Subject identify the difference this candidate answers, so a
	// reader can pair a candidate with its drift.
	DriftKind DriftKind `json:"driftKind"`
	Subject   string    `json:"subject"`
	Version   string    `json:"version,omitempty"`
	// Kind is always RemediationRedispatchCommand; the field exists so a caller
	// must read the vocabulary rather than assume one method.
	Kind RemediationKind `json:"kind"`
	// ActionID names the run's action that declares the recorded value. It is
	// the only action identity a candidate may carry: no action outside the run
	// is proposed.
	ActionID string `json:"actionId"`
	// Action is the provider-neutral action kind of that action.
	Action deployment.ActionKind `json:"action"`
	// RecordedValue is the value the run recorded and the action declares. It is
	// present only for facets whose recorded value is a value (traffic basis
	// points, a release version); its absence is not "any value".
	RecordedValue string `json:"recordedValue,omitempty"`
	// IdempotencyKey is the key the run's action declares. Re-dispatching reuses
	// it; whether an executor treats that as a new attempt is not established.
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	// Why states the rule that produced this candidate.
	Why string `json:"why"`
	// Caveats name what applying this candidate does not establish.
	Caveats []string `json:"caveats,omitempty"`
}

// Underived is one difference for which no candidate repair is derived, with the
// declaration fact that leaves it underived.
type Underived struct {
	DriftKind DriftKind `json:"driftKind"`
	Subject   string    `json:"subject"`
	Version   string    `json:"version,omitempty"`
	// Reason names what the run's declaration does or does not contain. It is
	// derived from the run's actions, not from the drift label alone.
	Reason string `json:"reason"`
}

// RemediationReport answers, for every difference, either one candidate repair or
// the declaration fact that leaves it without one. A difference appears in one
// list and not both, so a short candidate list is not read as a clean
// environment.
type RemediationReport struct {
	Candidates []Remediation `json:"candidates"`
	// NotDerived names the differences this derivation could not turn into a
	// candidate. TEI does not invent an inverse action: a missing database, an
	// observed lifecycle, or a version the run never recorded has no declared
	// repair in the run.
	NotDerived []Underived `json:"notDerived"`
	// Note says what the report is and is not.
	Note string `json:"note"`
	// Unchecked names what this derivation did not verify.
	Unchecked []string `json:"unchecked"`
}

// SuggestRemediation derives candidate repairs for the differences in one drift
// report, from the run's own action records and the state it recorded.
//
// The derivation is deliberately narrow: a candidate exists only when the run's
// plan declares a command action whose target value matches what the run
// recorded. Every other difference is named as underived with the reason. TEI
// does not synthesize an inverse operation, create a missing database, or add an
// action the run never declared.
//
// It writes nothing and executes nothing. The caller decides whether a
// difference is an incident and whether a candidate may be applied.
func SuggestRemediation(run deploymentdurable.Run, report DriftReport) RemediationReport {
	out := RemediationReport{
		Candidates: []Remediation{},
		NotDerived: []Underived{},
		Note:       "candidates are proposals derived from the run's own declared command actions; they are not dispatched, not authorized, and not proof that the recorded state can be restored",
		Unchecked: []string{
			"whether a bound executor for each candidate is reachable and currently able to act",
			"whether re-dispatching the run's idempotency key is treated by an executor as a new attempt",
			"whether applying a candidate establishes the recorded state, rather than moving the environment further",
		},
	}
	baseline := run.LastObserved.Normalize()

	// An observation of another environment cannot be compared with, or repaired
	// against, this run's declaration. The drift report says so; repeating the
	// per-facet derivation on mismatched snapshots would answer a question nobody
	// asked, so the mismatch stops the derivation.
	for _, drift := range report.Drifts {
		if drift.Kind != DriftEnvironmentMismatch {
			continue
		}
		out.NotDerived = append(out.NotDerived, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Reason:    "the observation names a different environment than the run; no repair is derived from comparing two environments, and the declaration that would be repaired is not the one the observation describes",
		})
		out.Note = "the observation names a different environment than the run, so no repair is proposed"
		return out
	}

	for _, drift := range report.Drifts {
		candidate, underived, ok := remedyForDrift(run, baseline, drift)
		if ok {
			out.Candidates = append(out.Candidates, candidate)
			continue
		}
		out.NotDerived = append(out.NotDerived, underived)
	}
	if len(out.Candidates) == 0 && len(out.NotDerived) == 0 {
		// No difference was reported, so no repair is proposed. The note still
		// says what was answered: nothing, rather than "the environment is
		// broken".
		out.Note = "no difference was reported, so no repair is proposed; this says nothing about whether the environment is healthy"
	}
	return out
}

// remedyForDrift derives one candidate for one difference, or the fact that
// leaves it underived. The second return value is true when a candidate was
// derived.
func remedyForDrift(run deploymentdurable.Run, baseline deployment.Snapshot, drift Drift) (Remediation, Underived, bool) {
	switch drift.Kind {
	case DriftReleaseMoved:
		if rec, ok := declaringAction(run, deployment.ActionDatabaseRelease, func(rec deploymentdurable.ActionRecord) bool {
			return rec.Database == drift.Database && rec.Version == drift.Recorded
		}); ok {
			return Remediation{
				DriftKind:      drift.Kind,
				Subject:        drift.Subject,
				Kind:           RemediationRedispatchCommand,
				ActionID:       rec.ID,
				Action:         rec.Kind,
				RecordedValue:  drift.Recorded,
				IdempotencyKey: rec.IdempotencyKey,
				Why: fmt.Sprintf(
					"the run declares database-release for %s at %s (action %s), which matches the release it recorded",
					drift.Subject, drift.Recorded, rec.ID),
				Caveats: []string{
					"re-applying the recorded release can move the database backwards when the current release is newer; this derivation does not compare release order or establish that a rollback is supported",
				},
			}, Underived{}, true
		}
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Reason:    underivedDatabaseReleaseReason(run, drift.Database, drift.Recorded),
		}, false

	case DriftDatabaseMissing:
		reason := "the run declares no action that creates a database; a database that is not observed cannot be restored by re-applying a declared release to it"
		if versions := declaredDatabaseReleaseVersions(run, drift.Database); len(versions) > 0 {
			reason = fmt.Sprintf(
				"the run declares database-release for %s at %s, but none of those actions creates a database that is not observed",
				drift.Database, strings.Join(versions, ", "))
		}
		return Remediation{}, Underived{DriftKind: drift.Kind, Subject: drift.Subject, Reason: reason}, false

	case DriftApplicationMissing:
		if rec, ok := declaringAction(run, deployment.ActionApplicationStart, func(rec deploymentdurable.ActionRecord) bool {
			return rec.Application == drift.Application && rec.Version == drift.Version
		}); ok {
			return Remediation{
				DriftKind:      drift.Kind,
				Subject:        drift.Subject,
				Version:        drift.Version,
				Kind:           RemediationRedispatchCommand,
				ActionID:       rec.ID,
				Action:         rec.Kind,
				IdempotencyKey: rec.IdempotencyKey,
				Why: fmt.Sprintf(
					"the run declares application-start for %s@%s (action %s), and the run recorded that version as active",
					drift.Subject, drift.Version, rec.ID),
				Caveats: []string{
					"starting the version again does not by itself restore the recorded traffic, work-admission or drain state",
				},
			}, Underived{}, true
		}
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason: fmt.Sprintf(
				"the run declares no application-start action for %s@%s, so no declared command restarts the version",
				drift.Subject, drift.Version),
		}, false

	case DriftApplicationAdded:
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason: fmt.Sprintf(
				"the run does not record %s@%s, so it declares no action that retires that version; adding a retire action would be a new declaration, which this read does not derive",
				drift.Subject, drift.Version),
		}, false

	case DriftApplicationLifecycle:
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason:    "the run's actions do not command a lifecycle value: application lifecycle is observed state that gates read, not a command target",
		}, false

	case DriftTrafficMoved:
		recorded, ok := applicationVersionState(baseline, drift.Application, drift.Version)
		if !ok {
			return Remediation{}, Underived{
				DriftKind: drift.Kind,
				Subject:   drift.Subject,
				Version:   drift.Version,
				Reason:    "the run recorded no runtime state for this version, so the traffic value to restore is not in the run",
			}, false
		}
		value := fmt.Sprintf("%d", recorded.TrafficBasisPoints)
		if rec, ok := declaringAction(run, deployment.ActionTrafficShift, func(rec deploymentdurable.ActionRecord) bool {
			return rec.Application == drift.Application && rec.Version == drift.Version && rec.TrafficBasisPoints == recorded.TrafficBasisPoints
		}); ok {
			return Remediation{
				DriftKind:      drift.Kind,
				Subject:        drift.Subject,
				Version:        drift.Version,
				Kind:           RemediationRedispatchCommand,
				ActionID:       rec.ID,
				Action:         rec.Kind,
				RecordedValue:  value,
				IdempotencyKey: rec.IdempotencyKey,
				Why: fmt.Sprintf(
					"the run declares traffic-shift for %s@%s to %s basis points (action %s), which matches the traffic it recorded",
					drift.Subject, drift.Version, value, rec.ID),
				Caveats: []string{
					"the declared command sets a traffic value; whether an executor can move traffic back from other versions is not established",
				},
			}, Underived{}, true
		}
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason: fmt.Sprintf(
				"the run declares no traffic-shift action for %s@%s to the recorded %s basis points, so no declared command restores that allocation",
				drift.Subject, drift.Version, value),
		}, false

	case DriftAcceptingWorkMoved:
		recorded, ok := applicationVersionState(baseline, drift.Application, drift.Version)
		if !ok {
			return Remediation{}, Underived{
				DriftKind: drift.Kind,
				Subject:   drift.Subject,
				Version:   drift.Version,
				Reason:    "the run recorded no runtime state for this version, so the work-admission value to restore is not in the run",
			}, false
		}
		if recorded.AcceptingWork {
			return Remediation{}, Underived{
				DriftKind: drift.Kind,
				Subject:   drift.Subject,
				Version:   drift.Version,
				Reason:    "the run recorded this version as accepting work, and the run declares no action that starts accepting work; only stopping work admission is declared",
			}, false
		}
		if rec, ok := declaringAction(run, deployment.ActionStopAcceptingWork, func(rec deploymentdurable.ActionRecord) bool {
			return rec.Application == drift.Application && rec.Version == drift.Version
		}); ok {
			return Remediation{
				DriftKind:      drift.Kind,
				Subject:        drift.Subject,
				Version:        drift.Version,
				Kind:           RemediationRedispatchCommand,
				ActionID:       rec.ID,
				Action:         rec.Kind,
				IdempotencyKey: rec.IdempotencyKey,
				Why: fmt.Sprintf(
					"the run declares stop-accepting-work for %s@%s (action %s), and the run recorded work admission as stopped",
					drift.Subject, drift.Version, rec.ID),
				Caveats: []string{
					"the command stops work admission; it does not drain the version or prove that in-flight work finished",
				},
			}, Underived{}, true
		}
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason: fmt.Sprintf(
				"the run declares no stop-accepting-work action for %s@%s, so no declared command stops work admission",
				drift.Subject, drift.Version),
		}, false

	case DriftDrainMoved:
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason:    "the run's drain action is an observation gate; no declared command sets the drain-complete flag",
		}, false

	default:
		return Remediation{}, Underived{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Version:   drift.Version,
			Reason:    fmt.Sprintf("no candidate rule exists for drift kind %s", drift.Kind),
		}, false
	}
}

// declaringAction returns the first command action that the predicate accepts,
// in the run's action order. An observation or evidence action is never returned:
// a candidate repair is a command, and a gate is not a command.
func declaringAction(run deploymentdurable.Run, kind deployment.ActionKind, accept func(deploymentdurable.ActionRecord) bool) (deploymentdurable.ActionRecord, bool) {
	for _, rec := range run.Actions {
		if rec.Mode != deploymentdurable.ModeCommand || rec.Kind != kind || !accept(rec) {
			continue
		}
		return rec, true
	}
	return deploymentdurable.ActionRecord{}, false
}

// declaredDatabaseReleaseVersions names the release versions the run declares for
// one database, in action order. It is used only to say why no candidate exists.
func declaredDatabaseReleaseVersions(run deploymentdurable.Run, database core.CanonicalID) []string {
	var versions []string
	for _, rec := range run.Actions {
		if rec.Mode != deploymentdurable.ModeCommand || rec.Kind != deployment.ActionDatabaseRelease || rec.Database != database {
			continue
		}
		versions = append(versions, rec.Version)
	}
	return versions
}

// underivedDatabaseReleaseReason names what the run declares for one database so
// an operator can see why re-applying the recorded release is not proposed.
func underivedDatabaseReleaseReason(run deploymentdurable.Run, database core.CanonicalID, recorded string) string {
	versions := declaredDatabaseReleaseVersions(run, database)
	if len(versions) == 0 {
		return fmt.Sprintf(
			"the run declares no database-release action for %s, so no declared command re-applies the recorded release %s",
			database, recorded)
	}
	return fmt.Sprintf(
		"the run declares database-release for %s at %s, but none of those actions targets the recorded release %s",
		database, strings.Join(versions, ", "), recorded)
}
