package deploystatus_test

import (
	"strings"
	dbrelease "tei/internal/database/release"
	"tei/internal/deployment"
	"tei/internal/deploystatus"
	"testing"
)

// baseline builds the state a run recorded. The test writes both sides by hand so
// the expectations below are decided by the test, not read back from the result.
func baseline(t *testing.T) deployment.Snapshot {
	t.Helper()
	return deployment.Snapshot{
		Environment: mustID(t, "production"),
		Databases: []dbrelease.StateSnapshot{{
			Database: mustID(t, "sales_core"), Source: dbrelease.StateFromRelease,
			Release: "4.1.0", DataReadiness: dbrelease.DataReady,
		}},
		ApplicationRuntime: []deployment.ApplicationRuntimeState{{
			Application: mustID(t, "order_entry"), Version: "1.0.0",
			Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 10000, AcceptingWork: true,
		}},
	}
}

func current(t *testing.T) deployment.Snapshot {
	t.Helper()
	return deployment.Snapshot{
		Environment: mustID(t, "production"),
		Databases: []dbrelease.StateSnapshot{{
			Database: mustID(t, "sales_core"), Source: dbrelease.StateFromRelease,
			Release: "4.1.0", DataReadiness: dbrelease.DataReady,
		}},
		ApplicationRuntime: []deployment.ApplicationRuntimeState{{
			Application: mustID(t, "order_entry"), Version: "1.0.0",
			Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 10000, AcceptingWork: true,
		}},
	}
}

// The same state on both sides is no drift, and the report says what it compared
// so a short list is not read as a shallow check.
func TestAnUnchangedStateReportsNoDriftAndNamesWhatItCompared(t *testing.T) {
	report := deploystatus.CompareObserved(baseline(t), current(t))
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none", report.Drifts)
	}
	if len(report.Compared) != 2 {
		t.Fatalf("compared=%v, want the database and the application", report.Compared)
	}
	if len(report.Unobserved) != 0 {
		t.Fatalf("unobserved=%v, want none", report.Unobserved)
	}
	if report.Note == "" {
		t.Fatal("the report did not state what the comparison cannot establish")
	}
}

// A moved database release is drift: a run that completed against one release is
// not a completed run of the other.
func TestAMovedReleaseIsDrift(t *testing.T) {
	now := current(t)
	now.Databases[0].Release = "4.2.0"
	report := deploystatus.CompareObserved(baseline(t), now)
	if len(report.Drifts) != 1 {
		t.Fatalf("drifts=%+v, want one", report.Drifts)
	}
	drift := report.Drifts[0]
	if drift.Kind != deploystatus.DriftReleaseMoved || drift.Recorded != "4.1.0" || drift.Current != "4.2.0" {
		t.Fatalf("drift=%+v, want the recorded and current releases named", drift)
	}
	if drift.Database != mustID(t, "sales_core") {
		t.Fatalf("database=%q, want sales_core", drift.Database)
	}
}

// A database that disappeared is drift, not "nothing to compare": comparing only
// the keys both sides have would call a removed database unchanged.
func TestADisappearedDatabaseIsDriftNotSilence(t *testing.T) {
	now := current(t)
	now.Databases = nil
	report := deploystatus.CompareObserved(baseline(t), now)
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != deploystatus.DriftDatabaseMissing {
		t.Fatalf("drifts=%+v, want one database-now-missing", report.Drifts)
	}
	if report.Drifts[0].Current != "not observed" {
		t.Fatalf("current=%q, want the disappearance named", report.Drifts[0].Current)
	}
}

