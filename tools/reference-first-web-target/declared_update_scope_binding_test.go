//go:build !tei_order_only && !tei_repair_only

package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/operations"
	"tei/internal/workspace"
)

func TestDeclaredUpdateScopeValuesUseTheDeclaredOrderRelation(t *testing.T) {
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(normalStartOperationID))
	if err != nil {
		t.Fatal(err)
	}
	target, err := capabilityEffectData(loaded.World, core.CanonicalID(update.Capability))
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i := range loaded.World.Persistence {
		if loaded.World.Persistence[i].SemanticData == target {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("no persistence mapping for %s", target)
	}
	base := loaded.World.Persistence[index]
	expectBound := func(t *testing.T, world workspace.Result) {
		t.Helper()
		got, err := declaredUpdateScopeValues(world.World, update, "1001")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[core.CanonicalID("sales.order.order_id")] != "1001" {
			t.Fatalf("scope values=%v, want sales.order.order_id=1001", got)
		}
	}

	t.Run("declared relation and source attribute", func(t *testing.T) {
		expectBound(t, loaded)
	})

	t.Run("another relation with the same trailing name is ignored", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage = append(mapping.RelationStorage, persistence.RelationStorageMapping{
			Relation: "shipping.order.lines",
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: "shipping.order.order_id", Column: "shipping_order_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		})
		mapping.RelationStorage = append(mapping.RelationStorage, persistence.RelationStorageMapping{
			Relation: "sales.order.returns",
			Components: []persistence.RelationStorageComponentMapping{{
				SourceAttribute: "sales.order.order_id", Column: "return_order_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			}},
		})
		world.World.Persistence[index] = mapping
		expectBound(t, world)
	})

	t.Run("different relation ID is not the order relation", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage[0].Relation = "shipping.order.lines"
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "no relation storage") {
			t.Fatalf("err=%v, want the missing order relation refused", err)
		}
	})

	t.Run("missing relation storage", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = nil
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "no relation storage") {
			t.Fatalf("err=%v, want missing relation storage refused", err)
		}
	})

	t.Run("multiple relation storage entries are ambiguous", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage = append(mapping.RelationStorage, base.RelationStorage[0])
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "2 relation storage entries") {
			t.Fatalf("err=%v, want duplicate relation storage refused", err)
		}
	})

	t.Run("missing declared source attribute", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		mapping.RelationStorage[0].Components = []persistence.RelationStorageComponentMapping{{
			SourceAttribute: "sales.order.customer_id", Column: "customer_id",
			Storage: persistence.StorageInt64, Nullability: persistence.Required,
		}}
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "has no component") {
			t.Fatalf("err=%v, want missing source attribute refused", err)
		}
	})

	t.Run("multiple components for the source attribute are ambiguous", func(t *testing.T) {
		world := loaded
		world.World.Persistence = append([]persistence.Mapping(nil), loaded.World.Persistence...)
		mapping := base
		mapping.RelationStorage = append([]persistence.RelationStorageMapping(nil), base.RelationStorage...)
		storage := base.RelationStorage[0]
		storage.Components = append(append([]persistence.RelationStorageComponentMapping(nil), storage.Components...), storage.Components[0])
		mapping.RelationStorage[0] = storage
		world.World.Persistence[index] = mapping
		if _, err := declaredUpdateScopeValues(world.World, update, "1001"); err == nil || !strings.Contains(err.Error(), "2 components") {
			t.Fatalf("err=%v, want multiple components refused", err)
		}
	})
}
