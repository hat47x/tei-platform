package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

func TestDSH09ProbeReadOnlyArchiveVersion(t *testing.T) {
	loaded, err := workspace.Load("../../reference/standard-crud/workspace")
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	app := &world.Applications[0]
	for i := range app.Databases {
		if app.Databases[i].Alias == "archive" {
			app.Databases[i].Access = database.AccessRead
		}
	}
	const version = core.CanonicalID("sales.order.revision")
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID == "sales.order" {
				world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
					semantic.Attribute{ID: version, TypeRef: "std.integer", Required: true})
			}
		}
	}
	for i := range world.Persistence {
		if world.Persistence[i].ID == "sales_archive.order" {
			world.Persistence[i].VersionAttribute = version
			world.Persistence[i].Columns = append(world.Persistence[i].Columns, persistence.ColumnMapping{
				Attribute: version, Column: "revision", Storage: persistence.StorageInt64, Nullability: persistence.Required,
			})
		}
		if world.Persistence[i].ID == "sales_core.order" {
			t.Logf("core writer version=%q", world.Persistence[i].VersionAttribute)
		}
	}
	for _, g := range applicationRoutes(world, *app) {
		if g.data == "sales.order" {
			t.Logf("sales.order routes: all=%d readers=%d writers=%d", len(g.all), len(g.readers), len(g.writers))
			if len(g.writers) != 1 {
				t.Fatalf("read-only archive should leave one writer, got %d", len(g.writers))
			}
			for _, w := range g.writers {
				t.Logf("writer alias=%s mapping=%s database=%s", w.alias.Alias, w.mapping.ID, w.mapping.Database)
			}
		}
	}
	surface := DeriveOperationSurface(world, "")
	foundUpdate := false
	for _, op := range surface.Operations {
		if op.Kind == "update" && op.Target == "sales.order" {
			foundUpdate = true
			t.Logf("update op=%s binding=%s basis=%s", op.ID, op.Binding, op.Basis)
		}
	}
	for _, g := range surface.Gaps {
		if g.Kind == "update" && g.Target == "sales.order" {
			t.Logf("update gap reason=%s detail=%s", g.Reason, g.Detail)
		}
	}
	if !foundUpdate {
		t.Fatal("standard-crud with read-only archive did not derive a unique-writer update operation")
	}
	opID := core.CanonicalID("ledger.update.sales.order")
	contract, err := BuildOperationContract(world, "ledger", opID)
	if err != nil {
		t.Logf("BuildOperationContract error: %v", err)
	} else {
		t.Logf("contract scope=%+v", contract.UpdateScope)
	}
	update, err := DeriveDeclaredUpdate(world, "ledger", opID)
	t.Logf("DeriveDeclaredUpdate err=%v Versioned=%v Mutable=%v Pattern=%q Route=%q", err, update.Versioned, update.Mutable, update.Pattern, update.Route)
}

func TestDSH09ProbeReadOnlyAliasStillCountsVersion(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	const version = core.CanonicalID("sales.order.row_version")
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: version, TypeRef: "std.integer", Required: true})
	world.Databases = append(world.Databases, database.Database{
		ID: "sales_archive", Kind: "relational", Ownership: database.OwnershipManagedHere,
	})
	world.Applications[0].Databases = append(world.Applications[0].Databases,
		application.DatabaseRequirement{Alias: "archive", TargetDatabase: "sales_archive", Access: database.AccessRead})
	archive := world.Persistence[0]
	archive.ID = "sales_archive.order"
	archive.Database = "sales_archive"
	archive.Table = "public.order_archive"
	archive.VersionAttribute = version
	archive.Columns = append(append([]persistence.ColumnMapping{}, archive.Columns...),
		persistence.ColumnMapping{Attribute: version, Column: "row_version", Storage: persistence.StorageInt64, Nullability: persistence.Required})
	world.Persistence = append(world.Persistence, archive)

	app := world.Applications[0]
	for _, g := range applicationRoutes(world, app) {
		if g.data == "sales.order" {
			t.Logf("sales.order all=%d readers=%d writers=%d", len(g.all), len(g.readers), len(g.writers))
			if len(g.writers) != 1 {
				t.Fatalf("expected unique writer, got %d", len(g.writers))
			}
			t.Logf("unique writer mapping=%s database=%s version=%q", g.writers[0].mapping.ID, g.writers[0].mapping.Database, g.writers[0].mapping.VersionAttribute)
		}
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	t.Logf("DeriveDeclaredUpdate err=%v Versioned=%v Mutable=%v", err, update.Versioned, update.Mutable)
	if err != nil {
		t.Fatalf("probe could not derive the update: %v", err)
	}
	if err == nil && !update.Versioned {
		t.Fatal("read-only archive version mapping was ignored, expected the predicted false 'Versioned=true'")
	}
	if err == nil && update.Versioned {
		api, apiErr := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
		t.Logf("BuildOperationAPI err=%v", apiErr)
		if apiErr != nil {
			t.Fatalf("probe could not build the update API: %v", apiErr)
		}
		props := schemaProperties(t, api, "order_entry.update.sales.orderInput")
		t.Logf("expectedVersion required=%v", props["expectedVersion"])
		if _, ok := props["expectedVersion"].(map[string]any); !ok {
			t.Fatal("the unversioned writer's update API did not require expectedVersion")
		}
	}
}