// Applications that disappeared, changed lifecycle, or moved traffic are three
// separate differences, each named.
func TestApplicationDifferencesAreReportedOneByOne(t *testing.T) {
	now := current(t)
	now.ApplicationRuntime[0].Lifecycle = deployment.LifecycleDraining
	now.ApplicationRuntime[0].TrafficBasisPoints = 5000
	report := deploystatus.CompareObserved(baseline(t), now)
	if len(report.Drifts) != 2 {
		t.Fatalf("drifts=%+v, want a lifecycle difference and a traffic difference", report.Drifts)
	}
	kinds := map[deploystatus.DriftKind]bool{}
	for _, drift := range report.Drifts {
		kinds[drift.Kind] = true
	}
	if !kinds[deploystatus.DriftApplicationLifecycle] || !kinds[deploystatus.DriftTrafficMoved] {
		t.Fatalf("kinds=%v, want both the lifecycle and the traffic difference", kinds)
	}

	missing := current(t)
	missing.ApplicationRuntime = nil
	gone := deploystatus.CompareObserved(baseline(t), missing)
	found := false
	for _, drift := range gone.Drifts {
		if drift.Kind == deploystatus.DriftApplicationMissing && drift.Application == mustID(t, "order_entry") {
			found = true
		}
	}
	if !found {
		t.Fatalf("drifts=%+v, want the missing application named", gone.Drifts)
	}
}

// A run that recorded no observation has no baseline. Every facet is unobserved,
// not equal: an absent baseline cannot establish sameness.
func TestNoBaselineIsUnobservedNotEqual(t *testing.T) {
	report := deploystatus.CompareObserved(deployment.Snapshot{}, current(t))
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none (there is nothing to differ from)", report.Drifts)
	}
	if len(report.Unobserved) == 0 {
		t.Fatal("a missing baseline was not reported as unobserved")
	}
	if len(report.Compared) != 0 {
		t.Fatalf("compared=%v, want none without a baseline", report.Compared)
	}
}

// The comparison does not mutate its inputs: a caller reusing the baseline after a
// comparison must see the same value.
func TestTheComparisonDoesNotMutateTheBaseline(t *testing.T) {
	before := baseline(t)
	now := current(t)
	now.Databases[0].Release = "9.9.9"
	_ = deploystatus.CompareObserved(before, now)
	if before.Databases[0].Release != "4.1.0" {
		t.Fatalf("the baseline was changed to %q by the comparison", before.Databases[0].Release)
	}
}

// A version that appeared while the run was in flight is a difference too: it is
// not part of the state the run established.
func TestAnAppearedVersionIsDrift(t *testing.T) {
	before := baseline(t)
	now := current(t)
	now.ApplicationRuntime = append(now.ApplicationRuntime, deployment.ApplicationRuntimeState{
		Application: mustID(t, "order_entry"), Version: "1.1.0",
		Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 0, AcceptingWork: false,
	})
	report := deploystatus.CompareObserved(before, now)
	found := false
	for _, drift := range report.Drifts {
		if drift.Kind == deploystatus.DriftApplicationAdded && drift.Version == "1.1.0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("drifts=%+v, want the appeared version reported", report.Drifts)
	}
}

// Two versions of one application are compared separately. Comparing only the
// first would report sameness while the version the run actually relied on moved.
func TestEachApplicationVersionIsComparedSeparately(t *testing.T) {
	before := baseline(t)
	before.ApplicationRuntime = append(before.ApplicationRuntime, deployment.ApplicationRuntimeState{
		Application: mustID(t, "order_entry"), Version: "1.1.0",
		Lifecycle: deployment.LifecycleServing, TrafficBasisPoints: 0, AcceptingWork: false,
	})
	now := current(t)
	now.ApplicationRuntime = append(now.ApplicationRuntime, deployment.ApplicationRuntimeState{
		Application: mustID(t, "order_entry"), Version: "1.1.0",
		Lifecycle: deployment.LifecycleDraining, TrafficBasisPoints: 0, AcceptingWork: false,
	})
	report := deploystatus.CompareObserved(before, now)
	found := false
	for _, drift := range report.Drifts {
		if drift.Kind == deploystatus.DriftApplicationLifecycle && drift.Version == "1.1.0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("drifts=%+v, want the second version's lifecycle change reported", report.Drifts)
	}
	if len(report.Compared) != 3 {
		t.Fatalf("compared=%v, want three version facets", report.Compared)
	}
}

