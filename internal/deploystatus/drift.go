package deploystatus

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/database/release"
	"tei/internal/deployment"
)

// DriftKind classifies one difference between what a run last observed and what
// was observed now.
type DriftKind string

const (
	// DriftReleaseMoved means the database release observed now differs from the
	// release the run recorded. A run that completed against one release is not a
	// completed run of the other.
	DriftReleaseMoved DriftKind = "database-release-moved"
	// DriftDatabaseMissing means the run recorded a database state and the new
	// observation has none. Disappearance is a difference, so it is reported
	// rather than skipped: comparing only the keys both sides have would call a
	// removed database "unchanged".
	DriftDatabaseMissing DriftKind = "database-now-missing"
	// DriftApplicationMissing means the run recorded a running application
	// version and the new observation does not have that version active.
	DriftApplicationMissing DriftKind = "application-now-missing"
	// DriftApplicationAdded means the new observation has an application version
	// the run did not record. A version that appeared is a difference: it is not
	// part of the state the run established.
	DriftApplicationAdded DriftKind = "application-now-added"
	// DriftApplicationLifecycle means an application version is still present but
	// its lifecycle moved away from what the run relied on.
	DriftApplicationLifecycle DriftKind = "application-lifecycle-moved"
	// DriftTrafficMoved means the traffic allocation differs from what the run
	// recorded.
	DriftTrafficMoved DriftKind = "traffic-moved"
	// DriftAcceptingWorkMoved means whether the version accepts work changed.
	// Traffic=0 alone does not prove a version stopped taking background work, so
	// the two are compared separately.
	DriftAcceptingWorkMoved DriftKind = "accepting-work-moved"
	// DriftDrainMoved means the drain-complete flag changed.
	DriftDrainMoved DriftKind = "drain-moved"
	// DriftUnobserved means the run never recorded an observation for this
	// facet, so there is nothing to compare against. It is not "no drift": an
	// absent baseline cannot establish sameness.
	DriftUnobserved DriftKind = "no-baseline"
	// DriftEnvironmentMismatch means the two snapshots name different
	// environments. They describe two environments, so a facet-by-facet
	// comparison would call changes across environments drift of one of them.
	// Nothing is compared in that case.
	DriftEnvironmentMismatch DriftKind = "environment-mismatch"
)

// Drift is one difference, with both values named so a reader can judge it.
type Drift struct {
	Kind    DriftKind `json:"kind"`
	Subject string    `json:"subject"`
	// Version names the release the difference is about, so a report about one
	// version is not read as a report about the application as a whole.
	Version     string           `json:"version,omitempty"`
	Recorded    string           `json:"recorded"`
	Current     string           `json:"current"`
	Database    core.CanonicalID `json:"database,omitempty"`
	Application core.CanonicalID `json:"application,omitempty"`
}

// DriftReport compares what a run last observed with an observation made now.
type DriftReport struct {
	Drifts []Drift `json:"drifts"`
	// Compared names the facets that had a baseline and were compared, so a
	// short report is not read as a complete one.
	Compared []string `json:"compared"`
	// Unobserved names the facets the run has no baseline for.
	Unobserved []string `json:"unobserved,omitempty"`
	// Note says what the comparison cannot establish.
	Note string `json:"note"`
}

