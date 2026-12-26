package plugin_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/plugin"
)

// searchCatalogFixture is a small declared catalog with enough variety that each
// selector has something to include and something to exclude.
func searchCatalogFixture(t *testing.T) plugin.Catalog {
	t.Helper()
	postgres := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.postgres"),
		Version: "1.4.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.postgres"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
			Features:          []environment.Feature{environment.FeatureSQLAnalysis},
			Permissions: []permission.Spec{{
				Kind: permission.KindFilesystem, Access: permission.AccessRead, Scope: "/var/tei",
			}},
		}},
	}
	oracle := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.oracle"),
		Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeProcess},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.oracle"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderOracle},
		}},
	}
	executor := plugin.Definition{
		ID:      core.MustCanonicalID("tei.deployment.executor"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("deployment.executor"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
		Requires: []plugin.Requirement{{
			Plugin: core.MustCanonicalID("tei.database.postgres"), CompatibleMajor: 1,
		}},
	}
	return plugin.Catalog{Plugins: []plugin.Definition{postgres, oracle, executor}}
}

func mustSearchCatalog(t *testing.T, catalog plugin.Catalog, in plugin.CatalogSearchInput) plugin.CatalogSearch {
	t.Helper()
	got, err := plugin.SearchCatalog(catalog, in)
	if err != nil {
		t.Fatalf("SearchCatalog(%+v): %v", in, err)
	}
	return got
}

func TestSearchCatalogRejectsUnknownSelectors(t *testing.T) {
	for _, in := range []plugin.CatalogSearchInput{
		{CapabilityKind: "operator"},
		{Runtime: "wasm"},
		{PermissionKind: "x"},
	} {
		got, err := plugin.SearchCatalog(plugin.Catalog{}, in)
		if err == nil || got.SchemaVersion != "" || got.Matches != nil {
			t.Errorf("SearchCatalog(%+v) = %+v, %v; want a refusal, not a search result", in, got, err)
		}
	}
}

func searchIDs(result plugin.CatalogSearch) []string {
	out := make([]string, 0, len(result.Matches))
	for _, m := range result.Matches {
		out = append(out, m.ID+"@"+m.Version)
	}
	return out
}

func TestSearchCatalogListsEverythingWhenNoSelectorIsGiven(t *testing.T) {
	catalog := searchCatalogFixture(t)
	got := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{})
	if got.TotalMatched != 3 || len(got.Matches) != 3 {
		t.Fatalf("totalMatched=%d matches=%d, want the whole catalog", got.TotalMatched, len(got.Matches))
	}
	if got.CatalogSize != 3 {
		t.Fatalf("catalogSize=%d", got.CatalogSize)
	}
	// Sorted by id, then newest version first.
	want := "tei.database.oracle@2.0.0,tei.database.postgres@1.4.0,tei.deployment.executor@1.0.0"
	if strings.Join(searchIDs(got), ",") != want {
		t.Fatalf("order = %v, want %s", searchIDs(got), want)
	}
	if len(got.NotEstablished) == 0 {
		t.Fatal("a catalog search must name what it does not claim")
	}
}

func TestSearchCatalogFiltersByCapabilityKind(t *testing.T) {
	catalog := searchCatalogFixture(t)
	got := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		CapabilityKind: string(plugin.CapabilityDatabaseProvider),
	})
	if got.TotalMatched != 2 {
		t.Fatalf("totalMatched=%d, want the two database providers", got.TotalMatched)
	}
	for _, m := range got.Matches {
		if !strings.Contains(m.ID, "database.") {
			t.Fatalf("unexpected match %q", m.ID)
		}
	}
}

func TestSearchCatalogFiltersByDatabaseProviderAndFeature(t *testing.T) {
	catalog := searchCatalogFixture(t)
	provider := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		DatabaseProvider: string(environment.ProviderOracle),
	})
	if got := searchIDs(provider); len(got) != 1 || !strings.HasPrefix(got[0], "tei.database.oracle") {
		t.Fatalf("provider filter = %v", got)
	}
	feature := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		Feature: string(environment.FeatureSQLAnalysis),
	})
	if got := searchIDs(feature); len(got) != 1 || !strings.HasPrefix(got[0], "tei.database.postgres") {
		t.Fatalf("feature filter = %v", got)
	}
	// A feature no declared plugin provides is an empty result, not an error.
	missing := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		Feature: string(environment.FeatureDatabaseWorkbench),
	})
	if missing.TotalMatched != 0 || len(missing.Matches) != 0 {
		t.Fatalf("unprovided feature matched: %v", searchIDs(missing))
	}
}

