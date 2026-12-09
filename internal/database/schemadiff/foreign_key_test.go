package schemadiff_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

func TestForeignKeyGeneratedNameDifferenceIsNotDrift(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{Name: "desired_name", NameGenerated: true, Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"}})
	actual := schemaWithForeignKeys(physical.ForeignKey{Name: "generated_name", Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"}})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 0 {
		t.Fatalf("name-only difference produced drift: %#v", diff.Changes)
	}
}

func TestForeignKeyStructuralDifferenceIsDropAndAdd(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{Name: "orders_customer_fk", Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"}})
	actual := schemaWithForeignKeys(physical.ForeignKey{Name: "orders_customer_fk", Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "legacy_customers", ReferencedColumns: []string{"id"}})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 2 || diff.Changes[0].Kind != schemadiff.DropForeignKey || diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v", diff.Changes)
	}
}

func TestForeignKeyCompositeColumnOrderIsMeaningful(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{Columns: []string{"tenant_id", "product_id"}, ReferencedSchema: "public", ReferencedTable: "products", ReferencedColumns: []string{"tenant_id", "id"}})
	actual := schemaWithForeignKeys(physical.ForeignKey{Columns: []string{"product_id", "tenant_id"}, ReferencedSchema: "public", ReferencedTable: "products", ReferencedColumns: []string{"id", "tenant_id"}})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 2 || diff.Changes[0].Kind != schemadiff.DropForeignKey || diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v", diff.Changes)
	}
}

func TestForeignKeyMultiplicityIsPreserved(t *testing.T) {
	fk1 := physical.ForeignKey{Name: "fk_one", Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"}}
	fk2 := fk1
	fk2.Name = "fk_two"
	desired := schemaWithForeignKeys(fk1)
	actual := schemaWithForeignKeys(fk1, fk2)
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 1 || diff.Changes[0].Kind != schemadiff.DropForeignKey || diff.Changes[0].ForeignKey == nil || diff.Changes[0].ForeignKey.Name != "fk_two" {
		t.Fatalf("changes=%#v", diff.Changes)
	}
}

func TestCreateTableIncludesDesiredForeignKey(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{Name: "orders_customer_fk", Columns: []string{"customer_id"}, ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"}})
	actual := physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core")}
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.AddForeignKey {
			found = true
		}
	}
	if !found {
		t.Fatalf("foreign key missing from create-table diff: %#v", diff.Changes)
	}
}

func schemaWithForeignKeys(fks ...physical.ForeignKey) physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: core.MustCanonicalID("sales_core"),
		Tables: []physical.Table{{
			Schema:      "public",
			Name:        "orders",
			Kind:        physical.TableKindTable,
			Columns:     []physical.Column{{Name: "customer_id", PhysicalType: "pg_catalog.int8"}, {Name: "tenant_id", PhysicalType: "pg_catalog.int8"}, {Name: "product_id", PhysicalType: "pg_catalog.int8"}},
			ForeignKeys: fks,
		}},
	}
}

// The delete action is part of what the key enforces. A declaration that states
// cascade against a database key with NO ACTION is drift, and PostgreSQL cannot
// change it in place, so the difference is a drop and an add.
func TestForeignKeyDeleteActionDifferenceIsDropAndAdd(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
		OnDelete: physical.OnDeleteCascade,
	})
	actual := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
		OnDelete: physical.OnDeleteNoAction,
	})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 2 ||
		diff.Changes[0].Kind != schemadiff.DropForeignKey ||
		diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v, want the drop and the add", diff.Changes)
	}
	// The drop names the observed constraint, and the add carries the declared
	// action, so applying the plan changes what is enforced.
	if got := diff.Changes[0].ForeignKey.OnDelete; physical.EffectiveForeignKeyAction(got) != physical.OnDeleteNoAction {
		t.Fatalf("the drop names on-delete %q", got)
	}
	if got := diff.Changes[1].ForeignKey.OnDelete; got != physical.OnDeleteCascade {
		t.Fatalf("the add states on-delete %q", got)
	}
}

