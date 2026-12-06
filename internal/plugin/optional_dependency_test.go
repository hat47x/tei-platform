package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// optDepFixture builds a package with two optional capability requirements, one
// the catalog satisfies and one it does not.
func optDepFixture(t *testing.T) (plugin.Definition, plugin.Catalog) {
	t.Helper()
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.present"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider}}
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{
			{
				Kind:     plugin.CapabilityDatabaseProvider,
				ID:       core.MustCanonicalID("database.present"),
				Optional: true,
			},
			{
				Kind:     plugin.CapabilityObservationProvider,
				ID:       core.MustCanonicalID("observation.absent"),
				Optional: true,
			},
		},
	}
	return definition, catalog
}

func optionalEntry(report plugin.OptionalDependencyReport, capability string) (plugin.OptionalDependency, bool) {
	for _, entry := range report.Optional {
		if entry.Capability == capability {
			return entry, true
		}
	}
	return plugin.OptionalDependency{}, false
}

// Satisfied and unsatisfied optional dependencies are both reported, and neither
// is an error.
func TestOptionalDependencyReportsBothStates(t *testing.T) {
	definition, catalog := optDepFixture(t)
	report := plugin.ProjectOptionalDependencies(definition, catalog)
	if report.Plugin != "tei.runtime.needy" || report.Version != "1.0.0" {
		t.Fatalf("identity = %s@%s", report.Plugin, report.Version)
	}
	if report.SatisfiedCount != 1 || report.UnsatisfiedCount != 1 {
		t.Fatalf("satisfied=%d unsatisfied=%d, want 1 and 1", report.SatisfiedCount, report.UnsatisfiedCount)
	}
	if len(report.Optional) != 2 {
		t.Fatalf("optional = %+v", report.Optional)
	}

	present, ok := optionalEntry(report, "database-provider database.present")
	if !ok {
		t.Fatal("the satisfied dependency is missing from the report")
	}
	if !present.Satisfied {
		t.Fatalf("satisfied entry = %+v", present)
	}
	if present.Chosen != "tei.database.present" || present.ChosenVersion != "1.0.0" {
		t.Fatalf("chosen = %+v", present)
	}
	if len(present.Gain) == 0 {
		t.Fatal("a satisfied dependency must name what the package gains")
	}

	absent, ok := optionalEntry(report, "observation-provider observation.absent")
	if !ok {
		t.Fatal("the unsatisfied dependency is missing from the report")
	}
	if absent.Satisfied {
		t.Fatalf("unsatisfied entry = %+v", absent)
	}
	if absent.Chosen != "" || absent.ChosenVersion != "" {
		t.Fatalf("an unsatisfied dependency has nothing chosen: %+v", absent)
	}
	if len(absent.Gain) != 0 {
		t.Fatalf("an unsatisfied dependency gains nothing: %v", absent.Gain)
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}
}

// A package with no optional dependencies yields an empty report, which is not
// an error.
func TestOptionalDependencyEmptyForAPackageWithoutOptionals(t *testing.T) {
	plain := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.plain"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{{
			Plugin:          core.MustCanonicalID("tei.other.required"),
			CompatibleMajor: 1,
		}},
	}
	report := plugin.ProjectOptionalDependencies(plain, plugin.Catalog{})
	if len(report.Optional) != 0 {
		t.Fatalf("optional = %+v, want none", report.Optional)
	}
	if report.SatisfiedCount != 0 || report.UnsatisfiedCount != 0 {
		t.Fatalf("counts = %d/%d, want 0/0", report.SatisfiedCount, report.UnsatisfiedCount)
	}
}

// A required capability requirement is not reported as optional: the two kinds
// of dependency stay apart.
func TestOptionalDependencyDoesNotReportRequiredCapabilities(t *testing.T) {
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind:     plugin.CapabilityDatabaseProvider,
			ID:       core.MustCanonicalID("database.required"),
			Optional: false,
		}},
	}
	report := plugin.ProjectOptionalDependencies(definition, plugin.Catalog{})
	if len(report.Optional) != 0 {
		t.Fatalf("a required capability appeared as optional: %+v", report.Optional)
	}
}

// The projection is deterministic and does not mutate the catalog.
func TestOptionalDependencyIsDeterministicAndReadOnly(t *testing.T) {
	definition, catalog := optDepFixture(t)
	before := len(catalog.Plugins)
	first := plugin.ProjectOptionalDependencies(definition, catalog)
	second := plugin.ProjectOptionalDependencies(definition, catalog)
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if len(first.Optional) != len(second.Optional) {
		t.Fatalf("unstable entry count")
	}
	for i := range first.Optional {
		if first.Optional[i].Capability != second.Optional[i].Capability ||
			first.Optional[i].Satisfied != second.Optional[i].Satisfied {
			t.Fatalf("unstable entry %d", i)
		}
	}
}

func TestOptionalDependencyVocabularyIsStable(t *testing.T) {
	if plugin.OptionalDependencySchemaVersion != "tei.plugin-optional-dependency/v0" {
		t.Fatalf("OptionalDependencySchemaVersion = %q", plugin.OptionalDependencySchemaVersion)
	}
	definition, catalog := optDepFixture(t)
	got := plugin.ProjectOptionalDependencies(definition, catalog)
	if got.SchemaVersion != "tei.plugin-optional-dependency/v0" {
		t.Fatalf("result schemaVersion = %q", got.SchemaVersion)
	}
	// The ceiling must name that the declaration syntax is still not implemented:
	// this projection reads the model flag, it does not add a syntax for it.
	found := false
	for _, claim := range got.NotEstablished {
		if claim == "optional-dependency-declaration-syntax" {
			found = true
		}
	}
	if !found {
		t.Fatalf("notEstablished lost the declaration-syntax claim: %v", got.NotEstablished)
	}
}
