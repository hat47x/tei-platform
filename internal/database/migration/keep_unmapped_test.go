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
	table.Indexes = []physical.Index{index("i_replaced", "code")}

	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{table}}, physical.SchemaSnapshot{Tables: []physical.Table{actual}})
	if err != nil {
		t.Fatal(err)
	}
	diff, kept := KeepUnmappedColumns(diff)
	wantKept := []string{"public.t.Legacy", "unique constraint u_legacy on public.t", "foreign key f_legacy on public.t", "index i_included on public.t", "index i_legacy on public.t"}
	if !reflect.DeepEqual(kept, wantKept) {
		t.Errorf("kept=%q\nwant %q", kept, wantKept)
	}
	var planned []string
	for _, change := range diff.Changes {
		_, name, _ := constraintOrIndex(change)
		planned = append(planned, string(change.Kind)+" "+name)
	}
	wantPlanned := []string{"drop-unique-constraint u_code", "drop-foreign-key f_code", "drop-index i_code", "drop-index i_replaced", "add-index i_replaced"}
	if !reflect.DeepEqual(planned, wantPlanned) {
		t.Errorf("planned=%q\nwant %q", planned, wantPlanned)
	}
}
