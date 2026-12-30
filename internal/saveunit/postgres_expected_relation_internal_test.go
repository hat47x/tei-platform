package saveunit

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

func TestAnExpectedRelationStorageAttributeResolvesWithoutGuessing(t *testing.T) {
	parent := core.CanonicalID("test.parent.parent_id")
	minimal := persistence.Mapping{
		ID: "test_core.child", Database: "test_core", SemanticData: "test.child", Table: "children",
		Columns: []persistence.ColumnMapping{{
			Attribute: "test.child.child_id", Column: "child_id",
			Storage: persistence.StorageInt64, Nullability: persistence.Required,
		}},
		RelationStorage: []persistence.RelationStorageMapping{{
			Relation: "test.parent.children",
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: parent, Column: "parent_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		}},
	}
	mapped, ok := columnForExpectedAttribute(minimal, parent)
	if !ok || mapped.Column != "parent_id" || mapped.Storage != persistence.StorageInt64 {
		t.Fatalf("resolved=%+v ok=%v, want the declared relation storage column parent_id", mapped, ok)
	}

	// A normal column and a relation storage column with the same source
	// attribute are not silently ordered by precedence.
	both := minimal
	both.Columns = append(append([]persistence.ColumnMapping(nil), minimal.Columns...), persistence.ColumnMapping{
		Attribute: parent, Column: "normal_parent_id",
		Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	if _, ok := columnForExpectedAttribute(both, parent); ok {
		t.Fatal("a normal column and a relation storage column for one attribute were resolved by precedence")
	}

	// Two relation storage components that name the same source attribute are
	// not chosen by position.
	duplicated := minimal
	duplicated.RelationStorage = append([]persistence.RelationStorageMapping(nil), minimal.RelationStorage...)
	storage := minimal.RelationStorage[0]
	storage.Components = append(append([]persistence.RelationStorageComponentMapping(nil), storage.Components...), storage.Components[0])
	duplicated.RelationStorage[0] = storage
	if _, ok := columnForExpectedAttribute(duplicated, parent); ok {
		t.Fatal("two relation storage components for one source attribute were resolved by position")
	}
}