func TestSearchCatalogFiltersByDependencyAndPermission(t *testing.T) {
	catalog := searchCatalogFixture(t)
	dependant := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		RequiresPlugin: "tei.database.postgres",
	})
	if got := searchIDs(dependant); len(got) != 1 || !strings.HasPrefix(got[0], "tei.deployment.executor") {
		t.Fatalf("dependency filter = %v", got)
	}
	permitted := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		PermissionKind: string(permission.KindFilesystem),
	})
	if got := searchIDs(permitted); len(got) != 1 || !strings.HasPrefix(got[0], "tei.database.postgres") {
		t.Fatalf("permission filter = %v", got)
	}
}

func TestSearchCatalogFiltersByCompatibleMajorAndRuntime(t *testing.T) {
	catalog := searchCatalogFixture(t)
	major := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{CompatibleMajor: 2})
	if got := searchIDs(major); len(got) != 1 || !strings.HasPrefix(got[0], "tei.database.oracle") {
		t.Fatalf("major filter = %v", got)
	}
	process := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{Runtime: string(plugin.RuntimeProcess)})
	if got := searchIDs(process); len(got) != 1 || !strings.HasPrefix(got[0], "tei.database.oracle") {
		t.Fatalf("runtime filter = %v", got)
	}
}

func TestSearchCatalogTextMatchesIDAndCapabilityID(t *testing.T) {
	catalog := searchCatalogFixture(t)
	byPluginID := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{Text: "postgres"})
	if byPluginID.TotalMatched != 1 {
		t.Fatalf("text on plugin id matched %d", byPluginID.TotalMatched)
	}
	// The capability id is "deployment.executor", which the plugin id also
	// contains, so this asserts the capability path is at least consulted.
	byCapability := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{Text: "executor"})
	if byCapability.TotalMatched != 1 {
		t.Fatalf("text on capability id matched %d", byCapability.TotalMatched)
	}
	// A text no plugin or capability carries is empty, not an error.
	none := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{Text: "no-such-thing"})
	if none.TotalMatched != 0 {
		t.Fatalf("unmatched text matched %d", none.TotalMatched)
	}
}

// An empty result must marshal as an empty array, not `null`. A caller reading
// `matches[]` cannot tell a null apart from a missing field, and the command is
// documented as returning a list (#6895 の実CLI観測で見つけた穴).
func TestSearchCatalogEmptyMatchesMarshalAsAnArray(t *testing.T) {
	got := mustSearchCatalog(t, plugin.Catalog{}, plugin.CatalogSearchInput{
		CapabilityKind: string(plugin.CapabilityObservationProvider),
	})
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded struct {
		Matches json.RawMessage `json:"matches"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(decoded.Matches) != "[]" {
		t.Fatalf("matches marshalled as %s, want []", decoded.Matches)
	}
}

// The echoed query uses the same camelCase keys as the rest of the surface and
// omits unset selectors, so a reader is not shown eleven zero values.
func TestSearchCatalogQueryEchoUsesTheContractKeys(t *testing.T) {
	got := mustSearchCatalog(t, plugin.Catalog{}, plugin.CatalogSearchInput{
		CapabilityKind: string(plugin.CapabilityObservationProvider),
	})
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded struct {
		Query map[string]any `json:"query"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.Query) != 1 {
		t.Fatalf("query echoed %d selectors, want only the one that was set: %v", len(decoded.Query), decoded.Query)
	}
	if _, ok := decoded.Query["capabilityKind"]; !ok {
		t.Fatalf("query is missing the capabilityKind key: %v", decoded.Query)
	}
	for _, forbidden := range []string{"ID", "CapabilityKind", "CompatibleMajor"} {
		if _, ok := decoded.Query[forbidden]; ok {
			t.Fatalf("query carries the Go field name %q instead of the contract key: %v", forbidden, decoded.Query)
		}
	}
}