// The same action on both sides is not drift, and an empty stated policy means
// the same enforcement as the database's NO ACTION.
func TestForeignKeyDeleteActionComparisonNormalizesTheUnstatedPolicy(t *testing.T) {
	cases := []struct {
		name            string
		desired, actual string
		wantChanges     int
	}{
		{name: "stated cascade matches observed cascade", desired: physical.OnDeleteCascade, actual: physical.OnDeleteCascade, wantChanges: 0},
		{name: "stated restrict matches observed restrict", desired: physical.OnDeleteRestrict, actual: physical.OnDeleteRestrict, wantChanges: 0},
		{name: "unstated matches observed no-action", desired: "", actual: physical.OnDeleteNoAction, wantChanges: 0},
		{name: "stated cascade against restrict differs", desired: physical.OnDeleteCascade, actual: physical.OnDeleteRestrict, wantChanges: 2},
		{name: "unstated against observed cascade differs", desired: "", actual: physical.OnDeleteCascade, wantChanges: 2},
		// A database action TEI cannot declare is reported, not read as no action.
		{name: "unstated against observed set-null differs", desired: "", actual: physical.OnDeleteSetNull, wantChanges: 2},
		{name: "unstated against observed set-default differs", desired: "", actual: physical.OnDeleteSetDefault, wantChanges: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desired := schemaWithForeignKeys(physical.ForeignKey{
				Name: "orders_customer_fk", Columns: []string{"customer_id"},
				ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
				OnDelete: tc.desired,
			})
			actual := schemaWithForeignKeys(physical.ForeignKey{
				Name: "orders_customer_fk", Columns: []string{"customer_id"},
				ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
				OnDelete: tc.actual,
			})
			diff, err := schemadiff.Compare(desired, actual)
			if err != nil {
				t.Fatal(err)
			}
			if len(diff.Changes) != tc.wantChanges {
				t.Fatalf("changes=%#v, want %d", diff.Changes, tc.wantChanges)
			}
		})
	}
}

// The update-time action is not expressible in TEI's declaration language
// (internal/semantic locks the relation to on-delete). A database that enforces
// something other than NO ACTION is therefore REPORTED as undeclared — neither
// planned as a change (TEI would rewrite a behaviour the declaration never
// mentioned) nor silently treated as matching.
func TestForeignKeyUpdateActionIsReportedAsUndeclared(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
	})
	actual := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
		OnUpdate: physical.OnDeleteCascade,
	})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 0 {
		t.Fatalf("changes=%#v: an update action TEI cannot declare must not be planned as drift", diff.Changes)
	}
	if len(diff.Undeclared) != 1 {
		t.Fatalf("undeclared=%#v, want the update action reported", diff.Undeclared)
	}
	entry := diff.Undeclared[0]
	if entry.Kind != schemadiff.UndeclaredForeignKeyOnUpdate {
		t.Fatalf("kind=%q", entry.Kind)
	}
	if entry.ObjectName != "orders_customer_fk" || entry.FieldPath != "onUpdate" {
		t.Fatalf("entry names %q/%q", entry.ObjectName, entry.FieldPath)
	}
	if physical.EffectiveForeignKeyAction(entry.ActualValue) != physical.OnDeleteCascade {
		t.Fatalf("actualValue=%q, want the observed action", entry.ActualValue)
	}
	if entry.Reason == "" {
		t.Fatal("the entry states no reason")
	}
}

// The default update action is not undeclared: NO ACTION is what an unstated
// update policy enforces, so both the empty value and the observed word match.
func TestForeignKeyUpdateActionDefaultIsNotUndeclared(t *testing.T) {
	for _, action := range []string{"", physical.OnDeleteNoAction} {
		t.Run(action, func(t *testing.T) {
			desired := schemaWithForeignKeys(physical.ForeignKey{
				Name: "orders_customer_fk", Columns: []string{"customer_id"},
				ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
			})
			actual := schemaWithForeignKeys(physical.ForeignKey{
				Name: "orders_customer_fk", Columns: []string{"customer_id"},
				ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
				OnUpdate: action,
			})
			diff, err := schemadiff.Compare(desired, actual)
			if err != nil {
				t.Fatal(err)
			}
			if len(diff.Undeclared) != 0 || len(diff.Changes) != 0 {
				t.Fatalf("changes=%#v undeclared=%#v, want nothing", diff.Changes, diff.Undeclared)
			}
		})
	}
}

// A delete-action change is still a change; the update action is reported in the
// same diff without turning into another change.
func TestForeignKeyUpdateAndDeleteActionsAreSeparated(t *testing.T) {
	desired := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
		OnDelete: physical.OnDeleteCascade,
	})
	actual := schemaWithForeignKeys(physical.ForeignKey{
		Name: "orders_customer_fk", Columns: []string{"customer_id"},
		ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"id"},
		OnDelete: physical.OnDeleteNoAction,
		OnUpdate: physical.OnDeleteRestrict,
	})
	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 2 ||
		diff.Changes[0].Kind != schemadiff.DropForeignKey ||
		diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v, want the delete-action change", diff.Changes)
	}
	if len(diff.Undeclared) != 1 ||
		physical.EffectiveForeignKeyAction(diff.Undeclared[0].ActualValue) != physical.OnDeleteRestrict {
		t.Fatalf("undeclared=%#v, want the update action", diff.Undeclared)
	}
}
