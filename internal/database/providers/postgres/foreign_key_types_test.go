package postgres_test

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
)

// The expectation was written by hand and then run as ADD FOREIGN KEY against
// PostgreSQL 17.4 for every pair: these work, and all others fail with 42804.
func TestForeignKeyTypesFollowWhatPostgresAccepts(t *testing.T) {
	accepted := map[[2]persistence.StorageType]bool{
		{persistence.StorageVarchar, persistence.StorageText}:    true,
		{persistence.StorageText, persistence.StorageVarchar}:    true,
		{persistence.StorageDate, persistence.StorageDateTimeTZ}: true,
		{persistence.StorageDateTimeTZ, persistence.StorageDate}: true,
		{persistence.StorageInt64, persistence.StorageDecimal}:   true,
	}
	physicalType := func(storage persistence.StorageType) string {
		out, err := postgres.RealizationPolicy{}.PhysicalType(storage)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, child := range persistence.StorageTypes {
		for _, parent := range persistence.StorageTypes {
			err := refusalFor(t, physicalType(child), physicalType(parent), nil)
			if want := child == parent || accepted[[2]persistence.StorageType{child, parent}]; (err == nil) != want {
				t.Errorf("%s refers to %s: accepted=%v, want %v (%v)", child, parent, err == nil, want, err)
			}
		}
	}
	if err := refusalFor(t, "pg_catalog.varchar(7)", "pg_catalog.varchar(20)", nil); err != nil {
		t.Errorf("a different width was refused: %v", err)
	}
	err := refusalFor(t, "pg_catalog.numeric(12,3)", "pg_catalog.int8", nil)
	for _, want := range []string{"fk_lines_order", "public.lines", "order_id", "pg_catalog.numeric(12,3)", "public.orders.id", "pg_catalog.int8"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %s: %v", want, err)
		}
	}
}

// A plan that does not add the key is not stopped for it.
func TestForeignKeyTypesAreJudgedOnlyForAKeyThePlanAdds(t *testing.T) {
	unrelated := []schemadiff.Change{{Kind: schemadiff.AddColumn, Table: "public.orders", Column: &physical.Column{Name: "note", PhysicalType: "pg_catalog.text"}}}
	if err := refusalFor(t, "pg_catalog.numeric", "pg_catalog.int8", unrelated); err != nil {
		t.Fatal(err)
	}
}

// PostgreSQL checks a key it already has again when a column of it changes type,
// so the plan is refused as it is for a key the plan adds.
func TestForeignKeyTypesAreJudgedWhenAColumnOfTheKeyChangesType(t *testing.T) {
	const int8, numeric = "pg_catalog.int8", "pg_catalog.numeric"
	alter := func(table, column, before, after string) []schemadiff.Change {
		return []schemadiff.Change{{Kind: schemadiff.AlterColumn, Table: table,
			Column: &physical.Column{Name: column, PhysicalType: after}, BeforeColumn: &physical.Column{Name: column, PhysicalType: before}}}
	}
	for name, tc := range map[string]struct {
		child, parent string
		changes       []schemadiff.Change
		refused       bool
	}{
		"the referencing column":    {numeric, int8, alter("public.lines", "order_id", int8, numeric), true},
		"the referenced column":     {"pg_catalog.text", int8, alter("public.orders", "id", "pg_catalog.varchar", int8), true},
		"to a type that still fits": {int8, numeric, alter("public.orders", "id", int8, numeric), false},
		"another column":            {numeric, int8, alter("public.lines", "note", int8, numeric), false},
		"only its nullability":      {numeric, int8, alter("public.lines", "order_id", numeric, numeric), false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := refusalFor(t, tc.child, tc.parent, tc.changes); (err != nil) != tc.refused {
				t.Fatalf("refused=%v, want %v (%v)", err != nil, tc.refused, err)
			}
		})
	}
}

