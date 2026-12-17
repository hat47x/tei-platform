package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

func mustResolveCandidates(t *testing.T, definition plugin.Definition, catalog plugin.Catalog, requirement *plugin.CapabilityRequirement) plugin.CandidateSet {
	t.Helper()
	got, err := plugin.ResolveCandidates(definition, catalog, requirement)
	if err != nil {
		t.Fatalf("ResolveCandidates(%+v): %v", requirement, err)
	}
	return got
}

func TestCandidateSetRejectsAnUnknownCapabilityKind(t *testing.T) {
	requirement := plugin.CapabilityRequirement{Kind: "operator", ID: "database.memo", Optional: true}
	got, err := plugin.ResolveCandidates(plugin.Definition{}, plugin.Catalog{}, &requirement)
	if err == nil || !strings.Contains(err.Error(), `"operator"`) || got.SchemaVersion != "" || got.Requirements != nil {
		t.Fatalf("unknown optional requirement must be refused, not reported missing: %+v, %v", got, err)
	}
}

func candidateSetEntry(set plugin.CandidateSet, key string) (plugin.RequirementCandidates, bool) {
	for _, entry := range set.Requirements {
		if entry.Capability == key || entry.Plugin == key {
			return entry, true
		}
	}
	return plugin.RequirementCandidates{}, false
}

// An id requirement resolves to the candidates the resolver would consider, and
// two candidates of DIFFERENT versions are not ambiguous: the newest wins, the
// same rule resolvePlugin uses.
func TestCandidateSetByPluginIdUsesTheResolverVersionRule(t *testing.T) {
	older := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.pick"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	newer := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.pick"), Version: "1.2.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{older, newer}}
	definition := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime:  plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{{Plugin: older.ID, CompatibleMajor: 1}},
	}
	set := mustResolveCandidates(t, definition, catalog, nil)
	entry, ok := candidateSetEntry(set, "tei.runtime.pick")
	if !ok {
		t.Fatalf("the requirement is missing: %+v", set.Requirements)
	}
	if len(entry.Candidates) != 2 {
		t.Fatalf("candidates = %+v, want both versions", entry.Candidates)
	}
	if entry.Candidates[0].Version != "1.2.0" {
		t.Fatalf("candidates are not newest-first: %+v", entry.Candidates)
	}
	if entry.Ambiguous {
		t.Fatal("two different versions are not ambiguous; the newest wins")
	}
	if entry.Missing {
		t.Fatal("the requirement is satisfied")
	}
	if len(set.AmbiguousRequirements) != 0 {
		t.Fatalf("ambiguous requirements = %v", set.AmbiguousRequirements)
	}
}

// Two candidates of the SAME version cannot be told apart, so the version cannot
// be chosen and the requirement is ambiguous.
func TestCandidateSetReportsSameVersionAsAmbiguous(t *testing.T) {
	first := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.dup"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	second := first
	second.Provides = []plugin.Capability{{
		Kind: plugin.CapabilityObservationProvider,
		ID:   core.MustCanonicalID("runtime.dup.observer"),
	}}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{first, second}}
	definition := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime:  plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{{Plugin: first.ID, CompatibleMajor: 1}},
	}
	set := mustResolveCandidates(t, definition, catalog, nil)
	entry, _ := candidateSetEntry(set, "tei.runtime.dup")
	if !entry.Ambiguous {
		t.Fatal("two candidates of the same version must be ambiguous")
	}
	if len(set.AmbiguousRequirements) != 1 {
		t.Fatalf("ambiguous requirements = %v", set.AmbiguousRequirements)
	}
}

// A capability requirement collects every plugin that declares the capability,
// and several candidates stay ambiguous: unlike versions of one plugin, two
// vendors are not ordered by version.
func TestCandidateSetByCapabilityCollectsEveryProvider(t *testing.T) {
	first := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.one"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.any"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	second := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.two"), Version: "9.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.any"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	other := plugin.Definition{
		ID: core.MustCanonicalID("tei.editor.one"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityEditorIntelligence,
			ID:   core.MustCanonicalID("editor.any"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{first, second, other}}
	definition := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.any"),
	}
	set := mustResolveCandidates(t, definition, catalog, &requirement)
	entry, ok := candidateSetEntry(set, requirement.Key())
	if !ok {
		t.Fatalf("the capability requirement is missing: %+v", set.Requirements)
	}
	if len(entry.Candidates) != 2 {
		t.Fatalf("candidates = %+v, want both providers", entry.Candidates)
	}
	// The provider that does not declare the capability is not a candidate.
	for _, candidate := range entry.Candidates {
		if candidate.Plugin == "tei.editor.one" {
			t.Fatal("a plugin without the capability was collected")
		}
	}
	if !entry.Ambiguous {
		t.Fatal("two vendors offering the capability must stay ambiguous")
	}
	if len(entry.Candidates[0].Provides) == 0 {
		t.Fatal("a candidate must carry the capabilities it provides")
	}
	if len(set.AmbiguousRequirements) != 1 {
		t.Fatalf("ambiguous requirements = %v", set.AmbiguousRequirements)
	}
}

// A capability nobody provides is missing, not ambiguous.
func TestCandidateSetReportsMissingCapability(t *testing.T) {
	catalog := plugin.Catalog{}
	definition := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.absent"),
	}
	set := mustResolveCandidates(t, definition, catalog, &requirement)
	entry, _ := candidateSetEntry(set, requirement.Key())
	if !entry.Missing {
		t.Fatal("a capability nobody provides must be missing")
	}
	if entry.Ambiguous {
		t.Fatal("a missing requirement is not ambiguous")
	}
	if len(set.MissingRequirements) != 1 {
		t.Fatalf("missing requirements = %v", set.MissingRequirements)
	}
}

// The projection makes no choice: the catalog is not modified and the same
// inputs yield the same order.
func TestCandidateSetIsDeterministicAndReadOnly(t *testing.T) {
	first := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.one"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	second := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.two"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{first, second}}
	definition := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.any"),
	}
	before := len(catalog.Plugins)
	a := mustResolveCandidates(t, definition, catalog, &requirement)
	b := mustResolveCandidates(t, definition, catalog, &requirement)
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if len(a.Requirements) != len(b.Requirements) {
		t.Fatalf("unstable requirement count")
	}
	for i := range a.Requirements {
		if a.Requirements[i].Capability != b.Requirements[i].Capability {
			t.Fatalf("unstable order at %d", i)
		}
		if len(a.Requirements[i].Candidates) != len(b.Requirements[i].Candidates) {
			t.Fatalf("unstable candidates at %d", i)
		}
	}
}

func TestCandidateSetVocabularyIsStable(t *testing.T) {
	if plugin.CandidateSetSchemaVersion != "tei.plugin-candidate-set/v0" {
		t.Fatalf("CandidateSetSchemaVersion = %q", plugin.CandidateSetSchemaVersion)
	}
	got := mustResolveCandidates(t, plugin.Definition{}, plugin.Catalog{}, nil)
	if got.SchemaVersion != "tei.plugin-candidate-set/v0" {
		t.Fatalf("result schemaVersion = %q", got.SchemaVersion)
	}
	if len(got.NotEstablished) == 0 {
		t.Fatal("the projection must name what it does not claim")
	}
	// The capability requirement names itself the same way everywhere.
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.any"),
	}
	if !strings.Contains(requirement.Key(), "database-provider") ||
		!strings.Contains(requirement.Key(), "database.any") {
		t.Fatalf("Key = %q", requirement.Key())
	}
}
