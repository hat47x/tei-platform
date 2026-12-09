package artifact

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/semantic"
)

// TableDefinitionSnapshot renders one persistence mapping as a physical schema
// snapshot. It bridges the readable table definition and the existing schema
// diff engine, so both read the same source instead of keeping two lists.
//
// The physical type of every column comes from the persistence policy — the
// one rule that turns a declaration into a type — so the snapshot and the
// desired schema a provider realizes carry the same types. The neutral storage
// word is not a type and is never emitted here; a storage the policy does not
// know is an error rather than a column a database cannot create.
//
// Indexes carry their column names and uniqueness. Key expressions, collations
// and predicates are not compared yet: the persistence mapping does not declare
// them, so they are left empty instead of being guessed.
func TableDefinitionSnapshot(mapping persistence.Mapping, element semantic.Data, policy persistence.PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	return TableDefinitionSnapshotWith(mapping, element, nil, policy)
}

// TableDefinitionSnapshotWith also resolves the referenced mappings, so foreign
// keys carry the table and columns they point at. A nil resolver leaves them to
// the declared identifiers.
func TableDefinitionSnapshotWith(mapping persistence.Mapping, element semantic.Data, resolve func(core.CanonicalID) (persistence.Mapping, bool), policy persistence.PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	_ = element
	if policy == nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("the physical realization policy is nil; a physical type is decided by a provider's policy, not by this snapshot")
	}
	table := physical.Table{
		Name: mapping.Table,
		Kind: physical.TableKindTable,
	}
	if schema, name, ok := strings.Cut(mapping.Table, "."); ok {
		table.Schema, table.Name = schema, name
	}
	for _, key := range mapping.PrimaryKey {
		table.PrimaryKey = append(table.PrimaryKey, string(key))
	}
	for _, column := range mapping.Columns {
		physicalType, err := persistence.ColumnPhysicalType(policy, column)
		if err != nil {
			return physical.SchemaSnapshot{}, fmt.Errorf("table %s column %s: %w", mapping.Table, column.Column, err)
		}
		table.Columns = append(table.Columns, physical.Column{
			Name:         column.Column,
			PhysicalType: physicalType,
			Nullable:     column.Nullability == persistence.Optional,
			Ordinal:      len(table.Columns) + 1,
		})
	}
	columnOf := persistence.ConstraintColumnsByAttribute(mapping)
	for _, index := range mapping.Indexes {
		entry := physical.Index{Name: index.Name, Unique: index.Unique}
		for _, attribute := range index.Attributes {
			name, ok := columnOf[attribute]
			if !ok {
				name = string(attribute)
			}
			entry.Keys = append(entry.Keys, physical.IndexKey{Column: name, Order: physical.IndexOrderAsc})
		}
		table.Indexes = append(table.Indexes, entry)
	}
	for _, unique := range mapping.UniqueConstraints {
		entry := physical.UniqueConstraint{Name: unique.Name}
		for _, attribute := range unique.Attributes {
			if column, ok := columnOf[attribute]; ok {
				entry.Columns = append(entry.Columns, column)
			} else {
				entry.Columns = append(entry.Columns, string(attribute))
			}
		}
		table.UniqueConstraints = append(table.UniqueConstraints, entry)
	}

	foreignKeys := append([]persistence.ForeignKeyMapping(nil), mapping.ForeignKeys...)
	sort.Slice(foreignKeys, func(i, j int) bool { return foreignKeys[i].Name < foreignKeys[j].Name })
	for _, foreignKey := range foreignKeys {
		entry := physical.ForeignKey{Name: foreignKey.Name}
		for _, attribute := range foreignKey.Attributes {
			if column, ok := columnOf[attribute]; ok {
				entry.Columns = append(entry.Columns, column)
			} else {
				entry.Columns = append(entry.Columns, string(attribute))
			}
		}
		referenced, ok := persistence.Mapping{}, false
		if resolve != nil {
			referenced, ok = resolve(foreignKey.ReferencedMapping)
		}
		tableName := string(foreignKey.ReferencedMapping)
		if ok {
			tableName = referenced.Table
		}
		if schema, name, cut := strings.Cut(tableName, "."); cut {
			entry.ReferencedSchema, entry.ReferencedTable = schema, name
		} else {
			entry.ReferencedTable = tableName
		}
		for _, attribute := range foreignKey.ReferencedAttributes {
			if ok {
				for _, column := range referenced.Columns {
					if column.Attribute == attribute {
						entry.ReferencedColumns = append(entry.ReferencedColumns, column.Column)
					}
				}
			} else {
				entry.ReferencedColumns = append(entry.ReferencedColumns, string(attribute))
			}
		}
		table.ForeignKeys = append(table.ForeignKeys, entry)
	}

	return physical.SchemaSnapshot{
		Database: mapping.Database,
		Tables:   []physical.Table{table},
	}, nil
}

// CompareTableDefinition compares the schema the table definition implies
// against a target snapshot (a desired schema or an observed one). No changes
// means the artifact and the schema agree; the diff is returned, never silently
// repaired.
func CompareTableDefinition(mapping persistence.Mapping, element semantic.Data, target physical.SchemaSnapshot, policy persistence.PhysicalRealizationPolicy) (schemadiff.Diff, error) {
	return CompareTableDefinitionWith(mapping, element, target, nil, policy)
}

// CompareTableDefinitionWith resolves referenced mappings, so foreign keys are
// compared by the table and columns they point at.
func CompareTableDefinitionWith(mapping persistence.Mapping, element semantic.Data, target physical.SchemaSnapshot, resolve func(core.CanonicalID) (persistence.Mapping, bool), policy persistence.PhysicalRealizationPolicy) (schemadiff.Diff, error) {
	implied, err := TableDefinitionSnapshotWith(mapping, element, resolve, policy)
	if err != nil {
		return schemadiff.Diff{}, fmt.Errorf("compare table definition with the target schema: %w", err)
	}
	diff, err := schemadiff.Compare(implied.Normalize(), target.Normalize())
	if err != nil {
		return schemadiff.Diff{}, fmt.Errorf("compare table definition with the target schema: %w", err)
	}
	return diff, nil
}
