package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// couplingFixture builds a two-level dependency chain where each dependency
// provides a different set of capabilities, so the report has something to
// attribute to each row.
func couplingFixture(t *testing.T) (plugin.Definition, plugin.Catalog) {
	t.Helper()
	leaf := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.coupling.leaf"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{
			{
				Kind:              plugin.CapabilityDatabaseProvider,
				ID:                core.MustCanonicalID("coupling.leaf.db"),
				DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
			},
			{
				Kind:     plugin.CapabilityEditorIntelligence,
				ID:       core.MustCanonicalID("coupling.leaf.editor"),
				Features: []environment.Feature{environment.FeatureSQLAnalysis},
			},
		},
		External: []plugin.ExternalRequirement{
			{Scope: "host", Kind: "network", Name: "coupling-endpoint"},
		},
	}
	middle := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.coupling.middle"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: leaf.ID, CompatibleMajor: 1},
		},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("coupling.middle.exec"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
	root := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.coupling.root"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: middle.ID, CompatibleMajor: 1},
		},
	}
	return root, plugin.Catalog{Plugins: []plugin.Definition{leaf, middle}}
}

func couplingRow(coupling plugin.DependencyCoupling, id string) (plugin.CouplingRow, bool) {
	for _, row := range coupling.Rows {
		if row.Plugin == id {
			return row, true
		}
	}
	return plugin.CouplingRow{}, false
}

// Each dependency is reported with exactly the capabilities it provides, so an
// author can see the vendor surface one plugin id binds them to.
func TestDependencyCouplingAttributesCapabilitiesToEachDependency(t *testing.T) {
	root, catalog := couplingFixture(t)
	closure := plugin.ResolveDependencyClosure(root, catalog)
	coupling := plugin.ProjectDependencyCoupling(closure, catalog)
	if coupling.Root != string(root.ID) || coupling.Version != root.Version {
		t.Fatalf("root = %s@%s", coupling.Root, coupling.Version)
	}
	if coupling.DirectCount != 1 || coupling.TransitiveCount != 1 {
		t.Fatalf("direct=%d transitive=%d", coupling.DirectCount, coupling.TransitiveCount)
	}
	if len(coupling.UnresolvedRows) != 0 {
		t.Fatalf("unexpected unresolved rows: %+v", coupling.UnresolvedRows)
	}

	middle, ok := couplingRow(coupling, "tei.runtime.coupling.middle")
	if !ok {
		t.Fatal("the direct dependency is missing from the report")
	}
	if len(middle.Capabilities) != 1 || !strings.Contains(middle.Capabilities[0], "deployment-executor") {
		t.Fatalf("middle capabilities = %v", middle.Capabilities)
	}
	if middle.Depth != 1 || middle.RequiredBy != "" {
		t.Fatalf("middle row = %+v; a direct requirement has no requiredBy", middle)
	}

	leaf, ok := couplingRow(coupling, "tei.runtime.coupling.leaf")
	if !ok {
		t.Fatal("the transitive dependency is missing from the report")
	}
	if len(leaf.Capabilities) != 2 {
		t.Fatalf("leaf capabilities = %v, want its two declarations", leaf.Capabilities)
	}
	if leaf.Depth != 2 || leaf.RequiredBy != "tei.runtime.coupling.middle" {
		t.Fatalf("leaf row = %+v", leaf)
	}
	if len(leaf.ExternalRequirements) != 1 || !strings.Contains(leaf.ExternalRequirements[0], "coupling-endpoint") {
		t.Fatalf("leaf external requirements = %v", leaf.ExternalRequirements)
	}
	// The surface count is the distinct set, not the sum: the leaf's two plus the
	// middle's one here.
	if coupling.CapabilityCount != 3 {
		t.Fatalf("capabilityCount = %d, want 3 distinct", coupling.CapabilityCount)
	}
	if len(coupling.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}
}

// The projection describes the version the closure chose, not another version the
// catalog happens to hold.
func TestDependencyCouplingDescribesTheResolvedVersion(t *testing.T) {
	root, catalog := couplingFixture(t)
	// Add a newer version of the leaf that provides a different capability set.
	newer := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.coupling.leaf"),
		Version: "1.5.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityMigrationProvider,
			ID:   core.MustCanonicalID("coupling.leaf.migration"),
		}},
	}
	catalog.Plugins = append(catalog.Plugins, newer)
	closure := plugin.ResolveDependencyClosure(root, catalog)
	// The resolver picks the newest compatible version, which is the 1.5.0.
	coupling := plugin.ProjectDependencyCoupling(closure, catalog)
	leaf, _ := couplingRow(coupling, "tei.runtime.coupling.leaf")
	if leaf.Version != "1.5.0" {
		t.Fatalf("leaf version = %q, want the version the resolver chose", leaf.Version)
	}
	if len(leaf.Capabilities) != 1 || !strings.Contains(leaf.Capabilities[0], "migration-provider") {
		t.Fatalf("leaf capabilities = %v, want the 1.5.0 declarations", leaf.Capabilities)
	}
}

