package migration

import (
	"reflect"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

func TestKeepUnmappedColumnsKeepsWhatIsOnThem(t *testing.T) {
	column := func(name string) physical.Column {
		return physical.Column{Name: name, PhysicalType: "pg_catalog.text", Nullable: true}
	}
	index := func(name, key string, included ...string) physical.Index {
		return physical.Index{Name: name, Keys: []physical.IndexKey{physical.ColumnIndexKey(key)}, IncludedColumns: included}
	}
	table := physical.Table{Schema: "public", Name: "t", Columns: []physical.Column{column("code")}}
	actual := table
	actual.Columns = []physical.Column{column("code"), column("Legacy")}
	actual.UniqueConstraints = []physical.UniqueConstraint{{Name: "u_legacy", Columns: []string{"code", "Legacy"}}, {Name: "u_code", Columns: []string{"code"}}}
	actual.ForeignKeys = []physical.ForeignKey{
		{Name: "f_legacy", Columns: []string{"Legacy"}, ReferencedSchema: "public", ReferencedTable: "r", ReferencedColumns: []string{"id"}},
		{Name: "f_code", Columns: []string{"code"}, ReferencedSchema: "public", ReferencedTable: "r", ReferencedColumns: []string{"id"}},
	}
	actual.Indexes = []physical.Index{index("i_legacy", "Legacy"), index("i_included", "code", "Legacy"), index("i_code", "code"), index("i_replaced", "Legacy")}
	// An index may be declared with the name a kept foreign key has.
	actual.ForeignKeys = append(actual.ForeignKeys, physical.ForeignKey{Name: "shared", Columns: []string{"Legacy"}, ReferencedSchema: "public", ReferencedTable: "s", ReferencedColumns: []string{"id"}})
	expression := index("i_expression", "")
	expression.Keys[0].Expression = &physical.ProviderExpression{Provider: "postgres", Source: "lower(code)"}
	partial := index("i_partial", "code")
	partial.Predicate = &physical.ProviderExpression{Provider: "postgres", Source: "code IS NOT NULL"}
	actual.Indexes = append(actual.Indexes, expression, partial)
	table.Indexes = []physical.Index{index("i_replaced", "code"), index("shared", "code")}

	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{table}}, physical.SchemaSnapshot{Tables: []physical.Table{actual}})
	if err != nil {
		t.Fatal(err)
	}
	diff, kept := KeepUnmapped(diff)
	wantKept := []string{"public.t.Legacy", "unique constraint u_legacy on public.t", "foreign key f_legacy on public.t", "foreign key shared on public.t", "index i_expression on public.t (which columns its expression or predicate reads was not observed)", "index i_included on public.t", "index i_legacy on public.t", "index i_partial on public.t (which columns its expression or predicate reads was not observed)"}
	if !reflect.DeepEqual(kept, wantKept) {
		t.Errorf("kept=%q\nwant %q", kept, wantKept)
	}
	var planned []string
	for _, change := range diff.Changes {
		_, name, _ := constraintOrIndex(change)
		planned = append(planned, string(change.Kind)+" "+name)
	}
	wantPlanned := []string{"drop-unique-constraint u_code", "drop-foreign-key f_code", "drop-index i_code", "drop-index i_replaced", "add-index i_replaced", "add-index shared"}
	if !reflect.DeepEqual(planned, wantPlanned) {
		t.Errorf("planned=%q\nwant %q", planned, wantPlanned)
	}
}

func TestKeepUnmappedColumnsPlansAnExpressionIndexOfAFullyMappedTable(t *testing.T) {
	index := physical.Index{Name: "i", Keys: []physical.IndexKey{{Expression: &physical.ProviderExpression{Provider: "postgres", Source: "lower(code)"}}}}
	diff, kept := KeepUnmapped(schemadiff.Diff{Changes: []schemadiff.Change{{Kind: schemadiff.DropIndex, Table: "public.t", Index: &index}}})
	if len(kept) != 0 || len(diff.Changes) != 1 {
		t.Fatalf("kept=%q changes=%+v", kept, diff.Changes)
	}
}

func TestKeepUnmappedKeepsTablesAndViews(t *testing.T) {
	mapped := physical.Table{Schema: "public", Name: "orders", Columns: []physical.Column{{Name: "id", PhysicalType: "pg_catalog.int8"}}}
	audit, view := mapped, mapped
	audit.Name = "legacy_audit"
	view.Name, view.Kind = "legacy_view", physical.TableKindView
	declared := mapped
	declared.Columns = append([]physical.Column{{Name: "note", PhysicalType: "pg_catalog.text", Nullable: true}}, mapped.Columns...)
	parent := physical.Table{Schema: "public", Name: "parents", Columns: mapped.Columns}
	observedParent := parent
	observedParent.Columns = append([]physical.Column{{Name: "legacy", PhysicalType: "pg_catalog.int8", Nullable: true}}, mapped.Columns...)

	mapped.ForeignKeys = []physical.ForeignKey{
		{Name: "f_audit", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "legacy_audit", ReferencedColumns: []string{"id"}},
		{Name: "f_no_schema", Columns: []string{"id"}, ReferencedTable: "legacy_audit", ReferencedColumns: []string{"id"}},
		{Name: "f_column", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "parents", ReferencedColumns: []string{"legacy"}},
		{Name: "f_self", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "orders", ReferencedColumns: []string{"id"}},
	}
	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{declared, parent}}, physical.SchemaSnapshot{Tables: []physical.Table{mapped, audit, view, observedParent}})
	if err != nil {
		t.Fatal(err)
	}
	diff, kept := KeepUnmapped(diff)
	if want := []string{"public.legacy_audit", "public.legacy_view", "foreign key f_no_schema on public.orders", "foreign key f_audit on public.orders", "foreign key f_column on public.orders", "public.parents.legacy"}; !reflect.DeepEqual(kept, want) {
		t.Errorf("kept=%q want %q", kept, want)
	}
	// The foreign key between mapped tables is one the mapping could state.
	if len(diff.Changes) != 2 || diff.Changes[0].Kind != schemadiff.AddColumn || diff.Changes[1].Kind != schemadiff.DropForeignKey || diff.Changes[1].ForeignKey.Name != "f_self" {
		t.Errorf("only the mapped table's changes belong in the plan: %+v", diff.Changes)
	}
}