// Both declarations fit, but PostgreSQL checks the key after each statement. The
// expectations are what PostgreSQL 17.12 answered to the statements in this order.
func TestForeignKeyTypesAreJudgedBetweenTwoColumnChanges(t *testing.T) {
	const int8, numeric, text, varchar = "pg_catalog.int8", "pg_catalog.numeric", "pg_catalog.text", "pg_catalog.varchar"
	alter := func(table, column, before, after string) schemadiff.Change {
		return schemadiff.Change{Kind: schemadiff.AlterColumn, Table: table,
			Column: &physical.Column{Name: column, PhysicalType: after}, BeforeColumn: &physical.Column{Name: column, PhysicalType: before}}
	}
	child := func(before, after string) schemadiff.Change {
		return alter("public.lines", "order_id", before, after)
	}
	parent := func(before, after string) schemadiff.Change { return alter("public.orders", "id", before, after) }
	add := schemadiff.Change{Kind: schemadiff.AddForeignKey, Table: "public.lines", ForeignKey: &physical.ForeignKey{
		Name: "fk_lines_order", Columns: []string{"order_id"}, ReferencedSchema: "public", ReferencedTable: "orders", ReferencedColumns: []string{"id"}}}
	drop := schemadiff.Change{Kind: schemadiff.DropForeignKey, Table: "public.lines", ForeignKey: add.ForeignKey}
	for name, tc := range map[string]struct {
		to      string
		changes []schemadiff.Change
		refused bool
	}{
		"int8 to numeric, child first":  {numeric, []schemadiff.Change{child(int8, numeric), parent(int8, numeric)}, true},
		"int8 to numeric, parent first": {numeric, []schemadiff.Change{parent(int8, numeric), child(int8, numeric)}, false},
		"numeric to int8, child first":  {int8, []schemadiff.Change{child(numeric, int8), parent(numeric, int8)}, false},
		"numeric to int8, parent first": {int8, []schemadiff.Change{parent(numeric, int8), child(numeric, int8)}, true},
		"int8 to text":                  {text, []schemadiff.Change{parent(int8, text), child(int8, text)}, true},
		"int4 to int8, child first":     {int8, []schemadiff.Change{child("pg_catalog.int4", int8), parent("pg_catalog.int4", int8)}, false},
		"char to varchar, parent first": {varchar, []schemadiff.Change{parent("pg_catalog.bpchar(5)", varchar), child("pg_catalog.bpchar(5)", varchar)}, false},
		"varchar to text":               {text, []schemadiff.Change{child(varchar, text), parent(varchar, text)}, false},
		"the plan adds the key":         {numeric, []schemadiff.Change{child(int8, numeric), add, parent(int8, numeric)}, false},
		"the plan drops the key late":   {text, []schemadiff.Change{child(int8, text), drop, add, parent(int8, text)}, true},
		"the plan drops the key first":  {text, []schemadiff.Change{drop, child(int8, text), add, parent(int8, text)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := refusalFor(t, tc.to, tc.to, tc.changes); (err != nil) != tc.refused {
				t.Fatalf("refused=%v, want %v (%v)", err != nil, tc.refused, err)
			}
		})
	}
}

// refusalFor declares Lines.order_id -> Orders.id and judges changes, or, when
// there are none, the plan that creates both tables.
func refusalFor(t *testing.T, child, parent string, changes []schemadiff.Change) error {
	t.Helper()
	desired := physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{
		{Schema: "public", Name: "Lines", Columns: []physical.Column{{Name: "order_id", PhysicalType: child}}, ForeignKeys: []physical.ForeignKey{{
			Name: "fk_lines_order", Columns: []string{"order_id"}, ReferencedSchema: "public", ReferencedTable: "orders", ReferencedColumns: []string{"id"},
		}}},
		{Schema: "public", Name: "orders", Columns: []physical.Column{{Name: "id", PhysicalType: parent}}, PrimaryKey: []string{"id"}},
	}}
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: "sales_core"})
	if err != nil {
		t.Fatal(err)
	}
	if changes != nil {
		diff.Changes = changes
	}
	return postgres.RefuseForeignKeyTypes(desired, diff)
}
