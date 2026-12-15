package schematosemantic_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
)

// The expected collision participants are physical names, not IDs obtained
// from Project. In particular, refusing a Data collision must not hide an
// attribute collision with another table.
func TestProjectRefusesAllCollisionParticipants(t *testing.T) {
	table := func(schema, name string, columns ...string) physical.Table {
		out := physical.Table{Schema: schema, Name: name}
		for i, column := range columns {
			out.Columns = append(out.Columns, physical.Column{Name: column, PhysicalType: "int8", Ordinal: i + 1})
		}
		return out
	}
	type expectedDiagnostic struct {
		code   string
		table  string
		column string
	}
	data := schematosemantic.CandidateDataIDCollides
	attr := schematosemantic.CandidateAttributeIDCollides
	for _, tc := range []struct {
		name   string
		tables []physical.Table
		want   []expectedDiagnostic
	}{
		{
			name: "mixed Data and attribute collision",
			tables: []physical.Table{
				table("a", "b_c", "id"),
				table("a_b", "c", "d_e"),
				table("a_b_c", "d", "e"),
			},
			want: []expectedDiagnostic{
				{data, "a.b_c", ""},
				{data, "a_b.c", ""},
				{attr, "a_b.c", "d_e"},
				{attr, "a_b_c.d", "e"},
			},
		},
		{
			name: "attribute collision without Data collision",
			tables: []physical.Table{
				table("public", "a", "b_c"),
				table("public", "a_b", "c"),
			},
			want: []expectedDiagnostic{
				{attr, "public.a", "b_c"},
				{attr, "public.a_b", "c"},
			},
		},
		{
			name:   "case-distinct columns of one table",
			tables: []physical.Table{table("public", "case_probe", "Key", "key")},
			want: []expectedDiagnostic{
				{attr, "public.case_probe", "Key"},
				{attr, "public.case_probe", "key"},
			},
		},
		{
			name: "three distinct Data owners",
			tables: []physical.Table{
				table("a", "b_c", "one"),
				table("a_b", "c", "two"),
				table("A", "B_C", "three"),
			},
			want: []expectedDiagnostic{
				{data, "A.B_C", ""},
				{data, "a.b_c", ""},
				{data, "a_b.c", ""},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tables := append(slices.Clone(tc.tables), table("public", "customers", "id"))
			snap := physical.SchemaSnapshot{Database: "sales", Tables: tables}
			project := func() []schematosemantic.Diagnostic {
				t.Helper()
				result, err := schematosemantic.Project(snap, schematosemantic.DefaultOptions())
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Namespace.Data) != 1 || result.Namespace.Data[0].ID != "public_customers" {
					t.Fatalf("only the unrelated customers table should remain: %+v", result.Namespace.Data)
				}
				if attrs := result.Namespace.Data[0].Attributes; len(attrs) != 1 || attrs[0].ID != "public_customers_id" {
					t.Fatalf("unrelated attributes changed: %+v", attrs)
				}
				var got []expectedDiagnostic
				var diagnostics []schematosemantic.Diagnostic
				for _, d := range result.Diagnostics {
					if d.Code == data || d.Code == attr {
						got = append(got, expectedDiagnostic{d.Code, d.Table, d.Column})
						diagnostics = append(diagnostics, d)
						for _, want := range tc.want {
							if want.code == d.Code && !strings.Contains(d.Message, want.table) {
								t.Fatalf("collision diagnostic omits %s: %s", want.table, d.Message)
							}
						}
					}
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("collision diagnostics = %+v, want %+v", got, tc.want)
				}
				return diagnostics
			}
			before := project()
			slices.Reverse(tables)
			if after := project(); !reflect.DeepEqual(before, after) {
				t.Fatalf("collision diagnostics depend on observation order: %+v vs %+v", before, after)
			}
		})
	}
}