// Accepting work and drain are compared, because traffic 0 with work still
// accepted is not the same state as traffic 0 with work stopped.
func TestAcceptingWorkAndDrainAreCompared(t *testing.T) {
	now := current(t)
	now.ApplicationRuntime[0].AcceptingWork = false
	now.ApplicationRuntime[0].DrainComplete = true
	report := deploystatus.CompareObserved(baseline(t), now)
	kinds := map[deploystatus.DriftKind]bool{}
	for _, drift := range report.Drifts {
		kinds[drift.Kind] = true
	}
	if !kinds[deploystatus.DriftAcceptingWorkMoved] || !kinds[deploystatus.DriftDrainMoved] {
		t.Fatalf("drifts=%+v, want both the accepting-work and drain changes", report.Drifts)
	}
}

// The drift kind set is closed: a value outside it would be a difference no rule
// produces.
func TestTheDriftKindSetIsClosed(t *testing.T) {
	kinds := []deploystatus.DriftKind{
		deploystatus.DriftReleaseMoved, deploystatus.DriftDatabaseMissing,
		deploystatus.DriftApplicationMissing, deploystatus.DriftApplicationAdded,
		deploystatus.DriftApplicationLifecycle, deploystatus.DriftTrafficMoved,
		deploystatus.DriftAcceptingWorkMoved, deploystatus.DriftDrainMoved,
		deploystatus.DriftUnobserved, deploystatus.DriftEnvironmentMismatch,
	}
	seen := map[deploystatus.DriftKind]bool{}
	for _, kind := range kinds {
		if seen[kind] {
			t.Fatalf("duplicate kind %q", kind)
		}
		seen[kind] = true
	}
}

// A database whose release is empty on both sides is not drift, but it is also not
// proof of a release: the comparison only says the two sides agree.
func TestMatchingEmptyReleasesAreNotReportedAsDrift(t *testing.T) {
	before := baseline(t)
	before.Databases[0].Release = ""
	now := current(t)
	now.Databases[0].Release = ""
	report := deploystatus.CompareObserved(before, now)
	for _, drift := range report.Drifts {
		if drift.Kind == deploystatus.DriftReleaseMoved {
			t.Fatalf("matching empty releases were reported as a moved release: %+v", drift)
		}
	}
	if len(report.Compared) != 2 {
		t.Fatalf("compared=%v, want both facets compared", report.Compared)
	}
	// The report must not claim the comparison proves the release is current.
	if !strings.Contains(report.Note, "complete") {
		t.Fatalf("note=%q does not say what the comparison cannot establish", report.Note)
	}
}

// A snapshot can carry applications through ActiveApplications, the older field
// that names an active release without runtime detail. A run whose last
// observation recorded the application there would compare an empty runtime set
// against an empty runtime set and report sameness while the application is
// gone. The reference run fixture is exactly that shape, and this test pins it.
func TestAnApplicationRecordedOnlyAsActiveIsCompared(t *testing.T) {
	before := baseline(t)
	// The baseline carries the application only through ActiveApplications, the
	// way the reference run fixture records it.
	before.ApplicationRuntime = nil
	before.ActiveApplications = []deployment.ApplicationReleaseRef{
		{Application: mustID(t, "order_entry"), Version: "3.7.0"},
	}
	now := current(t)
	now.ApplicationRuntime = nil
	now.ActiveApplications = nil
	report := deploystatus.CompareObserved(before, now)
	found := false
	for _, drift := range report.Drifts {
		if drift.Kind == deploystatus.DriftApplicationMissing && drift.Version == "3.7.0" {
			found = true
			if drift.Current != "not observed" {
				t.Fatalf("current=%q, want the disappearance named", drift.Current)
			}
		}
	}
	if !found {
		t.Fatalf("drifts=%+v, want the application recorded only as active to be compared", report.Drifts)
	}
	// And the reverse: with no baseline at all, the version the new observation
	// carries is not "added" — a baseline-less facet cannot establish sameness
	// either way, so it is reported as unobserved rather than as a difference.
	reverse := current(t)
	reverse.ApplicationRuntime = nil
	reverse.ActiveApplications = []deployment.ApplicationReleaseRef{
		{Application: mustID(t, "order_entry"), Version: "9.9.9"},
	}
	base := baseline(t)
	base.ApplicationRuntime = nil
	base.ActiveApplications = nil
	report2 := deploystatus.CompareObserved(base, reverse)
	found2 := false
	for _, name := range report2.Unobserved {
		if strings.Contains(name, "order_entry@9.9.9") {
			found2 = true
		}
	}
	if !found2 {
		t.Fatalf("unobserved=%v, want the baseline-less version named", report2.Unobserved)
	}
	if len(report2.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none without a baseline", report2.Drifts)
	}
}