func TestDSH09ProbeCollectionWithNoDetailWriter(t *testing.T) {
	world := collectionTestWorld(true)
	kept := world.Persistence[:0]
	for _, mapping := range world.Persistence {
		if mapping.SemanticData != "sales.order_line" {
			kept = append(kept, mapping)
		}
	}
	world.Persistence = kept
	logCollectionProbe(t, world, "no-detail-writer")
}

func TestDSH09ProbeCollectionWithDetailWriterAtAnotherDatabase(t *testing.T) {
	world := collectionTestWorld(true)
	world.Applications[0].Databases = append(world.Applications[0].Databases,
		application.DatabaseRequirement{Alias: "detail", TargetDatabase: "sales_detail", Access: database.AccessReadWrite})
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "sales.order_line" {
			world.Persistence[i].Database = "sales_detail"
			world.Persistence[i].ID = "sales_detail.order_line"
		}
	}
	logCollectionProbe(t, world, "detail-writer-other-db")
}

func logCollectionProbe(t *testing.T, world ir.World, label string) {
	t.Helper()
	surface := DeriveOperationSurface(world, "order_entry")
	found := false
	for _, op := range surface.Operations {
		if op.Kind == "save_collection" {
			found = true
			t.Logf("%s: operation %s binding=%s target=%s", label, op.ID, op.Binding, op.Target)
		}
	}
	for _, g := range surface.Gaps {
		if g.Kind == "save_collection" {
			t.Logf("%s: gap target=%s reason=%s detail=%s", label, g.Target, g.Reason, g.Detail)
		}
	}
	if !found {
		t.Fatalf("%s: no save_collection derived", label)
	}
	if contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order"); err != nil {
		t.Logf("%s: BuildOperationContract err=%v", label, err)
	} else {
		t.Logf("%s: BuildOperationContract ok binding=%s inputs=%v", label, contract.Binding, contract.Inputs)
	}
}

func TestDSH09ProbeModelDrivenCollectionAvailability(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	for i := range world.Semantics {
		kept := world.Semantics[i].Capabilities[:0]
		for _, capability := range world.Semantics[i].Capabilities {
			if capability.ID != "school.enrollment.save_all_direct" {
				kept = append(kept, capability)
			}
		}
		world.Semantics[i].Capabilities = kept
	}
	for _, appID := range []string{"roster", "courses", "enrollments"} {
		surface := DeriveOperationSurface(world, appID)
		for _, op := range surface.Operations {
			if op.Kind == "save_collection" {
				t.Logf("%s save_collection op=%s binding=%s", appID, op.ID, op.Binding)
			}
		}
		for _, g := range surface.Gaps {
			if g.Kind == "save_collection" {
				t.Logf("%s save_collection gap target=%s reason=%s", appID, g.Target, g.Reason)
			}
		}
	}
}

func modelDrivenWithoutDuplicateCollectionCapability(t *testing.T) ir.World {
	t.Helper()
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatal(err)
	}
	world := loaded.World
	for i := range world.Semantics {
		kept := world.Semantics[i].Capabilities[:0]
		for _, capability := range world.Semantics[i].Capabilities {
			if capability.ID != "school.enrollment.save_all_direct" {
				kept = append(kept, capability)
			}
		}
		world.Semantics[i].Capabilities = kept
	}
	return world
}

func TestDSH09ProbeModelDrivenCollectionNoDetailWriter(t *testing.T) {
	world := modelDrivenWithoutDuplicateCollectionCapability(t)
	kept := world.Persistence[:0]
	for _, mapping := range world.Persistence {
		if mapping.SemanticData != "school.enrollment" {
			kept = append(kept, mapping)
		}
	}
	world.Persistence = kept
	surface := DeriveOperationSurface(world, "roster")
	found := false
	for _, op := range surface.Operations {
		if op.Kind == "save_collection" {
			found = true
			t.Logf("roster no detail writer: operation=%s binding=%s", op.ID, op.Binding)
		}
	}
	for _, g := range surface.Gaps {
		if g.Kind == "save_collection" {
			t.Logf("roster no detail writer: gap target=%s reason=%s detail=%s", g.Target, g.Reason, g.Detail)
		}
	}
	if !found {
		t.Fatal("model-driven roster did not derive save_collection with no detail writer")
	}
}

func TestDSH09ProbeModelDrivenCollectionDetailWriterOtherDatabase(t *testing.T) {
	world := modelDrivenWithoutDuplicateCollectionCapability(t)
	for i := range world.Applications {
		if world.Applications[i].ID == "roster" {
			world.Applications[i].Databases = append(world.Applications[i].Databases,
				application.DatabaseRequirement{Alias: "detail", TargetDatabase: "school_detail_core", Access: database.AccessReadWrite})
		}
	}
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "school.enrollment" {
			world.Persistence[i].Database = "school_detail_core"
		}
	}
	surface := DeriveOperationSurface(world, "roster")
	found := false
	for _, op := range surface.Operations {
		if op.Kind == "save_collection" {
			found = true
			t.Logf("roster detail writer other DB: operation=%s binding=%s", op.ID, op.Binding)
		}
	}
	for _, g := range surface.Gaps {
		if g.Kind == "save_collection" {
			t.Logf("roster detail writer other DB: gap target=%s reason=%s detail=%s", g.Target, g.Reason, g.Detail)
		}
	}
	if !found {
		t.Fatal("model-driven roster did not derive save_collection with a different detail writer database")
	}
}
