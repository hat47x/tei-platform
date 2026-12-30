package workspace

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/realization"
)

// An optional input belongs to one Database, Contract and Query; a namesake
// elsewhere stays required.
func TestOptionalQueryInputIsInheritedOnlyByItsOwnRealization(t *testing.T) {
	signature := func(db, contract core.CanonicalID, query string, optional bool) database.Database {
		return database.Database{ID: db, Contracts: []database.Contract{{ID: contract, Queries: []database.QueryContract{{
			Name: query, Inputs: []database.QueryInput{{Name: "to", Type: "std.date", Nullable: optional}},
		}}}}}
	}
	mapped := func(db, contract core.CanonicalID, query core.LocalName) realization.ContractQuerySQLRealization {
		return realization.ContractQuerySQLRealization{
			Target: realization.ContractQueryTarget{Database: db, Contract: contract, Query: query},
			Inputs: []realization.ContractQueryInputParameterMapping{{Input: "to", Parameter: "to"}},
		}
	}
	world := ir.World{
		Databases: []database.Database{
			signature("a", "a.order", "find", true),
			signature("b", "a.order", "find", false),
			signature("a", "a.other", "find", false),
			signature("a", "a.order2", "find2", false),
		},
		ContractQuerySQLRealizations: []realization.ContractQuerySQLRealization{
			mapped("a", "a.order", "find"), mapped("b", "a.order", "find"),
			mapped("a", "a.other", "find"), mapped("a", "a.order2", "find2"),
		},
	}
	inheritOptionalQueryInputs(&world)
	for i, r := range world.ContractQuerySQLRealizations {
		if r.Inputs[0].Nullable != (i == 0) {
			t.Fatalf("%s: nullable = %t", r.Identity(), r.Inputs[0].Nullable)
		}
	}
}
