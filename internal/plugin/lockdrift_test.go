package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// lockDriftDefinition builds one plugin definition the test names. The runtime
// kind is part of the definition fingerprint, so a test can move the definition
// without changing its identity.
func lockDriftDefinition(t *testing.T, id core.CanonicalID, version, command, artifactDigest string) plugin.Definition {
	t.Helper()
	definition := plugin.Definition{
		ID:      id,
		Version: version,
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	if command != "" {
		definition.Runtime = plugin.Runtime{Kind: plugin.RuntimeProcess, Command: command}
	}
	if artifactDigest != "" {
		definition.Artifact = plugin.Artifact{Digest: artifactDigest}
	}
	return definition
}

func lockDriftEnvironment(t *testing.T, id core.CanonicalID, plugins ...core.CanonicalID) environment.Environment {
	t.Helper()
	env := environment.Environment{ID: id}
	for _, pluginID := range plugins {
		env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: pluginID, CompatibleMajor: 1})
	}
	return env
}

func lockDriftKinds(report plugin.LockDriftReport) map[plugin.LockDriftKind]int {
	kinds := map[plugin.LockDriftKind]int{}
	for _, drift := range report.Drifts {
		kinds[drift.Kind]++
	}
	return kinds
}

// A lock issued from the same declaration with no change on either side is
// current: no difference is invented.
func TestTheCurrentSelectionMatchesItsOwnLock(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), core.MustCanonicalID("tei.x"))
	catalog := plugin.Catalog{Plugins: []plugin.Definition{
		lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", ""),
	}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	report, err := plugin.CompareLockWithSelection(catalog, env, issued)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != plugin.LockStatusCurrent {
		t.Fatalf("status=%q, want current (drifts=%+v)", report.Status, report.Drifts)
	}
	if len(report.Drifts) != 0 {
		t.Fatalf("drifts=%+v, want none", report.Drifts)
	}
	if report.Locked.Plugins == nil || *report.Locked.Plugins != 1 || report.Current.Plugins != 1 {
		t.Fatalf("summaries=%+v/%+v, want one pinned and one selected", report.Locked, report.Current)
	}
	if report.Note == "" || len(report.Unchecked) == 0 {
		t.Fatal("the comparison did not state what it is and what it did not verify")
	}
	remediation := plugin.SuggestLockRemediation(report)
	if len(remediation.Candidates) != 0 || len(remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want no repair", remediation)
	}
}

// A newer compatible release appears: the lock still pins the old version, so
// the same plugin identity resolves to another version.
func TestANewerCompatibleReleaseIsAVersionMove(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), core.MustCanonicalID("tei.x"))
	first := lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", "")
	catalog := plugin.Catalog{Plugins: []plugin.Definition{first}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	// The declaration did not change; the catalogue gained a compatible release
	// that the scoped resolution now prefers.
	catalog.Plugins = append(catalog.Plugins, lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.2.0", "", ""))
	report, err := plugin.CompareLockWithSelection(catalog, env, issued)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != plugin.LockStatusStale {
		t.Fatalf("status=%q, want stale", report.Status)
	}
	kinds := lockDriftKinds(report)
	if kinds[plugin.LockDriftVersionMoved] != 1 {
		t.Fatalf("drifts=%+v, want one plugin-version-moved", report.Drifts)
	}
	drift := report.Drifts[0]
	if drift.LockedVersion != "1.0.0" || drift.CurrentVersion != "1.2.0" {
		t.Fatalf("drift=%+v, want the locked and current versions named", drift)
	}
	remediation := plugin.SuggestLockRemediation(report)
	if len(remediation.Candidates) != 1 || remediation.Candidates[0].Kind != plugin.LockRemediationIssueNewLock {
		t.Fatalf("candidates=%+v, want one new-lock candidate", remediation.Candidates)
	}
}

// The same identity with a changed definition is a fingerprint move; a changed
// artifact digest is reported separately.
func TestADefinitionChangeIsAFingerprintAndArtifactMove(t *testing.T) {
	id := core.MustCanonicalID("tei.x")
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), id)
	digest := "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	catalog := plugin.Catalog{Plugins: []plugin.Definition{lockDriftDefinition(t, id, "1.0.0", "", digest)}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	// Same id and version, different runtime command and artifact digest.
	catalog.Plugins = []plugin.Definition{lockDriftDefinition(t, id, "1.0.0", "changed-command",
		"sha256:2222222222222222222222222222222222222222222222222222222222222222")}
	report, err := plugin.CompareLockWithSelection(catalog, env, issued)
	if err != nil {
		t.Fatal(err)
	}
	kinds := lockDriftKinds(report)
	if kinds[plugin.LockDriftFingerprintMoved] != 1 {
		t.Fatalf("drifts=%+v, want one plugin-fingerprint-moved", report.Drifts)
	}
	if kinds[plugin.LockDriftArtifactDigestMoved] != 1 {
		t.Fatalf("drifts=%+v, want one plugin-artifact-digest-moved", report.Drifts)
	}
	for _, drift := range report.Drifts {
		if drift.Plugin != id {
			t.Fatalf("drift=%+v, want the plugin id named", drift)
		}
	}
}

