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

// NamespaceResolutionPolicy is an optional part of PhysicalRealizationPolicy for
// a provider that stores a database's tables in one namespace and reports it
// under its own name.
//
// A persistence mapping names the table's namespace the way the provider that
// owns the database writes it. The reference Workspace writes `public.orders`
// because its database is PostgreSQL. SQLite has one namespace, `main`, and its
// catalog always reports `main.orders`; there `public` is a label for the
// default namespace, not a SQLite schema.
//
// A provider that implements this hook resolves the namespace itself, so the
// translation is provider-owned rather than a rule the persistence layer applies
// to names it does not understand. A provider that does not implement it keeps
// every declared namespace verbatim, which is what PostgreSQL and Oracle do:
// their mappings are schema-qualified and their catalogs report the same schema.
type NamespaceResolutionPolicy interface {
	// ResolveNamespace returns the namespace this provider stores one
	// database's tables in. It receives the distinct namespaces the database's
	// mappings declared, in the order they were first seen. An empty slice
	// means no mapping named a namespace at all.
	//
	// It returns an error when the declared namespaces ask for more namespaces
	// than the provider holds, because collapsing them would put tables in one
	// namespace that the mapping deliberately separated.
	ResolveNamespace(declared []string) (string, error)
}
