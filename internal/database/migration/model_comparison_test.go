package migration

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
)

func TestADatabaseIsWhatTheModelStatesWhenAPlanWouldWriteNothing(t *testing.T) {
	column := func(name string) physical.Column {
		return physical.Column{Name: name, PhysicalType: "pg_catalog.int8", Nullable: true}
	}
	parent := physical.Table{Schema: "public", Name: "p", Kind: physical.TableKindTable, Columns: []physical.Column{{Name: "id", PhysicalType: "pg_catalog.int8"}}, PrimaryKey: []string{"id"}}
	child := func(onUpdate string, columns ...string) physical.SchemaSnapshot {
		table := physical.Table{Schema: "public", Name: "c", Kind: physical.TableKindTable,
			ForeignKeys: []physical.ForeignKey{{Name: "c_p", Columns: []string{"p"}, ReferencedSchema: "public", ReferencedTable: "p", ReferencedColumns: []string{"id"}, OnUpdate: onUpdate}}}
		for _, name := range columns {
			table.Columns = append(table.Columns, column(name))
		}
		return physical.SchemaSnapshot{Database: "sales", Tables: []physical.Table{parent, table}}
	}
	desired := child("", "p", "note")
	for _, tc := range []struct {
		name                  string
		actual                physical.SchemaSnapshot
		statement, kept, told string
	}{
		{"same", child("", "p", "note"), "", "", ""},
		{"a column the model does not state", child("", "p", "note", "legacy"), "", "legacy", ""},
		{"an action the model cannot state", child("cascade", "p", "note"), "", "", "cascade"},
		{"a column no version added", child("", "p"), `ADD COLUMN "note"`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := compareSnapshots(desired, tc.actual)
			if err != nil {
				t.Fatal(err)
			}
			statements, kept, told := strings.Join(got.Statements, "\n"), strings.Join(got.Kept, "\n"), ""
			for _, item := range got.NotCompared {
				told += item.ActualValue
			}
			for _, pair := range [][2]string{{statements, tc.statement}, {kept, tc.kept}, {told, tc.told}} {
				if (pair[0] == "") != (pair[1] == "") || !strings.Contains(strings.ToLower(pair[0]), strings.ToLower(pair[1])) {
					t.Fatalf("got statements %q, kept %q, not compared %q", statements, kept, told)
				}
			}
		})
	}
}
