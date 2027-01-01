package plugin_test

import (
	"strings"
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

// A plugin counts as this environment's own once it is in the set, however it
// got there, and only plugins in the set can fill its needs. want lists the resolved set; an empty want means refused, and the
// refusal names the capability or plugin in refusal.
func TestEveryResolvedPluginsNeedsAreChecked(t *testing.T) {
	def := func(id, version string) plugin.Definition {
		return plugin.Definition{ID: core.MustCanonicalID(id), Version: version, Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}}
	}
	provides := func(d plugin.Definition, id string) plugin.Definition {
		d.Provides = append(d.Provides, plugin.Capability{Kind: plugin.CapabilityObservationProvider, ID: core.MustCanonicalID(id)})
		return d
	}
	needs := func(d plugin.Definition, id string, optional bool) plugin.Definition {
		d.RequiresCapabilities = append(d.RequiresCapabilities, plugin.CapabilityRequirement{Kind: plugin.CapabilityObservationProvider, ID: core.MustCanonicalID(id), Optional: optional})
		return d
	}
	requires := func(d plugin.Definition, id string) plugin.Definition {
		d.Requires = append(d.Requires, plugin.Requirement{Plugin: core.MustCanonicalID(id), CompatibleMajor: 1})
		return d
	}
	app := def("tei.app", "1.0.0")
	for name, tc := range map[string]struct {
		plugins []plugin.Definition
		want    string
		refusal string
	}{
		"a dependency's unfilled need is refused": {
			plugins: []plugin.Definition{requires(app, "tei.lib"), needs(def("tei.lib", "1.0.0"), "need.absent", false)},
			refusal: "need.absent",
		},
		"a dependency's unfilled optional need is allowed": {
			plugins: []plugin.Definition{requires(app, "tei.lib"), needs(def("tei.lib", "1.0.0"), "need.absent", true)},
			want:    "tei.app@1.0.0 tei.lib@1.0.0",
		},
		"a dependency fills the need, a newer unselected provider does not join": {
			plugins: []plugin.Definition{needs(requires(app, "tei.lib"), "need.one", false), provides(def("tei.lib", "1.0.0"), "need.one"), provides(def("tei.other", "2.0.0"), "need.one")},
			want:    "tei.app@1.0.0 tei.lib@1.0.0",
		},
		"an unselected provider does not fill an optional need": {
			plugins: []plugin.Definition{needs(app, "need.one", true), provides(def("tei.one", "1.0.0"), "need.one")},
			want:    "tei.app@1.0.0",
		},
		"two providers are refused for an optional need too": {
			plugins: []plugin.Definition{needs(requires(requires(app, "tei.lib"), "tei.one"), "need.one", true), provides(def("tei.lib", "1.0.0"), "need.one"), provides(def("tei.one", "1.0.0"), "need.one")},
			refusal: "tei.lib, tei.one",
		},
		"another version of a resolved plugin does not fill a need": {
			plugins: []plugin.Definition{needs(requires(app, "tei.lib"), "need.one", false), def("tei.lib", "1.0.0"), provides(def("tei.lib", "2.0.0"), "need.one")},
			refusal: "need.one",
		},
		"an unresolved version's need is not read": {
			plugins: []plugin.Definition{app, needs(def("tei.app", "0.9.0"), "need.absent", false)},
			want:    "tei.app@1.0.0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := environment.Environment{ID: core.MustCanonicalID("development")}
			env.Plugins = []environment.ExtensionRequirement{{ID: app.ID, CompatibleMajor: 1}}
			resolved, err := plugin.Catalog{Plugins: tc.plugins}.ResolveEnvironmentScoped(env)
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Fatalf("want a refusal naming %s, got %v (%+v)", tc.refusal, err, resolved.Plugins)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range resolved.Plugins {
				got = append(got, string(p.ID)+"@"+p.Version)
			}
			if strings.Join(got, " ") != tc.want {
				t.Fatalf("resolved %v, want %s", got, tc.want)
			}
		})
	}
}
