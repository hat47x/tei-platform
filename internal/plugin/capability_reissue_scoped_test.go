package plugin_test

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// reissueFixture builds a catalog where a selected plugin requires a capability
// that only an unselected vendor provides, so the lock records that vendor only
// through the scoped resolution.
func reissueFixture(t *testing.T) (plugin.Catalog, environment.Environment) {
	t.Helper()
	vendor := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.solo"),
		Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.only"),
		}},
	}
	needy := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.only"),
		}},
	}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
	}
	return plugin.Catalog{Plugins: []plugin.Definition{vendor, needy}}, env
}

func TestScopedRuntimeUpdateKeepsOnlyMatchingBuildEvidence(t *testing.T) {
	catalog, env := reissueFixture(t)
	artifact := "sha256:" + strings.Repeat("1", 64)
	buildPlan := strings.Repeat("2", 64)
	for i := range catalog.Plugins {
		catalog.Plugins[i].Artifact = plugin.Artifact{Digest: artifact}
	}
	previous, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}
	previous.FormatVersion = plugin.BuildTraceLockFormatVersion
	for i := range previous.Environments[0].Plugins {
		previous.Environments[0].Plugins[i].BuildPlanFingerprint = buildPlan
	}
	changedPlugin := catalog.Plugins[0].ID
	catalog.Plugins[0].Artifact.Digest = "sha256:" + strings.Repeat("3", 64)
	got, err := plugin.UpdateRuntimeLockScoped(catalog, []environment.Environment{env}, previous)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Environments) != 1 || len(got.Environments[0].Plugins) != 2 ||
		got.FormatVersion != previous.FormatVersion {
		t.Fatalf("unexpected Runtime lock: %+v", got)
	}
	for _, pin := range got.Environments[0].Plugins {
		want := buildPlan
		if pin.ID == changedPlugin {
			want = ""
		}
		if pin.BuildPlanFingerprint != want {
			t.Fatalf("%s: build plan %q, want %q", pin.ID, pin.BuildPlanFingerprint, want)
		}
	}
}

// A lock created through the scoped path survives reissue through the scoped
// path: the capability requirement's answer is rebuilt identically, so the
// reissue returns the existing lock instead of refusing it.
func TestScopedReissueSurvivesACapabilityRequirement(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	reissued, err := catalog.ReissueLockScoped([]environment.Environment{env}, lock, nil)
	if err != nil {
		t.Fatalf("reissue refused a lock that the same resolution would rebuild: %v", err)
	}
	if len(reissued.Environments) != 1 || len(reissued.Environments[0].Plugins) != 2 {
		t.Fatalf("the reissued lock lost its pins: %+v", reissued.Environments)
	}
}

// The unscoped rebuild would resolve only the directly named dependencies and
// find different pins, so reissuing a capability-bearing lock through it is
// refused. This is the asymmetry the scoped reissue removes.
func TestUnscopedReissueRefusesACapabilityBearingLock(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	if _, err := plugin.ReissueLock(catalog, []environment.Environment{env}, lock, nil); err == nil {
		t.Fatal("the unscoped rebuild must not accept a capability-bearing lock")
	}
}

// Reissue still refuses when the resolution itself changed: the vendor that
// filled the need disappeared, so the pins would be different.
func TestScopedReissueStillRefusesAChangedResolution(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	var withoutVendor []plugin.Definition
	for _, p := range catalog.Plugins {
		if p.ID != "tei.observer.solo" {
			withoutVendor = append(withoutVendor, p)
		}
	}
	changed := plugin.Catalog{Plugins: withoutVendor}
	if _, err := changed.ReissueLockScoped([]environment.Environment{env}, lock, nil); err == nil {
		t.Fatal("reissuing a lock whose resolution changed must still be refused")
	}
}

// The scoped reissue keeps generation pins only when the supplied sources can
// verify their digests; without sources a pinned lock is refused instead of
// re-emitted with pins nobody verified. This is the scoped counterpart of
// TestReissueLockKeepsGenerationPinsOnlyWhenTheirSourcesMatch.
func TestScopedReissueKeepsGenerationPinsOnlyWhenTheirSourcesMatch(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}

	generatorSource := []byte("scoped generator source bytes")
	contract := []byte("scoped target contract bytes")
	generator := plugin.Identity{ID: core.MustCanonicalID("sample.generator"), Version: "1.0.0"}
	// The pins are the SHA-256 of the bytes above, written independently of
	// the code under test.
	previous := lock
	previous.FormatVersion = plugin.CodegenLockFormatVersion
	previous.Generators = []plugin.LockedGenerator{{Identity: generator, SourceDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(generatorSource))}}
	previous.GenerationInputs = []plugin.LockedGenerationInput{{Kind: plugin.GenerationInputTargetContract, ID: "sample", Version: "1", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(contract))}}
	actual := pinSources{
		generators: map[plugin.Identity][]byte{generator: generatorSource},
		inputs:     map[string][]byte{"target-contract/sample@1": contract},
	}

	got, err := catalog.ReissueLockScoped([]environment.Environment{env}, previous, actual)
	if err != nil || !reflect.DeepEqual(got, previous) {
		t.Fatalf("verified pins were not kept: %v\n%+v", err, got)
	}

	dummyGenerator := previous
	dummyGenerator.Generators = []plugin.LockedGenerator{{Identity: generator, SourceDigest: "sha256:" + strings.Repeat("0", 63) + "1"}}
	dummyInput := previous
	dummyInput.GenerationInputs = []plugin.LockedGenerationInput{{Kind: plugin.GenerationInputTargetContract, ID: "sample", Version: "1", Digest: "sha256:" + strings.Repeat("0", 63) + "2"}}
	missing := pinSources{generators: actual.generators}
	for _, tc := range []struct {
		name    string
		lock    plugin.Lock
		sources plugin.GenerationPinSource
		want    string
	}{
		{"dummy generator digest", dummyGenerator, actual, "Generator Source digest differs"},
		{"dummy input digest", dummyInput, actual, "digest differs from the lock"},
		{"no sources", previous, nil, "cannot be verified without their Sources"},
		{"unreadable input", previous, missing, "read target-contract input sample@1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := catalog.ReissueLockScoped([]environment.Environment{env}, tc.lock, tc.sources)
			if !plugin.IsLockMismatch(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want a mismatch naming %q", err, tc.want)
			}
			if !reflect.DeepEqual(got, plugin.Lock{}) {
				t.Fatalf("refused reissue returned a lock: %+v", got)
			}
		})
	}

	// A lock without generation pins needs no sources.
	if got, err := catalog.ReissueLockScoped([]environment.Environment{env}, lock, nil); err != nil || !reflect.DeepEqual(got, lock) {
		t.Fatalf("Runtime-only lock: %v", err)
	}
}
