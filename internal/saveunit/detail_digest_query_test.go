package saveunit

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// The rows of a parent are found by the column that stores the relation, which
// need not be a mapped attribute of the row (validation refuses mapping both).
func TestTheDetailDigestIsScopedByTheRelationStorage(t *testing.T) {
	mapping := persistence.Mapping{
		Table:      "public.line",
		Columns:    []persistence.ColumnMapping{{Attribute: "desk.line.id", Column: "line_id", Storage: persistence.StorageInt64}, {Attribute: "desk.line.item", Column: "item", Storage: persistence.StorageVarchar}},
		PrimaryKey: []core.CanonicalID{"desk.line.id"},
		RelationStorage: []persistence.RelationStorageMapping{
			{Relation: "desk.other.lines", Components: []persistence.RelationStorageComponentMapping{{SourceAttribute: "desk.other.id", Column: "other_id"}}},
			{Relation: "desk.request.lines", Components: []persistence.RelationStorageComponentMapping{{SourceAttribute: "desk.request.id", Column: "request_id"}}},
		},
	}
	query, err := DetailDigestQueryFor(nil, DetailSetRef{Parent: "desk.request", Relation: "desk.request.lines", Target: "desk.line"}, mapping)
	if err != nil {
		t.Fatal(err)
	}
	// A char(n) column is declared varchar; the text drops only its padding.
	if !strings.HasPrefix(query.SQL, "SELECT t.line_id, t.item::text FROM ") || !strings.Contains(query.SQL, " WHERE t.request_id = $1 ORDER BY t.line_id") || len(query.ParentKeys) != 1 || query.ParentKeys[0] != "desk.request.id" {
		t.Fatalf("query %+v", query)
	}
}
