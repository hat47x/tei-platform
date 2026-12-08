package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// scopedFixture builds a catalog where an unselected plugin also declares a
// capability requirement, so the boundary between selected and unselected is
// observable.
func scopedFixture(t *testing.T) (plugin.Definition, plugin.Definition, plugin.Catalog) {
	t.Helper()
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.any"),
		}},
	}
	needy := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.any"),
		}},
	}
	// An unselected plugin that requires a capability nobody provides. If the
	// resolver looked at it, the resolution would stop even though this
	// environment never selects it.
	unselected := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.unselected"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.absent"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider, needy, unselected}}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: provider.ID, CompatibleMajor: 1},
	}
	return needy, unselected, catalog
}

func scopedContains(set plugin.ResolvedSet, id core.CanonicalID) bool {
	for _, identity := range set.Plugins {
		if identity.ID == id {
			return true
		}
	}
	return false
}

// The product path resolves only the requirements the environment's own
// selections declare. An unselected plugin's capability requirement never
// reaches the resolver.
func TestScopedResolveIgnoresUnselectedRequirements(t *testing.T) {
	needy, unselected, catalog := scopedFixture(t)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: providerIDFor(t), CompatibleMajor: 1},
	}
	resolved, err := catalog.ResolveEnvironmentScoped(env)
	if err != nil {
		t.Fatalf("the unselected plugin's requirement must not stop the resolution: %v", err)
	}
	if !scopedContains(resolved, needy.ID) {
		t.Fatalf("the selected plugin is missing: %+v", resolved.Plugins)
	}
	if scopedContains(resolved, unselected.ID) {
		t.Fatalf("an unselected plugin must not join the resolution: %+v", resolved.Plugins)
	}
}

// BuildLockScoped records what THIS environment resolved. An unselected
// plugin's requirement never enters the lock.
func TestScopedBuildLockIgnoresUnselectedRequirements(t *testing.T) {
	_, unselected, catalog := scopedFixture(t)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needyIDFor(t), CompatibleMajor: 1},
		{ID: providerIDFor(t), CompatibleMajor: 1},
	}
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	found := false
	for _, el := range lock.Environments {
		if el.Environment != env.ID {
			continue
		}
		for _, p := range el.Plugins {
			if p.ID == unselected.ID {
				t.Fatalf("an unselected plugin entered the lock: %+v", el.Plugins)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("the lock is empty: %+v", lock.Environments)
	}
}

func needyIDFor(t *testing.T) core.CanonicalID {
	t.Helper()
	return core.MustCanonicalID("tei.runtime.needy")
}

func providerIDFor(t *testing.T) core.CanonicalID {
	t.Helper()
	return core.MustCanonicalID("tei.observer.present")
}
