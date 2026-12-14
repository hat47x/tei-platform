// Persistence mapping: which table and columns a Data element's rows live in.
//
// The model states the mapping or it does not. This derivation never guesses: an element
// without a declared Table is reported as unmapped and its rows are not readable, and a
// column that falls back to the attribute's identity says so, so a consumer knows which
// names the model stated and which it did not.
package threeelement

import (
	"fmt"
	"sort"
	"strings"
)

// Persistence mapping schema version, distinct from the model's own version.
const persistenceMappingSchemaVersion = "tei.three-element.persistence-mapping/v0"

// Column sources: a column name comes either from the model's explicit declaration or
// from the attribute's identity.
const (
	// ColumnSourceDeclared: the attribute states the column.
	ColumnSourceDeclared = "declared"
	// ColumnSourceIdentity: the attribute omits Column, so its identity is the column
	// name.
	ColumnSourceIdentity = "attribute-identity"
)

// PersistenceColumn is one declared attribute's column.
type PersistenceColumn struct {
	Attribute string `json:"attribute"`
	Column    string `json:"column"`
	// Source is one of ColumnSources(): declared or attribute-identity.
	Source string `json:"source"`
	// Key is true when the attribute is part of the declared key.
	Key bool `json:"key,omitempty"`
}

// RelationStorageDeclaration is one relation's declared storage.
type RelationStorageDeclaration struct {
	DataID     string                  `json:"dataId"`
	RelationID string                  `json:"relationId"`
	Table      string                  `json:"table"`
	Columns    []RelationStorageColumn `json:"columns"`
}

// PersistenceTable is one Data element's mapping.
type PersistenceTable struct {
	DataID  string              `json:"dataId"`
	Table   string              `json:"table"`
	Columns []PersistenceColumn `json:"columns"`
	// KeyColumns are the columns that make up the declared key, in declared order.
	KeyColumns []string `json:"keyColumns,omitempty"`
}