// A plugin the declaration stops selecting is pinned in the lock but not
// selected now.
func TestAnUnselectedLockedPluginIsNamed(t *testing.T) {
	id := core.MustCanonicalID("tei.x")
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), id)
	catalog := plugin.Catalog{Plugins: []plugin.Definition{lockDriftDefinition(t, id, "1.0.0", "", "")}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	// The same environment declaration now selects nothing.
	now := lockDriftEnvironment(t, core.MustCanonicalID("production"))
	report, err := plugin.CompareLockWithSelection(catalog, now, issued)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != plugin.LockDriftNotSelected {
		t.Fatalf("drifts=%+v, want one plugin-not-selected", report.Drifts)
	}
	if report.Drifts[0].Plugin != id || report.Drifts[0].LockedVersion != "1.0.0" {
		t.Fatalf("drift=%+v, want the locked plugin and version named", report.Drifts[0])
	}
}

// A plugin the declaration selects and the lock does not pin is named on the
// other side.
func TestASelectedUnlockedPluginIsNamed(t *testing.T) {
	free := core.MustCanonicalID("tei.free")
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"))
	catalog := plugin.Catalog{Plugins: []plugin.Definition{
		lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", ""),
		lockDriftDefinition(t, free, "1.0.0", "", ""),
	}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	now := lockDriftEnvironment(t, core.MustCanonicalID("production"), free)
	report, err := plugin.CompareLockWithSelection(catalog, now, issued)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != plugin.LockDriftNotLocked {
		t.Fatalf("drifts=%+v, want one plugin-not-locked", report.Drifts)
	}
	if report.Drifts[0].Plugin != free || report.Drifts[0].CurrentVersion != "1.0.0" {
		t.Fatalf("drift=%+v, want the selected plugin and version named", report.Drifts[0])
	}
}

// A lock that pins an identity the catalogue no longer has is a readable
// difference, not a refusal: the reader can name what the lock pins.
func TestALockedIdentityOutsideTheCatalogueIsNamed(t *testing.T) {
	gone := core.MustCanonicalID("tei.gone")
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), gone)
	catalog := plugin.Catalog{Plugins: []plugin.Definition{lockDriftDefinition(t, gone, "1.0.0", "", "")}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	// The catalogue no longer contains the pinned plugin, and the declaration
	// no longer selects it.
	catalog.Plugins = []plugin.Definition{lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", "")}
	now := lockDriftEnvironment(t, core.MustCanonicalID("production"))
	report, err := plugin.CompareLockWithSelection(catalog, now, issued)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != plugin.LockDriftPluginUnavailable {
		t.Fatalf("drifts=%+v, want one locked-plugin-not-in-catalog", report.Drifts)
	}
}

// The lock can be readable and still not describe this environment: that is a
// difference, and the comparison says the pinned side does not exist.
func TestALockWithoutTheEnvironmentIsNamed(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), core.MustCanonicalID("tei.x"))
	other := lockDriftEnvironment(t, core.MustCanonicalID("staging"), core.MustCanonicalID("tei.x"))
	catalog := plugin.Catalog{Plugins: []plugin.Definition{lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", "")}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{other})
	if err != nil {
		t.Fatal(err)
	}
	report, err := plugin.CompareLockWithSelection(catalog, env, issued)
	if err != nil {
		t.Fatal(err)
	}
	kinds := lockDriftKinds(report)
	if kinds[plugin.LockDriftEnvironmentMissing] != 1 {
		t.Fatalf("drifts=%+v, want one lock-environment-missing", report.Drifts)
	}
	kinds = lockDriftKinds(report)
	if kinds[plugin.LockDriftNotLocked] != 1 {
		// The current environment selects a plugin the lock does not pin for it.
		t.Fatalf("drifts=%+v, want the unlocked selection named too", report.Drifts)
	}
	if report.Locked.Plugins != nil {
		t.Fatalf("locked plugins=%v, want nil when the lock has no entry", report.Locked.Plugins)
	}
}

// A declaration that cannot resolve has no current side; the difference names
// the resolution failure and no new lock is proposed.
func TestAnUnresolvedSelectionYieldsNoLockCandidate(t *testing.T) {
	missing := core.MustCanonicalID("tei.missing")
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), missing)
	catalog := plugin.Catalog{}
	// A lock that pins a plugin the catalogue lacks, for the same environment.
	issued := lockWithPinnedPlugin(t, env, missing, "1.0.0")
	report, err := plugin.CompareLockWithSelection(catalog, env, issued)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != plugin.LockStatusUnresolved || report.Current.Resolved {
		t.Fatalf("report=%+v, want unresolved", report)
	}
	kinds := lockDriftKinds(report)
	if kinds[plugin.LockDriftSelectionUnresolved] != 1 {
		t.Fatalf("drifts=%+v, want current-selection-unresolved", report.Drifts)
	}
	remediation := plugin.SuggestLockRemediation(report)
	if len(remediation.Candidates) != 0 {
		t.Fatalf("candidates=%+v, want none from an unresolved declaration", remediation.Candidates)
	}
	if len(remediation.NotDerived) != len(report.Drifts) {
		t.Fatalf("notDerived=%d drifts=%d, want one outcome per drift", len(remediation.NotDerived), len(report.Drifts))
	}
	for _, underived := range remediation.NotDerived {
		if !strings.Contains(underived.Reason, "does not resolve") {
			t.Fatalf("reason=%q, want the resolution failure named", underived.Reason)
		}
	}
}

