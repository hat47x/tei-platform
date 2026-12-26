package command

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
)

func TestScopeValuesAreBoundOnlyToADeclaredRelationStorageColumn(t *testing.T) {
	world := loadLineUpdateContractWorld(t)
	capability := capabilityFor(t, world, lineUpdateCapability)
	scopeAttribute := core.CanonicalID("sales.order.order_id")
	scope := map[core.CanonicalID]string{scopeAttribute: "1001"}

	clearExpected := func(change *saveunit.EntityChange) {
		change.ExpectedState = nil
		change.ExpectedNullState = nil
	}

	t.Run("declared relation storage column", func(t *testing.T) {
		change := &saveunit.EntityChange{Data: "sales.order_line", Kind: saveunit.ChangeKindUpdate}
		if err := applyPostgresScopeValues(world, capability.Effect, change, scope); err != nil {
			t.Fatal(err)
		}
		if got := change.ExpectedState[scopeAttribute]; got != "1001" {
			t.Fatalf("scope expectation=%q, want 1001", got)
		}
	})

	t.Run("NULL expectation conflict", func(t *testing.T) {
		change := &saveunit.EntityChange{
			Data: "sales.order_line", Kind: saveunit.ChangeKindUpdate,
			ExpectedNullState: map[core.CanonicalID]bool{scopeAttribute: true},
		}
		err := applyPostgresScopeValues(world, capability.Effect, change, scope)
		if err == nil || !strings.Contains(err.Error(), "NULL and also") {
			t.Fatalf("err=%v, want the scope/NULL conflict refused", err)
		}
		clearExpected(change)
	})

	t.Run("normal column and relation storage both name the attribute", func(t *testing.T) {
		mutated := clonePersistence(world)
		index := persistenceIndexFor(mutated, "sales.order_line")
		mutated.Persistence[index].Columns = append(
			append([]persistence.ColumnMapping(nil), mutated.Persistence[index].Columns...),
			persistence.ColumnMapping{
				Attribute: scopeAttribute, Column: "normal_order_id",
				Storage: persistence.StorageInt64, Nullability: persistence.Required,
			},
		)
		change := &saveunit.EntityChange{Data: "sales.order_line", Kind: saveunit.ChangeKindUpdate}
		err := applyPostgresScopeValues(mutated, capability.Effect, change, scope)
		if err == nil || !strings.Contains(err.Error(), "both as a normal column") {
			t.Fatalf("err=%v, want the normal/relation collision refused", err)
		}
	})

	t.Run("missing relation storage", func(t *testing.T) {
		mutated := clonePersistence(world)
		index := persistenceIndexFor(mutated, "sales.order_line")
		mutated.Persistence[index].RelationStorage = nil
		change := &saveunit.EntityChange{Data: "sales.order_line", Kind: saveunit.ChangeKindUpdate}
		err := applyPostgresScopeValues(mutated, capability.Effect, change, scope)
		if err == nil || !strings.Contains(err.Error(), "no relation storage column") {
			t.Fatalf("err=%v, want missing relation storage refused", err)
		}
	})

	t.Run("more than one storage candidate", func(t *testing.T) {
		mutated := clonePersistence(world)
		index := persistenceIndexFor(mutated, "sales.order_line")
		storage := mutated.Persistence[index].RelationStorage[0]
		components := append([]persistence.RelationStorageComponentMapping(nil), storage.Components...)
		components = append(components, components[0])
		storage.Components = components
		mutated.Persistence[index].RelationStorage = []persistence.RelationStorageMapping{storage}
		change := &saveunit.EntityChange{Data: "sales.order_line", Kind: saveunit.ChangeKindUpdate}
		err := applyPostgresScopeValues(mutated, capability.Effect, change, scope)
		if err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("err=%v, want multiple candidates refused", err)
		}
	})

	// A Saver of its own compares no scope and never asks ConfirmInTransaction.
	t.Run("separately configured Saver", func(t *testing.T) {
		for name, executor := range map[string]PostgresDataExecutor{
			"scope":            {ScopeValues: scope},
			"permission check": {ConfirmInTransaction: func(context.Context, *sql.Tx, Request) error { return nil }},
		} {
			executor.World, executor.Store, executor.Saver = world, &saveunit.PostgresStore{}, saveunit.NewSaver()
			_, err := executor.Execute(context.Background(), Request{
				Application: lineUpdateApplication, Pattern: lineUpdatePattern, Capability: lineUpdateCapability,
			})
			if err == nil || !strings.Contains(err.Error(), "separately configured saveunit.Saver") {
				t.Errorf("%s: err=%v, want a custom Saver refused", name, err)
			}
		}
	})
}

func clonePersistence(world ir.World) ir.World {
	cloned := world
	cloned.Persistence = append([]persistence.Mapping(nil), world.Persistence...)
	return cloned
}

func persistenceIndexFor(world ir.World, data core.CanonicalID) int {
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == data {
			return i
		}
	}
	return -1
}