// CompareObserved reports how a new observation differs from the state a run last
// recorded.
//
// It does not mutate the run, decide that drift matters, or start a repair: it
// states the differences and stops. Whether a difference is an incident depends on
// what the run is for, and that is the operator's judgement, not this function's.
//
// The two inputs are compared by identity. A run that recorded no observation has
// no baseline, and every facet is reported as unobserved rather than as equal.
func CompareObserved(run deploymentSnapshot, current deployment.Snapshot) DriftReport {
	report := DriftReport{
		Drifts: []Drift{},
		Note:   "this comparison states differences only; it does not decide whether a difference is an incident, and it does not establish that the current observation is complete",
	}
	baseline := run.Normalize()
	current = current.Normalize()

	// The snapshots must describe the same environment before any facet is
	// compared. Comparing a production baseline with a development observation
	// would report every difference between the environments as drift of one of
	// them. Two named environments that differ stop the comparison; a snapshot
	// that names no environment cannot establish either identity, and the note
	// says so instead of treating silence as sameness.
	switch {
	case baseline.Environment != "" && current.Environment != "" && baseline.Environment != current.Environment:
		report.Drifts = append(report.Drifts, Drift{
			Kind: DriftEnvironmentMismatch, Subject: string(baseline.Environment),
			Recorded: string(baseline.Environment), Current: string(current.Environment),
		})
		report.Note = "the two observations name different environments, so no facet was compared; a difference between environments is not drift of one environment"
		return report
	case (baseline.Environment == "") != (current.Environment == ""):
		report.Note = "one of the two observations names no environment, so whether both describe the same environment was not established; the facets are compared as given"
	}

	// Databases: every database either side names is compared, so a database that
	// appeared and one that disappeared are both differences.
	names := map[core.CanonicalID]bool{}
	for _, db := range baseline.Databases {
		names[db.Database] = true
	}
	for _, db := range current.Databases {
		names[db.Database] = true
	}
	databases := make([]core.CanonicalID, 0, len(names))
	for name := range names {
		databases = append(databases, name)
	}
	sort.Slice(databases, func(i, j int) bool { return databases[i] < databases[j] })
	for _, database := range databases {
		before, hadBefore := baseline.DatabaseState(database)
		after, hasAfter := current.DatabaseState(database)
		if !hasAfter {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftDatabaseMissing, Subject: string(database), Database: database,
				Recorded: recordedRelease(before, hadBefore), Current: "not observed",
			})
			continue
		}
		if !hadBefore {
			report.Unobserved = append(report.Unobserved, string(database))
			continue
		}
		report.Compared = append(report.Compared, string(database))
		if before.Release != after.Release {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftReleaseMoved, Subject: string(database), Database: database,
				Recorded: before.Release, Current: after.Release,
			})
		}
	}

	// Applications: the run relies on a specific version being active, serving a
	// share of traffic, accepting work, and being drained (or not). All four are
	// compared because each can move independently: traffic 0 with work still
	// accepted is not the same state as traffic 0 with work stopped.
	//
	// The comparison is per application version, not per application. A snapshot
	// can carry two versions of one application during a rollout, and comparing
	// only the first would report sameness while the other version changed.
	type appVersion struct {
		application core.CanonicalID
		version     string
	}
	seen := map[appVersion]bool{}
	for _, state := range baseline.ApplicationRuntime {
		seen[appVersion{state.Application, state.Version}] = true
	}
	for _, state := range current.ApplicationRuntime {
		seen[appVersion{state.Application, state.Version}] = true
	}
	// A snapshot can also carry applications through ActiveApplications, the
	// older field that names an active release without runtime detail. Ignoring
	// it would hide exactly the version the run relies on: a run whose last
	// observation recorded the application there would compare an empty set
	// against an empty set and report sameness while the application is gone.
	for _, active := range baseline.ActiveApplications {
		seen[appVersion{active.Application, active.Version}] = true
	}
	for _, active := range current.ActiveApplications {
		seen[appVersion{active.Application, active.Version}] = true
	}
	pairs := make([]appVersion, 0, len(seen))
	for pair := range seen {
		pairs = append(pairs, pair)
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].application != pairs[j].application {
			return pairs[i].application < pairs[j].application
		}
		return pairs[i].version < pairs[j].version
	})
	// A version present now but absent from the baseline is "added" only when the
	// baseline observed the application facet at all. With no runtime baseline
	// there is nothing the version was added to, and calling it added would claim
	// a before-state the records do not contain.
	hasApplicationBaseline := len(baseline.ApplicationRuntime) > 0
	// applicationVersionState looks only at ApplicationRuntime, so a version
	// recorded through ActiveApplications (presence without runtime detail) would
	// be reported as missing even though the snapshot names it as active. hasIn
	// checks both fields: a runtime entry carries detail, an active entry carries
	// presence only.
	hasIn := func(snapshot deployment.Snapshot, application core.CanonicalID, version string) bool {
		if _, ok := applicationVersionState(snapshot, application, version); ok {
			return true
		}
		for _, active := range snapshot.ActiveApplications {
			if active.Application == application && active.Version == version {
				return true
			}
		}
		return false
	}
	for _, pair := range pairs {
		subject := string(pair.application)
		before, hadBefore := applicationVersionState(baseline, pair.application, pair.version)
		after, hasAfter := applicationVersionState(current, pair.application, pair.version)
		// Presence is established by either field; detail (lifecycle, traffic) is
		// established by ApplicationRuntime only. A version present without detail
		// is compared as present, and its detail is reported as not observable.
		if !hasAfter && hasIn(current, pair.application, pair.version) {
			hasAfter = true
			after = deployment.ApplicationRuntimeState{Application: pair.application, Version: pair.version}
		}
		if !hadBefore && hasIn(baseline, pair.application, pair.version) {
			hadBefore = true
			before = deployment.ApplicationRuntimeState{Application: pair.application, Version: pair.version}
		}
		if !hasAfter {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftApplicationMissing, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: applicationDescription(before, hadBefore), Current: "not observed",
			})
			continue
		}
		if !hadBefore {
			if !hasApplicationBaseline {
				report.Unobserved = append(report.Unobserved, subject+"@"+pair.version)
				continue
			}
			// A version the run did not record appeared while it was in flight.
			// That is a difference in the state, not an absence of a baseline.
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftApplicationAdded, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: "not recorded", Current: applicationDescription(after, true),
			})
			continue
		}
		report.Compared = append(report.Compared, subject+"@"+pair.version)
		if before.Lifecycle != after.Lifecycle {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftApplicationLifecycle, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: string(before.Lifecycle), Current: string(after.Lifecycle),
			})
		}
		if before.TrafficBasisPoints != after.TrafficBasisPoints {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftTrafficMoved, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: fmt.Sprintf("%d", before.TrafficBasisPoints), Current: fmt.Sprintf("%d", after.TrafficBasisPoints),
			})
		}
		if before.AcceptingWork != after.AcceptingWork {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftAcceptingWorkMoved, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: fmt.Sprintf("%t", before.AcceptingWork), Current: fmt.Sprintf("%t", after.AcceptingWork),
			})
		}
		if before.DrainComplete != after.DrainComplete {
			report.Drifts = append(report.Drifts, Drift{
				Kind: DriftDrainMoved, Subject: subject, Version: pair.version, Application: pair.application,
				Recorded: fmt.Sprintf("%t", before.DrainComplete), Current: fmt.Sprintf("%t", after.DrainComplete),
			})
		}
	}
	if len(report.Compared) == 0 && len(report.Unobserved) == 0 && len(report.Drifts) == 0 {
		report.Unobserved = append(report.Unobserved, "every facet")
	}
	return report
}

// deploymentSnapshot is the part of a durable run this comparison needs. It is
// declared as an alias so the caller passes the run's last observation without
// this package restating the snapshot's fields.
type deploymentSnapshot = deployment.Snapshot

// applicationVersionState returns the recorded state for one application version.
// The version is part of the key because a rollout snapshot can carry two.
func applicationVersionState(snapshot deployment.Snapshot, application core.CanonicalID, version string) (deployment.ApplicationRuntimeState, bool) {
	for _, state := range snapshot.ApplicationRuntime {
		if state.Application == application && state.Version == version {
			return state, true
		}
	}
	return deployment.ApplicationRuntimeState{}, false
}

func applicationDescription(state deployment.ApplicationRuntimeState, ok bool) string {
	if !ok {
		return "none recorded"
	}
	return fmt.Sprintf("%s traffic=%d acceptingWork=%t drainComplete=%t",
		state.Lifecycle, state.TrafficBasisPoints, state.AcceptingWork, state.DrainComplete)
}

// recordedRelease names the release a baseline recorded, or says there was no
// baseline entry.
func recordedRelease(state release.StateSnapshot, ok bool) string {
	if !ok {
		return "none recorded"
	}
	return state.Release
}
