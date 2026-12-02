package persistence

import (
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// IndexDefaults are provider-owned effective defaults used while projecting a
// Persistence Mapping into a Desired Physical Schema.
type IndexDefaults struct {
	Method              string
	UniqueNullTreatment physical.UniqueNullTreatment
}

// PhysicalRealizationPolicy is the offline provider policy required by Desired
// realization. It deliberately excludes connected runtime operations such as
// introspection and does not require context.Context or DatabaseInstance.
type PhysicalRealizationPolicy interface {
	Provider() environment.DatabaseProvider
	PhysicalType(StorageType) (string, error)
	IndexDefaults() IndexDefaults
	NormalizeIndexKey(physical.IndexKey, string) physical.IndexKey
	// DecimalType reports the physical type of a decimal column that declares
	// a width. A provider whose type cannot carry one must return an error
	// rather than quietly dropping the width. Providers that never see a width
	// still implement PhysicalType for the bare case.
	DecimalType(precision, scale int) (string, error)
	// VarcharType reports the physical type of a varchar column that declares
	// a maximum length. It mirrors DecimalType: a provider that cannot carry a
	// width returns an error instead of dropping it, so a declared constraint
	// never disappears silently on the way to the database.
	VarcharType(maxLength int) (string, error)
}

// TableNameDefaultingPolicy is an optional part of PhysicalRealizationPolicy for
// a provider that gives an unqualified table name a default schema.
//
// Every provider's catalog reports fully qualified tables: PostgreSQL reports
// `public.orders` because the table lives in a schema, and SQLite reports
// `main.orders` because every table lives in one of its attached schemas. A
// mapping may still write the table name unqualified, and the reference
// Workspace does exactly that for the declarative CRUD path. Without this hook
// the Desired snapshot said `order_lines` and the observed snapshot said
// `main.order_lines`, so a schema that had just been created from the mapping
// compared as both dropped and re-created on every run.
//
// A provider without this method keeps the name verbatim, which is what
// PostgreSQL and Oracle already do: their mappings are schema-qualified.
type TableNameDefaultingPolicy interface {
	// DefaultTableName returns the table name as a Desired schema should spell
	// it. It receives the name the mapping declared.
	DefaultTableName(string) string
}
