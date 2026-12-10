package realization

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	mysql "tei/internal/database/providers/mysql"
	"tei/internal/database/providers/oracle"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// PolicyFor assembles one built-in offline realization policy. Provider
// selection belongs to composition, not to Persistence Mapping semantics.
func PolicyFor(provider environment.DatabaseProvider) (persistence.PhysicalRealizationPolicy, error) {
	switch provider {
	case environment.ProviderPostgres:
		return postgres.RealizationPolicy{}, nil
	case environment.ProviderOracle:
		return oracle.RealizationPolicy{}, nil
	case environment.ProviderSQLite:
		return sqlite.RealizationPolicy{}, nil
	case environment.ProviderMySQL:
		return mysql.RealizationPolicy{}, nil
	default:
		return nil, fmt.Errorf("physical realization policy is not implemented for provider %q", provider)
	}
}

// RealizeDesired is the composition-level convenience entry point used by
// callers that start from a provider ID rather than an already assembled
// PhysicalRealizationPolicy.
func RealizeDesired(mappings []persistence.Mapping, databaseID string, provider environment.DatabaseProvider) (physical.SchemaSnapshot, error) {
	policy, err := PolicyFor(provider)
	if err != nil {
		return physical.SchemaSnapshot{}, err
	}
	return persistence.RealizeDesired(mappings, databaseID, policy)
}

// RealizeDesiredWithUnresolved is RealizeDesired that reports tables whose
// generated constraint names collide instead of failing the whole database.
func RealizeDesiredWithUnresolved(mappings []persistence.Mapping, databaseID string, provider environment.DatabaseProvider) (physical.SchemaSnapshot, []persistence.UnresolvedTable, error) {
	policy, err := PolicyFor(provider)
	if err != nil {
		return physical.SchemaSnapshot{}, nil, err
	}
	return persistence.RealizeDesiredWithUnresolved(mappings, databaseID, policy)
}

// WithSemanticVarcharWidths fills each varchar column's physical width from the
// declared maximum length of the semantic attribute it maps, when the mapping
// does not already state one.
//
// The two layers are separate on purpose: the attribute carries what the meaning
// allows, the column carries what the database creates. This function is the one
// place that reads the first into the second. It never overwrites a width the
// mapping declares itself — a Persistence Mapping is the database-owned
// decision, and a derivation that silently replaced it would make the mapping's
// own statement unreadable.
//
// A mapping whose attribute has no declared length keeps no width. The absence
// means the Source stated nothing, not that it stated "unbounded": a reader must
// not turn one into the other.
func WithSemanticVarcharWidths(mappings []persistence.Mapping, attributes map[core.CanonicalID]semantic.Attribute) []persistence.Mapping {
	if len(mappings) == 0 || len(attributes) == 0 {
		return mappings
	}
	out := make([]persistence.Mapping, len(mappings))
	for i, mapping := range mappings {
		columns := make([]persistence.ColumnMapping, len(mapping.Columns))
		copy(columns, mapping.Columns)
		for j := range columns {
			column := &columns[j]
			if column.Storage != persistence.StorageVarchar || column.MaxLength != nil {
				continue
			}
			attribute, declared := attributes[column.Attribute]
			if !declared || attribute.MaxLength == nil {
				continue
			}
			width := *attribute.MaxLength
			column.MaxLength = &width
		}
		mapping.Columns = columns
		out[i] = mapping
	}
	return out
}

// SemanticAttributeIndex collects every declared attribute by canonical ID, so a
// mapping can find the meaning a column realizes without walking the World.
func SemanticAttributeIndex(w ir.World) map[core.CanonicalID]semantic.Attribute {
	out := map[core.CanonicalID]semantic.Attribute{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				out[attribute.ID] = attribute
			}
		}
	}
	return out
}
