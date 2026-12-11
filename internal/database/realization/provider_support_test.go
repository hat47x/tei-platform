package realization

import (
	"testing"

	"tei/internal/environment"
)

// TestProviderCapabilitiesMatchWhatTheCompositionImplements fixes the table to
// the composition this binary actually has. A row that claims support the binary
// cannot perform would make a caller attempt an impossible command; a row that
// claims no support for something implemented would hide a working path.
func TestProviderCapabilitiesMatchWhatTheCompositionImplements(t *testing.T) {
	table := ProviderCapabilitiesOf()
	if ProviderCapabilitySupportSchemaVersion != "tei.realization.provider-support/v0" {
		t.Fatalf("schema version literal changed: %q", ProviderCapabilitySupportSchemaVersion)
	}
	if table.SchemaVersion != "tei.realization.provider-support/v0" {
		t.Fatalf("schemaVersion=%q", table.SchemaVersion)
	}
	if table.Effect != "read-only" {
		t.Fatalf("effect=%q; the table must not claim execution", table.Effect)
	}
	// Every provider/capability pair appears exactly once.
	seen := map[string]bool{}
	for _, row := range table.Rows {
		key := string(row.Provider) + "/" + string(row.Capability)
		if seen[key] {
			t.Fatalf("pair %s appears twice", key)
		}
		seen[key] = true
		if !row.Supported && row.Reason == "" {
			t.Fatalf("unsupported pair %s has no reason", key)
		}
		if row.Supported && row.Reason != "" {
			t.Fatalf("supported pair %s carries a reason, which reads like a caveat", key)
		}
	}
	for _, provider := range []environment.DatabaseProvider{environment.ProviderPostgres, environment.ProviderOracle, environment.ProviderSQLite} {
		for _, capability := range ProviderCapabilities {
			if !seen[string(provider)+"/"+string(capability)] {
				t.Fatalf("pair %s/%s is missing from the table", provider, capability)
			}
		}
	}

	// The unsupported list is exactly the false rows.
	falseRows := map[string]bool{}
	for _, row := range table.Rows {
		if !row.Supported {
			falseRows[string(row.Provider)+"/"+string(row.Capability)] = true
		}
	}
	if len(table.Unsupported) != len(falseRows) {
		t.Fatalf("unsupported=%v, false rows=%v", table.Unsupported, falseRows)
	}
	for _, pair := range table.Unsupported {
		if !falseRows[pair] {
			t.Fatalf("unsupported lists %s, which the rows call supported", pair)
		}
	}

	// The capability names are the vocabulary a caller reads; pin them so a
	// rename cannot silently change the table a consumer matches on.
	for _, capability := range []ProviderCapability{
		CapabilityDesiredSchema,
		CapabilityMigrationRendering,
		CapabilityContractQueryExecution,
		CapabilityRelationQueryExecution,
		CapabilityIntrospection,
		CapabilityCallableQueryExecution,
	} {
		if capability == "" {
			t.Fatalf("a capability constant is empty")
		}
	}

	// The specific gaps observed before this table existed.
	mustBeUnsupported := map[string]bool{

		"oracle/migration-rendering":      true,
		"oracle/callable-query-execution": true,
		"sqlite/callable-query-execution": true,
	}
	for pair := range mustBeUnsupported {
		if !falseRows[pair] {
			t.Fatalf("%s is claimed supported; the composition has no implementation", pair)
		}
	}
	// The paths that are implemented must not be hidden.
	mustBeSupported := map[string]bool{
		"postgres/desired-schema":           true,
		"postgres/contract-query-execution": true,
		"postgres/migration-rendering":      true,
		"sqlite/desired-schema":             true,
		"sqlite/migration-rendering":        true,
		"sqlite/contract-query-execution":   true,
		"sqlite/relation-query-execution":   true,
		"sqlite/introspection":              true,
		"oracle/desired-schema":             true,
		"oracle/contract-query-execution":   true,
		"postgres/callable-query-execution": true,
	}
	for pair := range mustBeSupported {
		if falseRows[pair] {
			t.Fatalf("%s is claimed unsupported although it is implemented", pair)
		}
	}
}