// An unresolved dependency is kept out of the coupling rows: describing what an
// unchosen definition brings would be a guess.
func TestDependencyCouplingKeepsUnresolvedDependenciesSeparate(t *testing.T) {
	root := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.coupling.root"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.coupling.absent"), CompatibleMajor: 1},
		},
	}
	catalog := plugin.Catalog{}
	closure := plugin.ResolveDependencyClosure(root, catalog)
	coupling := plugin.ProjectDependencyCoupling(closure, catalog)
	if len(coupling.Rows) != 0 {
		t.Fatalf("resolved rows = %+v, want none", coupling.Rows)
	}
	if len(coupling.UnresolvedRows) != 1 {
		t.Fatalf("unresolved rows = %+v, want the missing dependency", coupling.UnresolvedRows)
	}
	if coupling.UnresolvedRows[0].Plugin != "tei.runtime.coupling.absent" {
		t.Fatalf("unresolved row = %+v", coupling.UnresolvedRows[0])
	}
	if coupling.UnresolvedRows[0].State == plugin.ClosureSatisfied {
		t.Fatal("an unresolved dependency must not be reported as satisfied")
	}
	if coupling.CapabilityCount != 0 {
		t.Fatalf("an unresolved dependency must not contribute capabilities: %d", coupling.CapabilityCount)
	}
}

// The projection adds no resolution: an empty closure yields an empty coupling
// report rather than a catalog scan.
func TestDependencyCouplingAddsNoResolution(t *testing.T) {
	root, catalog := couplingFixture(t)
	// A closure with no nodes describes nothing; the projection must not go and
	// find dependencies on its own.
	empty := plugin.DependencyClosure{Root: string(root.ID), Version: root.Version, Nodes: []plugin.ClosureNode{}}
	coupling := plugin.ProjectDependencyCoupling(empty, catalog)
	if len(coupling.Rows) != 0 || len(coupling.UnresolvedRows) != 0 {
		t.Fatalf("the projection resolved dependencies the closure did not: %+v", coupling)
	}
	if coupling.CapabilityCount != 0 {
		t.Fatalf("capabilityCount = %d, want 0", coupling.CapabilityCount)
	}
}

// The report is deterministic and does not mutate the catalog.
func TestDependencyCouplingIsDeterministicAndReadOnly(t *testing.T) {
	root, catalog := couplingFixture(t)
	before := len(catalog.Plugins)
	first := plugin.ProjectDependencyCoupling(plugin.ResolveDependencyClosure(root, catalog), catalog)
	second := plugin.ProjectDependencyCoupling(plugin.ResolveDependencyClosure(root, catalog), catalog)
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if len(first.Rows) != len(second.Rows) {
		t.Fatalf("unstable row count")
	}
	for i := range first.Rows {
		if first.Rows[i].Plugin != second.Rows[i].Plugin ||
			strings.Join(first.Rows[i].Capabilities, ",") != strings.Join(second.Rows[i].Capabilities, ",") {
			t.Fatalf("unstable row %d", i)
		}
	}
}

func TestDependencyCouplingVocabularyIsStable(t *testing.T) {
	if plugin.DependencyCouplingSchemaVersion != "tei.plugin-dependency-coupling/v0" {
		t.Fatalf("DependencyCouplingSchemaVersion = %q", plugin.DependencyCouplingSchemaVersion)
	}
	got := plugin.ProjectDependencyCoupling(plugin.DependencyClosure{}, plugin.Catalog{})
	if got.SchemaVersion != "tei.plugin-dependency-coupling/v0" {
		t.Fatalf("result schemaVersion = %q", got.SchemaVersion)
	}
	// The ceiling must name both what this projection does not claim and the
	// thing it exists to make visible without deciding.
	for _, claim := range []string{
		"capability-requirement-declaration",
		"alternative-provider-availability",
		"runtime-authority",
		"install-or-enable",
	} {
		found := false
		for _, value := range got.NotEstablished {
			if value == claim {
				found = true
			}
		}
		if !found {
			t.Fatalf("notEstablished lost %q: %v", claim, got.NotEstablished)
		}
	}
}
