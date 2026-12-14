package artifact

import (
	"fmt"
	"strings"

	"tei/internal/core"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// TableDefinitionSnapshot renders one persistence mapping as a physical schema
// snapshot. It bridges the readable table definition and the existing schema
// diff engine, so both read the same source instead of keeping two lists.
//
// The snapshot is built by the same realization the desired schema uses
// (persistence.RealizeDesired): the physical type rule, the ordinal and
// nullability of each column, the primary key, the indexes, the unique
// constraints and the foreign keys all come from that one builder. This package
// therefore keeps no second assembly of a mapping into a table — a difference
// between two builders would be a difference the diff engine reports as schema
// drift on a database that matches its own declaration.
func TableDefinitionSnapshot(mapping persistence.Mapping, policy persistence.PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	return TableDefinitionSnapshotWith(mapping, nil, policy)
}

// TableDefinitionSnapshotWith also resolves the referenced mappings, so foreign
// keys carry the table and columns they point at. A nil resolver leaves them to
// the declared identifiers, which is what a caller that holds one mapping can
// say about a mapping it does not hold.
func TableDefinitionSnapshotWith(mapping persistence.Mapping, resolve func(core.CanonicalID) (persistence.Mapping, bool), policy persistence.PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	if policy == nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("the physical realization policy is nil; a physical type is decided by a provider's policy, not by this snapshot")
	}
	mappings := mappingsForTableDefinition(mapping, resolve)
	snapshot, err := persistence.RealizeDesired(mappings, string(mapping.Database), policy)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("table %s: %w", mapping.Table, err)
	}
	declaredSchema, declaredTable := splitQualifiedTable(mapping.Table)
	for i := range snapshot.Tables {
		table := snapshot.Tables[i]
		if table.Name != declaredTable {
			continue
		}
		// A provider resolves the namespace it holds; the declared schema
		// decides which of its resolved tables this mapping is. A mapping
		// written without a schema has no declared schema to compare against,
		// so the resolved one is taken.
		if declaredSchema != "" && table.Schema != declaredSchema {
			continue
		}
		return physical.SchemaSnapshot{Database: snapshot.Database, Tables: []physical.Table{table}}, nil
	}
	return physical.SchemaSnapshot{}, fmt.Errorf("the realization of table %s produced no matching table; the provider's namespace resolution decides where the table lands", mapping.Table)
}

// mappingsForTableDefinition is the mapping set one table's snapshot is
// realized from: the mapping itself and whatever the caller can supply for the
// mappings its foreign keys reference.
//
// A foreign key whose referenced mapping the caller cannot supply is replaced
// by a stand-in that states exactly what the declaration states: the referenced
// table is the referenced mapping's identifier and its columns are named by the
// attributes the foreign key names. The old builder made the same claim from the
// same declaration; writing it as a mapping keeps one realization instead of a
// second builder, and the stand-in is named so a reader of the code sees it is a
// declaration-derived placeholder rather than a mapping someone held.
func mappingsForTableDefinition(mapping persistence.Mapping, resolve func(core.CanonicalID) (persistence.Mapping, bool)) []persistence.Mapping {
	mappings := []persistence.Mapping{mapping}
	seen := map[core.CanonicalID]bool{mapping.ID: true}
	for _, foreignKey := range mapping.ForeignKeys {
		referencedID := foreignKey.ReferencedMapping
		if seen[referencedID] {
			continue
		}
		seen[referencedID] = true
		if resolve != nil {
			if referenced, ok := resolve(referencedID); ok {
				mappings = append(mappings, referenced)
				continue
			}
		}
		mappings = append(mappings, declaredStandInMapping(mapping.Database, foreignKey))
	}
	return mappings
}

// declaredStandInMapping states a foreign key's referenced mapping from the
// declaration alone: the identifier names the table, and each referenced
// attribute names its column.
func declaredStandInMapping(database core.CanonicalID, foreignKey persistence.ForeignKeyMapping) persistence.Mapping {
	standIn := persistence.Mapping{
		ID:       foreignKey.ReferencedMapping,
		Database: database,
		Table:    string(foreignKey.ReferencedMapping),
	}
	for _, attribute := range foreignKey.ReferencedAttributes {
		// The storage word is a placeholder: no column of this stand-in is
		// returned. Realization reads two things from the referenced mapping —
		// the table the reference names and the columns its attributes name —
		// so a stand-in that states exactly those is enough. Its type never
		// reaches a snapshot, because the snapshot returned here is the one
		// table the caller asked about.
		standIn.Columns = append(standIn.Columns, persistence.ColumnMapping{
			Attribute:   attribute,
			Column:      string(attribute),
			Storage:     persistence.StorageText,
			Nullability: persistence.Required,
		})
	}
	return standIn
}

// splitQualifiedTable reads a declared table name as schema and table. A name
// without a dot is a table of the provider's namespace.
func splitQualifiedTable(name string) (schema, table string) {
	if at := strings.LastIndex(name, "."); at >= 0 {
		return name[:at], name[at+1:]
	}
	return "", name
}

// CompareTableDefinition compares the schema the table definition implies
// against a target snapshot (a desired schema or an observed one). No changes
// means the artifact and the schema agree; the diff is returned, never silently
// repaired.
func CompareTableDefinition(mapping persistence.Mapping, target physical.SchemaSnapshot, policy persistence.PhysicalRealizationPolicy) (schemadiff.Diff, error) {
	return CompareTableDefinitionWith(mapping, target, nil, policy)
}

// CompareTableDefinitionWith resolves referenced mappings, so foreign keys are
// compared by the table and columns they point at.
func CompareTableDefinitionWith(mapping persistence.Mapping, target physical.SchemaSnapshot, resolve func(core.CanonicalID) (persistence.Mapping, bool), policy persistence.PhysicalRealizationPolicy) (schemadiff.Diff, error) {
	implied, err := TableDefinitionSnapshotWith(mapping, resolve, policy)
	if err != nil {
		return schemadiff.Diff{}, fmt.Errorf("compare table definition with the target schema: %w", err)
	}
	return schemadiff.Compare(implied.Normalize(), target.Normalize())
}
