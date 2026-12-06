package validation

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// A Relation Storage component is a real column of the table that holds the
// parent key of the relation. An index key may name it, and the realization
// resolves it through ConstraintColumnsByAttribute.
//
// Measured at 973c8757af: the reference Workspace's detail read filters the child
// table by exactly that column (`where order_id = ...`). With 276,005 rows the
// read scanned the whole table because the column could not be indexed: every
// header-detail read cost 125 ms of SQL where an index made it 1.6 ms, and the
// author could not express the index.
func TestValidatePersistenceIndexAcceptsARelationStorageSupportColumn(t *testing.T) {
	world := persistenceIndexWorld()
	world.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "order_lines_order_idx",
		Attributes: []core.CanonicalID{"sales.order.order_id"},
	}}
	for _, diagnostic := range Validate(world) {
		if diagnostic.Code == "PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE" {
			t.Fatalf("a Relation Storage support column was refused as an index key: %s", diagnostic.Message)
		}
	}
}

// The acceptance must stay narrow: an attribute this Mapping does not map, and
// not own as a support column, is still refused.
func TestValidatePersistenceIndexStillRefusesAnUnmappedAttribute(t *testing.T) {
	world := persistenceIndexWorld()
	world.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "order_lines_unknown_idx",
		Attributes: []core.CanonicalID{"sales.order.unknown"},
	}}
	found := false
	for _, diagnostic := range Validate(world) {
		if diagnostic.Code == "PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE" {
			found = true
		}
	}
	if !found {
		t.Fatal("an index over an attribute the Mapping does not map was accepted")
	}
}

// persistenceIndexWorld is the persistence fixture with the database it
// targets declared, so the persistence checks run instead of stopping at
// UNKNOWN_PERSISTENCE_DATABASE.
func persistenceIndexWorld() ir.World {
	world := persistenceRelationStorageWorld()
	world.Databases = []database.Database{{
		ID:           "sales_core",
		Kind:         "relational",
		Ownership:    database.OwnershipManagedHere,
		SemanticUses: []core.CanonicalID{"sales"},
	}}
	return world
}
