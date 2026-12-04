package adoption_test

import (
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// Helpers for the owner-handoff tests. They build the smallest World and schema
// that produce one particular next step, so each step in the vocabulary is
// reachable from a test without copying a large fixture.

func emptyWorld() ir.World {
	return ir.World{}
}

// schemaWithSingleTable builds one observed table with the given columns and an
// integer primary key on the first column.
func schemaWithSingleTable(name string, columns ...string) physical.SchemaSnapshot {
	table := physical.Table{
		Schema: "public", Name: name, Kind: physical.TableKindTable,
	}
	for i, columnName := range columns {
		table.Columns = append(table.Columns, physical.Column{
			Name: columnName, PhysicalType: "int8", Ordinal: i + 1, Nullable: false,
		})
	}
	if len(columns) > 0 {
		table.PrimaryKey = []string{columns[0]}
	}
	return physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{table}}
}

// worldWithDataWithoutKey accepts one Data and gives it no candidate key, which
// is what makes a mapped table still ask for author-candidate-key.
func worldWithDataWithoutKey(dataID core.CanonicalID) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "sales",
			Data: []semantic.Data{{ID: dataID, Symbol: "Payments"}},
		}},
	}
}

// worldMappedWithoutKey accepts one Data with a complete mapping but no
// candidate key, which is the state that asks for author-candidate-key.
func worldMappedWithoutKey(dataID core.CanonicalID, table string, column string) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "sales",
			Data: []semantic.Data{{ID: dataID, Symbol: "AuditLog"}},
		}},
		Persistence: []persistence.Mapping{{
			ID: dataID + "_mapping", Database: "sales_core", SemanticData: dataID,
			Table: table,
			Columns: []persistence.ColumnMapping{{
				Attribute: dataID + "_attr", Column: column,
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		}},
	}
}

// worldWithMappedData accepts one Data, gives it a candidate key, and maps it to
// a table declaring only the first column. When the observation has a second
// column, that difference is drift.
func worldWithMappedData(dataID core.CanonicalID, table string, firstColumn string) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: dataID, Symbol: "Orders",
				CandidateKeys: []semantic.CandidateKey{{ID: dataID + "_key"}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID: dataID + "_mapping", Database: "sales_core", SemanticData: dataID,
			Table: table,
			Columns: []persistence.ColumnMapping{{
				Attribute: dataID + "_attr", Column: firstColumn,
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		}},
	}
}