// An unusable lock (unknown format) is refused: the comparison does not report
// differences against bytes it cannot read.
func TestAnUnusableLockIsRefused(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), core.MustCanonicalID("tei.x"))
	bad := plugin.Lock{FormatVersion: 999}
	if _, err := plugin.CompareLockWithSelection(plugin.Catalog{}, env, bad); err == nil {
		t.Fatal("an unusable lock was compared instead of refused")
	}
}

// Every difference receives exactly one remediation outcome.
func TestEveryLockDriftHasOneRemediationOutcome(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"),
		core.MustCanonicalID("tei.a"), core.MustCanonicalID("tei.b"),
		core.MustCanonicalID("tei.d"), core.MustCanonicalID("tei.e"))
	base := func(id string) plugin.Definition {
		return lockDriftDefinition(t, core.MustCanonicalID(id), "1.0.0", "", "")
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{
		base("tei.a"), base("tei.b"), base("tei.d"), base("tei.e"),
	}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	// Five differences at once: a changed definition, a newer release, a
	// selection no longer pinned, an identity the catalogue lost, and a
	// selection the lock does not pin.
	catalog.Plugins = []plugin.Definition{
		lockDriftDefinition(t, core.MustCanonicalID("tei.a"), "1.0.0", "changed", ""),
		lockDriftDefinition(t, core.MustCanonicalID("tei.b"), "1.1.0", "", ""),
		lockDriftDefinition(t, core.MustCanonicalID("tei.c"), "1.0.0", "", ""),
		base("tei.e"),
	}
	now := lockDriftEnvironment(t, core.MustCanonicalID("production"),
		core.MustCanonicalID("tei.a"), core.MustCanonicalID("tei.b"), core.MustCanonicalID("tei.c"))
	report, err := plugin.CompareLockWithSelection(catalog, now, issued)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) < 5 {
		t.Fatalf("drifts=%+v, want several differences for the totality check", report.Drifts)
	}
	remediation := plugin.SuggestLockRemediation(report)
	if len(remediation.Candidates) != len(report.Drifts) {
		t.Fatalf("candidates=%d drifts=%d, want one candidate per difference", len(remediation.Candidates), len(report.Drifts))
	}
	outcomes := map[string]int{}
	for _, candidate := range remediation.Candidates {
		outcomes[string(candidate.DriftKind)+"|"+string(candidate.Plugin)]++
	}
	for _, underived := range remediation.NotDerived {
		outcomes[string(underived.DriftKind)+"|"+string(underived.Plugin)]++
	}
	for _, drift := range report.Drifts {
		key := string(drift.Kind) + "|" + string(drift.Plugin)
		if outcomes[key] != 1 {
			t.Fatalf("drift %q has %d outcomes, want exactly one", key, outcomes[key])
		}
	}
}

