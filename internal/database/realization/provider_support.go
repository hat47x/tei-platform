package realization

import (
	"fmt"
	"sort"

	"tei/internal/environment"
)

// ProviderCapabilitySupportSchemaVersion identifies the read-only table that says
// which database-provider capabilities TEI actually implements. It exists so a
// consumer can see "unsupported" as an answer instead of discovering it by a
// failed command.
const ProviderCapabilitySupportSchemaVersion = "tei.realization.provider-support/v0"

// ProviderCapability names one provider-facing capability TEI composes.
type ProviderCapability string

const (
	// CapabilityDesiredSchema renders the physical schema from persistence
	// mappings. `tei desired-schema -provider <p> -format sql` needs it.
	CapabilityDesiredSchema ProviderCapability = "desired-schema"
	// CapabilityMigrationRendering renders migration statements from a schema
	// diff. `tei plan-migration` needs it.
	CapabilityMigrationRendering ProviderCapability = "migration-rendering"
	// CapabilityContractQueryExecution runs a Database Contract Query through a
	// SQL realization. `tei view -environment` needs it for PostgreSQL.
	CapabilityContractQueryExecution ProviderCapability = "contract-query-execution"
	// CapabilityRelationQueryExecution runs a relation read. The SQLite executor
	// implements this one and not the Contract Query path.
	CapabilityRelationQueryExecution ProviderCapability = "relation-query-execution"
	// CapabilityIntrospection reads the physical catalog. `tei db-introspect`
	// uses it.
	CapabilityIntrospection ProviderCapability = "introspection"
	// CapabilityCallableQueryExecution calls an existing database function for a
	// Database Contract Query through the callable executor composition
	// (`tei db-call`, and `tei view -environment` when the binding selects
	// `form database-function`). The stored-procedure form is declared but not
	// executed, so it is not covered by this capability.
	CapabilityCallableQueryExecution ProviderCapability = "callable-query-execution"
)

// ProviderCapabilities lists every capability once, in report order.
var ProviderCapabilities = []ProviderCapability{
	CapabilityDesiredSchema,
	CapabilityMigrationRendering,
	CapabilityContractQueryExecution,
	CapabilityRelationQueryExecution,
	CapabilityIntrospection,
	CapabilityCallableQueryExecution,
}

// ProviderCapabilitySupport is one provider's answer for one capability.
type ProviderCapabilitySupport struct {
	Provider   environment.DatabaseProvider `json:"provider"`
	Capability ProviderCapability           `json:"capability"`
	Supported  bool                         `json:"supported"`
	// Reason is filled only when Supported is false. A supported capability does
	// not carry a reason, so a reader cannot mistake "no reason" for "no support".
	Reason string `json:"reason,omitempty"`
}