// PersistenceMapping is the whole model's mapping, plus what it does not cover.
type PersistenceMapping struct {
	SchemaVersion    string             `json:"schemaVersion"`
	ModelID          string             `json:"modelId"`
	ModelFingerprint string             `json:"modelFingerprint"`
	Tables           []PersistenceTable `json:"tables"`
	// UnmappedData names the Data elements that declare no Table. A reader must not
	// read them: the model states nothing about where their rows live.
	UnmappedData []string `json:"unmappedData,omitempty"`
	// RelationStorages are the relations whose rows the model declares a table for, with
	// the columns that hold their source attributes. A relation with no declared storage
	// is named in UnmappedRelations instead.
	RelationStorages []RelationStorageDeclaration `json:"relationStorages,omitempty"`
	// UnmappedRelations names the declared relations with no storage. A reader must not
	// read a relation whose table nothing states.
	UnmappedRelations []string `json:"unmappedRelations,omitempty"`
	// Mapped is true when at least one Data element declares a Table.
	Mapped          bool     `json:"mapped"`
	NotCovered      []string `json:"notCovered"`
	EmptyMeans      string   `json:"emptyMeans,omitempty"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// Persistence column sources, as a closed set.
var persistenceColumnSourceList = []string{ColumnSourceDeclared, ColumnSourceIdentity}

// PersistenceColumnSources returns the closed set of column sources.
func PersistenceColumnSources() []string {
	return append([]string(nil), persistenceColumnSourceList...)
}

// What the mapping derivation does not establish. Values, not prose.
const (
	// PersistenceNotCoveredRowsRead: this derives names; it reads no database.
	PersistenceNotCoveredRowsRead = "nowhere-does-this-read-a-database"
	// PersistenceNotCoveredValueMeaning: the mapping says where, not what it means.
	PersistenceNotCoveredValueMeaning = "the-columns-hold-what-the-schema-holds-not-what-the-business-means"
	// PersistenceNotCoveredJoinSemantics: this projection DERIVES a relation's storage but
	// reads no database, so whether the pairs a relation records exist is judged elsewhere
	// (check-rows with a row source), not here.
	PersistenceNotCoveredJoinSemantics = "relation-storage-is-derived-here-and-its-rows-are-read-only-with-a-row-source"
)

// PersistenceNotCoveredValues returns the closed list of what this derivation does not do.
func PersistenceNotCoveredValues() []string {
	return []string{
		PersistenceNotCoveredRowsRead,
		PersistenceNotCoveredValueMeaning,
		PersistenceNotCoveredJoinSemantics,
	}
}

// DerivePersistenceMapping reports the table and columns the model declares for each
// Data element, and names the elements it declares none for.
//
// Nothing is inferred: an element with no Table is listed in UnmappedData and contributes
// no PersistenceTable, because a table name taken from the identity would be this function
// inventing a declaration the model never made.
func DerivePersistenceMapping(model ThreeElementModel) PersistenceMapping {
	out := PersistenceMapping{
		SchemaVersion:    persistenceMappingSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: ModelFingerprint(model),
		Tables:           []PersistenceTable{},
		NotCovered:       PersistenceNotCoveredValues(),
		AuthorityLimits: []string{
			"the-mapping-is-what-the-model-declares-not-what-the-database-contains",
			"an-unmapped-element-is-not-a-defect-the-model-simply-states-no-table",
		},
	}

	// Stable order: by Data identity.
	data, _, _ := model.Index()
	ids := make([]string, 0, len(data))
	for id := range data {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		element := data[id]
		if strings.TrimSpace(element.Table) == "" {
			out.UnmappedData = append(out.UnmappedData, id)
			continue
		}
		out.Mapped = true
		table := PersistenceTable{
			DataID:  id,
			Table:   element.Table,
			Columns: []PersistenceColumn{},
		}
		for _, attribute := range element.Attributes {
			column := attribute.Column
			source := ColumnSourceDeclared
			if strings.TrimSpace(column) == "" {
				column = attribute.ID
				source = ColumnSourceIdentity
			}
			table.Columns = append(table.Columns, PersistenceColumn{
				Attribute: attribute.ID,
				Column:    column,
				Source:    source,
				Key:       attribute.Key,
			})
			if attribute.Key {
				table.KeyColumns = append(table.KeyColumns, column)
			}
		}
		out.Tables = append(out.Tables, table)
	}

	// A relation's storage is derived from the model, so a relation whose table the model
	// declares is reported here and one whose table it does not is named as unmapped. The
	// rows a relation records are still not read; the limit says so.
	for _, element := range model.DataElements {
		for _, relation := range element.Relations {
			if strings.TrimSpace(relation.StorageTable) == "" {
				out.UnmappedRelations = append(out.UnmappedRelations, relation.ID)
				continue
			}
			out.RelationStorages = append(out.RelationStorages, RelationStorageDeclaration{
				DataID:     element.ID,
				RelationID: relation.ID,
				Table:      relation.StorageTable,
				Columns:    relation.StorageColumns,
			})
		}
	}
	// Deterministic order: by Data element then relation.
	sort.Slice(out.RelationStorages, func(i, j int) bool {
		if out.RelationStorages[i].DataID != out.RelationStorages[j].DataID {
			return out.RelationStorages[i].DataID < out.RelationStorages[j].DataID
		}
		return out.RelationStorages[i].RelationID < out.RelationStorages[j].RelationID
	})
	sort.Strings(out.UnmappedRelations)

	if len(out.Tables) == 0 {
		out.EmptyMeans = fmt.Sprintf(
			"no Data element declares a Table, so this model states no persistence mapping; "+
				"%d element(s) are unmapped and a reader must refuse to read them", len(out.UnmappedData))
	}
	return out
}

// ValidatePersistenceMapping reports the structural problems in the declared mapping:
// two elements claiming one table, and two attributes claiming one column. Both make a
// read ambiguous, and neither is the model's business meaning, so they are stated as
// diagnostics rather than resolved by preferring one side.
func ValidatePersistenceMapping(model ThreeElementModel) []PersistenceProblem {
	tables := map[string][]string{}
	columns := map[string][]string{}
	for _, element := range model.DataElements {
		if strings.TrimSpace(element.Table) == "" {
			continue
		}
		tables[element.Table] = append(tables[element.Table], element.ID)
		for _, attribute := range element.Attributes {
			column := attribute.Column
			if strings.TrimSpace(column) == "" {
				column = attribute.ID
			}
			key := element.Table + "." + column
			columns[key] = append(columns[key], element.ID+"/"+attribute.ID)
		}
	}

	out := []PersistenceProblem{}
	for table, owners := range tables {
		if len(owners) > 1 {
			sort.Strings(owners)
			out = append(out, PersistenceProblem{
				Kind:    PersistenceProblemSharedTable,
				Subject: table,
				Owners:  owners,
			})
		}
	}
	for key, owners := range columns {
		if len(owners) > 1 {
			sort.Strings(owners)
			out = append(out, PersistenceProblem{
				Kind:    PersistenceProblemSharedColumn,
				Subject: key,
				Owners:  owners,
			})
		}
	}
	// Deterministic order.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Subject < out[j].Subject
	})
	return out
}

// Persistence problems, as a closed set.
const (
	// PersistenceProblemSharedTable: two Data elements claim one table.
	PersistenceProblemSharedTable = "two-data-elements-claim-one-table"
	// PersistenceProblemSharedColumn: two attributes of one table claim one column.
	PersistenceProblemSharedColumn = "two-attributes-claim-one-column"
)

// PersistenceProblem is one ambiguity in the declared mapping.
type PersistenceProblem struct {
	Kind    string   `json:"kind"`
	Subject string   `json:"subject"`
	Owners  []string `json:"owners"`
}

// PersistenceProblemKinds returns the closed set of problem kinds.
func PersistenceProblemKinds() []string {
	return []string{PersistenceProblemSharedTable, PersistenceProblemSharedColumn}
}

// DescribePersistenceProblem renders one problem as a line.
func DescribePersistenceProblem(problem PersistenceProblem) string {
	return fmt.Sprintf("%s: %s (claimed by %s)",
		problem.Kind, problem.Subject, strings.Join(problem.Owners, ", "))
}