// The lock comparison is a read: it does not modify the catalogue, the
// environment or the lock.
func TestTheLockComparisonDoesNotMutateItsInputs(t *testing.T) {
	env := lockDriftEnvironment(t, core.MustCanonicalID("production"), core.MustCanonicalID("tei.x"))
	catalog := plugin.Catalog{Plugins: []plugin.Definition{lockDriftDefinition(t, core.MustCanonicalID("tei.x"), "1.0.0", "", "")}}
	issued, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	issuedBefore := issued
	catalogBefore := append([]plugin.Definition(nil), catalog.Plugins...)
	if _, err := plugin.CompareLockWithSelection(catalog, env, issued); err != nil {
		t.Fatal(err)
	}
	if len(issued.Environments) != len(issuedBefore.Environments) || len(catalog.Plugins) != len(catalogBefore) {
		t.Fatalf("comparison mutated its inputs: lock=%+v/%+v catalog=%d/%d",
			issued, issuedBefore, len(catalog.Plugins), len(catalogBefore))
	}
}

// The lock drift kind and remediation kind sets are closed.
func TestTheLockDriftKindSetIsClosed(t *testing.T) {
	kinds := []plugin.LockDriftKind{
		plugin.LockDriftEnvironmentMissing, plugin.LockDriftPluginUnavailable,
		plugin.LockDriftVersionMoved, plugin.LockDriftNotSelected, plugin.LockDriftNotLocked,
		plugin.LockDriftFingerprintMoved, plugin.LockDriftArtifactDigestMoved,
		plugin.LockDriftSelectionUnresolved,
	}
	seen := map[plugin.LockDriftKind]bool{}
	for _, kind := range kinds {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate lock drift kind %q", kind)
		}
		seen[kind] = true
	}
	statuses := []string{plugin.LockStatusCurrent, plugin.LockStatusStale, plugin.LockStatusUnresolved}
	statusSeen := map[string]bool{}
	for _, status := range statuses {
		if status == "" || statusSeen[status] {
			t.Fatalf("invalid or duplicate lock status %q", status)
		}
		statusSeen[status] = true
	}
	remediationKinds := []plugin.LockRemediationKind{plugin.LockRemediationIssueNewLock}
	remediationSeen := map[plugin.LockRemediationKind]bool{}
	for _, kind := range remediationKinds {
		if kind == "" || remediationSeen[kind] {
			t.Fatalf("invalid or duplicate lock remediation kind %q", kind)
		}
		remediationSeen[kind] = true
	}
}

// lockWithPinnedPlugin writes a lock that pins one plugin for one environment,
// without requiring the plugin to be in a catalogue. It is the fixture for
// comparisons the catalogue cannot issue.
func lockWithPinnedPlugin(t *testing.T, env environment.Environment, id core.CanonicalID, version string) plugin.Lock {
	t.Helper()
	lock := plugin.Lock{FormatVersion: plugin.LockFormatVersion}
	lock.Environments = append(lock.Environments, plugin.EnvironmentLock{
		Environment: env.ID,
		Plugins: []plugin.LockedPlugin{{
			ID: id, Version: version, Fingerprint: "fingerprint",
		}},
	})
	return lock
}