// ProviderCapabilityTable is the whole table. It is derived from what this
// binary actually composes, not from what a provider could in principle do.
type ProviderCapabilityTable struct {
	SchemaVersion string                      `json:"schemaVersion"`
	Effect        string                      `json:"effect"`
	Rows          []ProviderCapabilitySupport `json:"rows"`
	// Unsupported lists the (provider, capability) pairs a caller must not
	// attempt today. It repeats the false rows so a reader sees the gaps without
	// scanning the whole table.
	Unsupported     []string `json:"unsupported"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// ProviderCapabilitiesOf reports the table for the providers TEI knows.
//
// The postgres and oracle rows are what the composition actually wires: a
// desired-schema policy and a migration renderer exist for both; the Contract
// Query SQL executor exists for postgres and for sqlite (the SQLite one runs
// relation queries through the same executor shape).
//
// The sqlite rows are the narrow, measured answer. SQLite has an offline
// physical realization policy: it maps every storage type to a declared type
// whose affinity stores the value without losing it, refuses a declared decimal
// width and a declared varchar length because SQLite has neither type to carry
// one, and resolves the namespace a mapping names onto the one namespace SQLite
// holds. Its migration renderer emits the statements SQLite implements and
// refuses the rest by name, so `tei plan-migration -provider sqlite` produces a
// plan whose statements run, and a change SQLite cannot perform incrementally
// is refused instead of being approximated. Its Contract Query executor binds
// the realization's named parameters and runs the native SQL, so a Database
// Contract Query answers from a real SQLite database.
func ProviderCapabilitiesOf() ProviderCapabilityTable {
	rows := []ProviderCapabilitySupport{
		{Provider: environment.ProviderPostgres, Capability: CapabilityDesiredSchema, Supported: true},
		{Provider: environment.ProviderPostgres, Capability: CapabilityMigrationRendering, Supported: true},
		{Provider: environment.ProviderPostgres, Capability: CapabilityContractQueryExecution, Supported: true},
		{Provider: environment.ProviderPostgres, Capability: CapabilityRelationQueryExecution, Supported: true},
		{Provider: environment.ProviderPostgres, Capability: CapabilityIntrospection, Supported: true},
		{Provider: environment.ProviderPostgres, Capability: CapabilityCallableQueryExecution, Supported: true},

		{Provider: environment.ProviderOracle, Capability: CapabilityDesiredSchema, Supported: true},
		{Provider: environment.ProviderOracle, Capability: CapabilityMigrationRendering, Supported: false,
			Reason: "the migration renderer switches on the provider and has no oracle branch"},
		{Provider: environment.ProviderOracle, Capability: CapabilityContractQueryExecution, Supported: true},
		{Provider: environment.ProviderOracle, Capability: CapabilityRelationQueryExecution, Supported: false,
			Reason: "no oracle relation-query executor is composed"},
		{Provider: environment.ProviderOracle, Capability: CapabilityIntrospection, Supported: false,
			Reason: "tei db-introspect implements postgres and sqlite only"},
		{Provider: environment.ProviderOracle, Capability: CapabilityCallableQueryExecution, Supported: false,
			Reason: "the callable executor composes the postgres database-function form only"},

		{Provider: environment.ProviderMySQL, Capability: CapabilityDesiredSchema, Supported: true},
		{Provider: environment.ProviderMySQL, Capability: CapabilityMigrationRendering, Supported: true},
		{Provider: environment.ProviderMySQL, Capability: CapabilityContractQueryExecution, Supported: false,
			Reason: "no mysql contract-query runner is composed"},
		{Provider: environment.ProviderMySQL, Capability: CapabilityRelationQueryExecution, Supported: false,
			Reason: "no mysql relation-query executor is composed"},
		{Provider: environment.ProviderMySQL, Capability: CapabilityIntrospection, Supported: true},

		{Provider: environment.ProviderSQLite, Capability: CapabilityDesiredSchema, Supported: true},
		{Provider: environment.ProviderSQLite, Capability: CapabilityMigrationRendering, Supported: true},
		{Provider: environment.ProviderSQLite, Capability: CapabilityContractQueryExecution, Supported: true},
		{Provider: environment.ProviderSQLite, Capability: CapabilityRelationQueryExecution, Supported: true},
		{Provider: environment.ProviderSQLite, Capability: CapabilityIntrospection, Supported: true},
		{Provider: environment.ProviderSQLite, Capability: CapabilityCallableQueryExecution, Supported: false,
			Reason: "the callable executor composes the postgres database-function form only"},
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Provider != rows[j].Provider {
			return rows[i].Provider < rows[j].Provider
		}
		return rows[i].Capability < rows[j].Capability
	})
	var unsupported []string
	for _, row := range rows {
		if row.Supported {
			continue
		}
		unsupported = append(unsupported, fmt.Sprintf("%s/%s", row.Provider, row.Capability))
	}
	sort.Strings(unsupported)
	return ProviderCapabilityTable{
		SchemaVersion: ProviderCapabilitySupportSchemaVersion,
		Effect:        "read-only",
		Rows:          rows,
		Unsupported:   unsupported,
		AuthorityLimits: []string{
			"the-table-reports-what-this-binary-composes-not-what-a-provider-could-do",
			"a-supported-row-is-not-evidence-that-a-specific-database-was-observed",
			"an-unsupported-row-is-an-answer-a-caller-must-not-retry-as-if-it-were-a-fault",
		},
	}
}