// A capped page must not read as the whole catalog: TotalMatched keeps the real
// count and Omitted names what the page dropped.
func TestSearchCatalogLimitKeepsTheDroppedCount(t *testing.T) {
	catalog := searchCatalogFixture(t)
	got := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{Limit: 1})
	if len(got.Matches) != 1 {
		t.Fatalf("matches=%d", len(got.Matches))
	}
	if got.TotalMatched != 3 || got.Omitted != 2 {
		t.Fatalf("totalMatched=%d omitted=%d, want 3 and 2", got.TotalMatched, got.Omitted)
	}
}

// An impossible combination returns nothing rather than the union of its parts.
func TestSearchCatalogCombinesSelectorsConjunctively(t *testing.T) {
	catalog := searchCatalogFixture(t)
	got := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		CapabilityKind:  string(plugin.CapabilityDatabaseProvider),
		Runtime:         string(plugin.RuntimeProcess),
		CompatibleMajor: 2,
	})
	if got.TotalMatched != 1 || !strings.HasPrefix(got.Matches[0].ID, "tei.database.oracle") {
		t.Fatalf("conjunction = %v", searchIDs(got))
	}
	// The fixture has builtin database providers, but none with major 2.
	none := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{
		CapabilityKind:  "database-provider",
		Runtime:         "builtin",
		CompatibleMajor: 2,
	})
	if none.TotalMatched != 0 {
		t.Fatalf("impossible conjunction matched %v", searchIDs(none))
	}
}

// The projection is deterministic and does not mutate the catalog.
func TestSearchCatalogIsDeterministicAndReadOnly(t *testing.T) {
	catalog := searchCatalogFixture(t)
	before := len(catalog.Plugins)
	first := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{})
	second := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{})
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if strings.Join(searchIDs(first), ",") != strings.Join(searchIDs(second), ",") {
		t.Fatalf("unstable results")
	}
	if first.Matches[0].Version != second.Matches[0].Version {
		t.Fatalf("unstable version projection")
	}
}

// The entry projection carries the declaration a reader needs, and never claims
// a selection or an acceptance.
func TestSearchCatalogEntryProjectsDeclarations(t *testing.T) {
	catalog := searchCatalogFixture(t)
	got := mustSearchCatalog(t, catalog, plugin.CatalogSearchInput{ID: "tei.database.postgres"})
	if got.TotalMatched != 1 {
		t.Fatalf("matched %d", got.TotalMatched)
	}
	entry := got.Matches[0]
	if entry.Runtime != string(plugin.RuntimeBuiltin) {
		t.Fatalf("runtime=%q", entry.Runtime)
	}
	if entry.ArtifactBound {
		t.Fatalf("the fixture has no artifact digest: %+v", entry)
	}
	if len(entry.Capabilities) != 1 || !strings.Contains(entry.Capabilities[0], "database.postgres") {
		t.Fatalf("capabilities=%v", entry.Capabilities)
	}
	if len(entry.Permissions) != 1 {
		t.Fatalf("permissions=%v", entry.Permissions)
	}
	if len(entry.ProvidesFeatures) != 1 || entry.ProvidesFeatures[0] != string(environment.FeatureSQLAnalysis) {
		t.Fatalf("features=%v", entry.ProvidesFeatures)
	}
	if len(entry.ProvidesDatabaseProviders) != 1 {
		t.Fatalf("providers=%v", entry.ProvidesDatabaseProviders)
	}
	// Every ceiling claim is reported, so a match never reads as usable.
	for _, claim := range []string{"environment-selection", "dependency-resolution", "runtime-authority"} {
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

func TestCatalogSearchSchemaVersionIsPinned(t *testing.T) {
	if plugin.CatalogSearchSchemaVersion != "tei.plugin-catalog.search/v0" {
		t.Fatalf("CatalogSearchSchemaVersion = %q; changing it changes the external contract", plugin.CatalogSearchSchemaVersion)
	}
	got := mustSearchCatalog(t, plugin.Catalog{}, plugin.CatalogSearchInput{})
	if got.SchemaVersion != "tei.plugin-catalog.search/v0" {
		t.Fatalf("result schemaVersion=%q", got.SchemaVersion)
	}
}
