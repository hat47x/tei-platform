package persistence_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/providers/oracle"
	"tei/internal/database/providers/postgres"
)

func TestRealizeDesiredIsProviderSpecific(t *testing.T) {
	m := persistence.Mapping{
		ID: core.MustCanonicalID("sales_core.order"), Database: core.MustCanonicalID("sales_core"), SemanticData: core.MustCanonicalID("sales.order"), Table: "public.orders",
		Columns:    []persistence.ColumnMapping{{Attribute: core.MustCanonicalID("sales.order.order_id"), Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required}},
		PrimaryKey: []core.CanonicalID{core.MustCanonicalID("sales.order.order_id")},
	}
	pg, err := persistence.RealizeDesired([]persistence.Mapping{m}, "sales_core", postgres.RealizationPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	if got := pg.Tables[0].Columns[0].PhysicalType; got != "pg_catalog.int8" {
		t.Fatalf("postgres type: %s", got)
	}
	ora, err := persistence.RealizeDesired([]persistence.Mapping{m}, "sales_core", oracle.RealizationPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	if got := ora.Tables[0].Columns[0].PhysicalType; got != "NUMBER(19)" {
		t.Fatalf("oracle type: %s", got)
	}
}

// TestRealizeUniqueConstraintNamesRelationStorageParentKey fixes #6630 (2): a
// unique constraint may name the parent key that Relation Storage keeps in this
// table, so "unique within one warehouse" realizes as (warehouse_id, sku).
func TestRealizeUniqueConstraintNamesRelationStorageParentKey(t *testing.T) {
	id := core.MustCanonicalID
	m := persistence.Mapping{
		ID: id("stock_core.stock_item"), Database: id("stock_core"), SemanticData: id("stock.stock_item"), Table: "public.stock_items",
		Columns: []persistence.ColumnMapping{
			{Attribute: id("stock.stock_item.stock_item_id"), Column: "stock_item_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: id("stock.stock_item.sku"), Column: "sku", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
		},
		PrimaryKey: []core.CanonicalID{id("stock.stock_item.stock_item_id")},
		RelationStorage: []persistence.RelationStorageMapping{{
			Relation: id("stock.warehouse.stock"),
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: id("stock.warehouse.warehouse_id"), Column: "warehouse_id", Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		}},
		UniqueConstraints: []persistence.UniqueConstraintMapping{{
			Name: "stock_items_warehouse_sku_key", Attributes: []core.CanonicalID{id("stock.warehouse.warehouse_id"), id("stock.stock_item.sku")},
		}},
	}
	snapshot, err := persistence.RealizeDesired([]persistence.Mapping{m}, "stock_core", postgres.RealizationPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	ucs := snapshot.Tables[0].UniqueConstraints
	if len(ucs) != 1 || len(ucs[0].Columns) != 2 || ucs[0].Columns[0] != "warehouse_id" || ucs[0].Columns[1] != "sku" {
		t.Fatalf("unique constraints=%+v; want (warehouse_id, sku)", ucs)
	}

	// Two components storing the same source attribute in different columns
	// leave the attribute ambiguous, so realization refuses to guess.
	ambiguous := m
	ambiguous.RelationStorage = append(append([]persistence.RelationStorageMapping(nil), m.RelationStorage...), persistence.RelationStorageMapping{
		Relation: id("stock.warehouse.reserved_stock"),
		Components: []persistence.RelationStorageComponentMapping{{
			SourceAttribute: id("stock.warehouse.warehouse_id"), Column: "reserved_warehouse_id", Storage: persistence.StorageInt64, Nullability: persistence.Optional,
		}},
	})
	if _, err := persistence.RealizeDesired([]persistence.Mapping{ambiguous}, "stock_core", postgres.RealizationPolicy{}); err == nil {
		t.Fatal("an ambiguous parent-key attribute was realized without error")
	}
}
