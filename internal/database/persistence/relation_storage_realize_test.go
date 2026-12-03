package persistence_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/providers/postgres"
)

func TestRealizeDesiredAddsRelationOwnedSupportColumnAfterSemanticColumns(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           "sales_core.order_line",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "public.order_lines",
		Columns: []persistence.ColumnMapping{
			{
				Attribute:   "sales.order_line.order_line_id",
				Column:      "order_line_id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
			{
				Attribute:   "sales.order_line.line_number",
				Column:      "line_number",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
		},
		RelationStorage: []persistence.RelationStorageMapping{
			{
				Relation: "sales.order.lines",
				Components: []persistence.RelationStorageComponentMapping{
					{
						SourceAttribute: "sales.order.order_id",
						Column:          "order_id",
						Storage:         persistence.StorageInt64,
						Nullability:     persistence.Required,
					},
				},
			},
		},
	}

	snapshot, err := persistence.RealizeDesired(
		[]persistence.Mapping{mapping},
		"sales_core",
		postgres.RealizationPolicy{},
	)
	if err != nil {
		t.Fatalf("Relation-ownedな物理support columnをDesired Schemaへ投影できません: %v", err)
	}
	if len(snapshot.Tables) != 1 {
		t.Fatalf("想定外のtable数です: %#v", snapshot.Tables)
	}
	columns := snapshot.Tables[0].Columns
	if len(columns) != 3 {
		t.Fatalf("Relation Storageの物理列が追加されていません: %#v", columns)
	}
	if columns[0].Name != "order_line_id" || columns[0].Ordinal != 1 {
		t.Fatalf("既存Semantic attribute列の順序が変わっています: %#v", columns)
	}
	if columns[1].Name != "line_number" || columns[1].Ordinal != 2 {
		t.Fatalf("既存Semantic attribute列の順序が変わっています: %#v", columns)
	}
	if columns[2].Name != "order_id" || columns[2].Ordinal != 3 {
		t.Fatalf("Relation-owned support columnのphysical identityまたは順序が変わっています: %#v", columns[2])
	}
	if columns[2].PhysicalType != "pg_catalog.int8" || columns[2].Nullable {
		t.Fatalf("Relation-owned support columnのstorage契約が反映されていません: %#v", columns[2])
	}
}

func TestRealizeDesiredDoesNotPromoteRelationStorageToSemanticPrimaryKey(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           "sales_core.order_line",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "public.order_lines",
		Columns: []persistence.ColumnMapping{
			{
				Attribute:   "sales.order_line.order_line_id",
				Column:      "order_line_id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
		},
		PrimaryKey: []core.CanonicalID{"sales.order_line.order_line_id"},
		RelationStorage: []persistence.RelationStorageMapping{
			{
				Relation: "sales.order.lines",
				Components: []persistence.RelationStorageComponentMapping{
					{
						SourceAttribute: "sales.order.order_id",
						Column:          "order_id",
						Storage:         persistence.StorageInt64,
						Nullability:     persistence.Required,
					},
				},
			},
		},
	}

	snapshot, err := persistence.RealizeDesired(
		[]persistence.Mapping{mapping},
		"sales_core",
		postgres.RealizationPolicy{},
	)
	if err != nil {
		t.Fatalf("Desired Schemaを生成できません: %v", err)
	}
	primaryKey := snapshot.Tables[0].PrimaryKey
	if len(primaryKey) != 1 || primaryKey[0] != "order_line_id" {
		t.Fatalf("Relation Storage columnがSemantic Primary Keyへ暗黙参加しています: %#v", primaryKey)
	}
}

func TestRealizeDesiredRejectsRelationStorageColumnCollisionBeforePhysicalProjection(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           "sales_core.order_line",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "public.order_lines",
		Columns: []persistence.ColumnMapping{
			{
				Attribute:   "sales.order_line.order_line_id",
				Column:      "order_line_id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
		},
		RelationStorage: []persistence.RelationStorageMapping{
			{
				Relation: "sales.order.lines",
				Components: []persistence.RelationStorageComponentMapping{
					{
						SourceAttribute: "sales.order.order_id",
						Column:          "order_line_id",
						Storage:         persistence.StorageInt64,
						Nullability:     persistence.Required,
					},
				},
			},
		},
	}

	if _, err := persistence.RealizeDesired(
		[]persistence.Mapping{mapping},
		"sales_core",
		postgres.RealizationPolicy{},
	); err == nil {
		t.Fatal("Semantic attribute列とRelation Storageの物理列衝突をDesired Schemaへ流しています")
	}
}

// An index key may name a Relation-owned support column. Measured at 290a2a7 on
// the reference Workspace: every header-detail read filters the child table by
// its Relation-owned component column, and an index there took the same query
// from 125 ms (Parallel Seq Scan over 276,005 rows) to 1.6 ms. Before this, the
// declaration could not express that index at all: only a ColumnMapping
// attribute was accepted, and the component is deliberately not one.
func TestRealizeDesiredIndexesARelationOwnedSupportColumn(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           "sales_core.order_line",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "public.order_lines",
		Columns: []persistence.ColumnMapping{
			{
				Attribute:   "sales.order_line.order_line_id",
				Column:      "order_line_id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
		},
		PrimaryKey: []core.CanonicalID{"sales.order_line.order_line_id"},
		RelationStorage: []persistence.RelationStorageMapping{
			{
				Relation: "sales.order.lines",
				Components: []persistence.RelationStorageComponentMapping{
					{
						SourceAttribute: "sales.order.order_id",
						Column:          "order_id",
						Storage:         persistence.StorageInt64,
						Nullability:     persistence.Required,
					},
				},
			},
		},
		Indexes: []persistence.IndexMapping{
			{
				Name:       "order_lines_order_idx",
				Attributes: []core.CanonicalID{"sales.order.order_id"},
			},
		},
	}

	snapshot, err := persistence.RealizeDesired(
		[]persistence.Mapping{mapping},
		"sales_core",
		postgres.RealizationPolicy{},
	)
	if err != nil {
		t.Fatalf("Relation Storageのsupport columnをindex keyとして実現できません: %v", err)
	}
	if len(snapshot.Tables) != 1 || len(snapshot.Tables[0].Indexes) != 1 {
		t.Fatalf("support columnのindexがDesired Schemaへ届いていません: %#v", snapshot.Tables)
	}
	keys := snapshot.Tables[0].Indexes[0].Keys
	if len(keys) != 1 || keys[0].Column != "order_id" {
		t.Fatalf("index keyがsupport columnの物理列を指していません: %#v", keys)
	}
}

// A support column of one mapping is not an attribute of another mapping's
// table, so the same declaration on an unrelated mapping is still refused.
func TestRealizeDesiredRefusesAComponentOfAnotherMapping(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           "sales_core.other",
		Database:     "sales_core",
		SemanticData: "sales.order_line",
		Table:        "public.other",
		Columns: []persistence.ColumnMapping{
			{
				Attribute:   "sales.order_line.order_line_id",
				Column:      "order_line_id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			},
		},
		Indexes: []persistence.IndexMapping{
			{
				Name:       "other_order_idx",
				Attributes: []core.CanonicalID{"sales.order.order_id"},
			},
		},
	}

	if _, err := persistence.RealizeDesired(
		[]persistence.Mapping{mapping},
		"sales_core",
		postgres.RealizationPolicy{},
	); err == nil {
		t.Fatal("別mappingのsupport columnをindex keyとして受理しています")
	}
}