// A version present through ActiveApplications on both sides must not drift on
// lifecycle or traffic: an active entry is presence without runtime detail, so
// comparing zero values against zero values would invent a difference the
// snapshots do not state.
func TestAnActiveOnlyVersionOnBothSidesDoesNotInventDrift(t *testing.T) {
	before := baseline(t)
	before.ApplicationRuntime = nil
	before.ActiveApplications = []deployment.ApplicationReleaseRef{
		{Application: mustID(t, "order_entry"), Version: "3.7.0"},
	}
	now := current(t)
	now.ApplicationRuntime = nil
	now.ActiveApplications = []deployment.ApplicationReleaseRef{
		{Application: mustID(t, "order_entry"), Version: "3.7.0"},
	}
	report := deploystatus.CompareObserved(before, now)
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none: presence on both sides with no detail states no difference", report.Drifts)
	}
	if len(report.Compared) == 0 {
		t.Fatal("the active-only version was not compared at all")
	}
}

// Two snapshots of different environments are not compared facet by facet:
// every difference between them would be reported as drift of one environment
// even though no single environment changed in the way the run recorded.
func TestDifferentEnvironmentsAreNotCompared(t *testing.T) {
	before := baseline(t)
	now := baseline(t)
	now.Environment = mustID(t, "staging")
	now.Databases = nil
	report := deploystatus.CompareObserved(before, now)
	if len(report.Drifts) != 1 {
		t.Fatalf("drifts=%+v, want exactly the environment mismatch", report.Drifts)
	}
	drift := report.Drifts[0]
	if drift.Kind != deploystatus.DriftEnvironmentMismatch {
		t.Fatalf("kind=%q, want environment-mismatch", drift.Kind)
	}
	if drift.Recorded != "production" || drift.Current != "staging" {
		t.Fatalf("drift=%+v, want both environments named", drift)
	}
	if len(report.Compared) != 0 {
		t.Fatalf("compared=%v, want no facet comparison across environments", report.Compared)
	}
	if len(report.Unobserved) != 0 {
		t.Fatalf("unobserved=%v, want none: the comparison stopped before facets", report.Unobserved)
	}
	if !strings.Contains(report.Note, "different environments") {
		t.Fatalf("note=%q, want the mismatch stated", report.Note)
	}
}

// A snapshot that names no environment cannot establish that both describe the
// same one. The comparison proceeds, but the note says the identity was not
// established instead of treating silence as sameness.
func TestOneSidedEnvironmentIdentityIsReportedAsUnestablished(t *testing.T) {
	before := baseline(t)
	before.Environment = ""
	now := current(t)
	report := deploystatus.CompareObserved(before, now)
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none for matching facets", report.Drifts)
	}
	if len(report.Compared) == 0 {
		t.Fatal("the facets were not compared")
	}
	if !strings.Contains(report.Note, "not established") {
		t.Fatalf("note=%q, want the unestablished environment identity stated", report.Note)
	}
}
