package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// closureCapabilityFixture builds a catalog with one provider and a root that
// requires the provider's capability.
func closureCapabilityFixture(t *testing.T) (plugin.Definition, plugin.Catalog) {
	t.Helper()
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.closure"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.closure"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider}}
	root := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.closure.root"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.closure"),
		}},
	}
	return root, catalog
}

func capabilityClosureNodeFor(closure plugin.DependencyClosure, name string) (plugin.ClosureNode, bool) {
	for _, node := range closure.Nodes {
		if node.Plugin == name {
			return node, true
		}
	}
	return plugin.ClosureNode{}, false
}

// The closure walks a capability requirement the same way it walks an id one:
// the implementation that fills the need becomes a satisfied node, and the
// need's own key names the node.
func TestDependencyClosureWalksACapabilityRequirement(t *testing.T) {
	root, catalog := closureCapabilityFixture(t)
	closure := plugin.ResolveDependencyClosure(root, catalog)
	node, ok := capabilityClosureNodeFor(closure, "observation.closure")
	if !ok {
		t.Fatalf("the capability requirement must appear in the closure: %+v", closure.Nodes)
	}
	if node.State != plugin.ClosureSatisfied {
		t.Fatalf("the requirement must be satisfied: %+v", node)
	}
	if node.Version != "1.0.0" {
		t.Fatalf("the filling implementation's version must be recorded: %+v", node)
	}
}

// A capability requirement nobody can fill is missing, with the resolver's own
// code, so a caller sees the same refusal the resolver would produce.
func TestDependencyClosureReportsAMissingCapabilityRequirement(t *testing.T) {
	root, catalog := closureCapabilityFixture(t)
	absent := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.closure.absent"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.absent"),
		}},
	}
	_ = absent
	root.RequiresCapabilities = []plugin.CapabilityRequirement{{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.absent"),
	}}
	closure := plugin.ResolveDependencyClosure(root, catalog)
	node, ok := capabilityClosureNodeFor(closure, "database.absent")
	if !ok {
		t.Fatalf("the missing capability must appear in the closure: %+v", closure.Nodes)
	}
	if node.State != plugin.ClosureMissing {
		t.Fatalf("the requirement must be missing: %+v", node)
	}
	if node.ResolverCode == "" {
		t.Fatalf("the resolver's code must be carried: %+v", node)
	}
}

// An OPTIONAL capability requirement nobody fills is satisfied-by-absence: it
// is not an error, and it does not join the missing list.
func TestDependencyClosureAllowsAnUnfilledOptionalCapability(t *testing.T) {
	root, catalog := closureCapabilityFixture(t)
	root.RequiresCapabilities = []plugin.CapabilityRequirement{{
		Kind:     plugin.CapabilityDatabaseProvider,
		ID:       core.MustCanonicalID("database.absent"),
		Optional: true,
	}}
	closure := plugin.ResolveDependencyClosure(root, catalog)
	node, ok := capabilityClosureNodeFor(closure, "database.absent")
	if !ok {
		t.Fatalf("the optional capability must appear in the closure: %+v", closure.Nodes)
	}
	if node.State != plugin.ClosureSatisfied {
		t.Fatalf("an optional need must not be reported as missing: %+v", node)
	}
	for _, missing := range closure.Missing {
		if missing == "database.absent" {
			t.Fatalf("an optional need must not join the missing list: %+v", closure.Missing)
		}
	}
}

// A capability requirement that resolves to a provider with its own id
// requirements pulls those in transitively, at the right depth.
func TestDependencyClosurePullsTheFillerOwnRequirements(t *testing.T) {
	root, catalog := closureCapabilityFixture(t)
	helper := plugin.Definition{
		ID:      core.MustCanonicalID("tei.helper.closure"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	providerID := core.MustCanonicalID("tei.observer.closure")
	_ = providerID
	// The provider requires the helper by id.
	catalog.Plugins[0].Requires = []plugin.Requirement{
		{Plugin: helper.ID, CompatibleMajor: 1},
	}
	catalog.Plugins = append(catalog.Plugins, helper)
	closure := plugin.ResolveDependencyClosure(root, catalog)
	node, ok := capabilityClosureNodeFor(closure, "tei.helper.closure")
	if !ok {
		t.Fatalf("the filler's own requirement must be pulled in: %+v", closure.Nodes)
	}
	if node.Depth != 2 {
		t.Fatalf("the transitive requirement must be one level below: %+v", node)
	}
	_ = environment.Environment{}
}
