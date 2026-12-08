package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// adoptionCapabilityFixture builds a catalog where the environment selects a
// root plugin and names the provider. The package under adoption is not yet in
// the catalog.
func adoptionCapabilityFixture(t *testing.T) (plugin.Catalog, plugin.Definition, environment.Environment) {
	t.Helper()
	root := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.root"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("runtime.root"),
			Actions: []deployment.ActionKind{"application-start"},
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{root}}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: root.ID, CompatibleMajor: 1},
	}
	return catalog, root, env
}

func verificationOf(definition plugin.Definition) plugin.PackageVerification {
	return plugin.PackageVerification{
		Verified:   true,
		Plugin:     &plugin.Identity{ID: definition.ID, Version: definition.Version},
		Definition: &definition,
	}
}

// A package that asks for a capability by name is adoptable when the
// environment's selection can fill the need: the adoption check resolves the
// capability requirement with the same rule the resolver and the lock use.
func TestAdoptionHonorsACapabilityRequirementTheEnvironmentCanFill(t *testing.T) {
	catalog, root, env := adoptionCapabilityFixture(t)
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.adopt"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.adopt"),
		}},
	}
	catalog.Plugins = append(catalog.Plugins, provider)
	env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: provider.ID, CompatibleMajor: 1})

	arriving := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.arriving"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.adopt"),
		}},
	}
	// The environment must name the arriving package itself, or the adoption
	// check refuses before the capability requirement is even considered.
	env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: arriving.ID, CompatibleMajor: 1})

	report := plugin.CheckPackageAdoption(verificationOf(arriving), catalog, env)
	if len(report.Blockers) != 0 {
		t.Fatalf("the package must be adoptable: %+v", report.Blockers)
	}
	found := false
	for _, identity := range report.ResolvedPlugins {
		if identity.ID == arriving.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the arriving package must be in the resolution: %+v", report.ResolvedPlugins)
	}
	_ = root
}

// A package whose capability requirement nobody can fill is refused, and the
// refusal carries the resolver's diagnostic rather than a silent pass.
func TestAdoptionRefusesACapabilityRequirementNobodyCanFill(t *testing.T) {
	catalog, root, env := adoptionCapabilityFixture(t)
	_ = root
	arriving := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.arriving"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.absent"),
		}},
	}
	env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: arriving.ID, CompatibleMajor: 1})

	report := plugin.CheckPackageAdoption(verificationOf(arriving), catalog, env)
	if len(report.Blockers) == 0 {
		t.Fatal("a capability nobody provides must block adoption")
	}
	found := false
	for _, blocker := range report.Blockers {
		if blocker.ResolverCode != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the refusal must carry the resolver's diagnostic: %+v", report.Blockers)
	}
}

// An optional capability requirement that nobody can fill does not block
// adoption: the package can run without it.
func TestAdoptionAllowsAnUnfilledOptionalCapabilityRequirement(t *testing.T) {
	catalog, root, env := adoptionCapabilityFixture(t)
	_ = root
	arriving := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.arriving"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind:     plugin.CapabilityObservationProvider,
			ID:       core.MustCanonicalID("observation.absent"),
			Optional: true,
		}},
	}
	env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: arriving.ID, CompatibleMajor: 1})

	report := plugin.CheckPackageAdoption(verificationOf(arriving), catalog, env)
	for _, blocker := range report.Blockers {
		t.Fatalf("an unfilled optional dependency must not block adoption: %+v", blocker)
	}
}
