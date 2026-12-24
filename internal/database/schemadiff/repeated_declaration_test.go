package schemadiff

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
)

// Two declarations of one name used to leave a single entry in the comparison:
// the plan created one table for two, and removed the columns the lost
// declaration named.
func TestCompareRefusesADeclarationThatRepeatsAName(t *testing.T) {
	table := func(schema, name string, columns []string, indexes ...string) physical.Table {
		out := physical.Table{Schema: schema, Name: name}
		for _, column := range columns {
			out.Columns = append(out.Columns, physical.Column{Name: column, PhysicalType: "text"})
		}
		for _, index := range indexes {
			out.Indexes = append(out.Indexes, physical.Index{Name: index, Keys: []physical.IndexKey{{Column: "id"}}})
		}
		return out
	}
	for name, tc := range map[string]struct {
		desired []physical.Table
		want    string
	}{
		"tables that differ in case":       {[]physical.Table{table("public", "orders", []string{"id"}), table("public", "Orders", []string{"xid"})}, `a table more than once: "public.orders" and "public.Orders"`},
		"one table in two parts":           {[]physical.Table{table("public", "orders", []string{"id"}), table("public", "orders", []string{"name"})}, `a table more than once: "public.orders" and "public.orders"`},
		"columns that differ in case":      {[]physical.Table{table("public", "orders", []string{"id", "code", "Code"})}, `a column of public.orders more than once: "code" and "Code"`},
		"indexes that differ in case":      {[]physical.Table{table("public", "orders", []string{"id"}, "ix_a", "IX_A")}, `an index on public.orders more than once: "ix_a" and "IX_A"`},
		"schema left out first":            {[]physical.Table{table("", "orders", []string{"name"}), table("public", "orders", []string{"id"})}, `table "orders" without a schema and also "public.orders"`},
		"schema left out last, other case": {[]physical.Table{table("public", "Orders", []string{"id"}), table("", "orders", []string{"name"})}, `table "orders" without a schema and also "public.Orders"`},
		"schema left out of another table": {[]physical.Table{table("public", "orders", []string{"id"}), table("", "lines", []string{"id"})}, ""},
		"one name in two schemas":          {[]physical.Table{table("public", "orders", []string{"id"}), table("sales", "orders", []string{"id"})}, ""},
		"one column name in two tables":    {[]physical.Table{table("public", "orders", []string{"id"}), table("public", "lines", []string{"ID"})}, ""},
		"indexes without a name in common": {[]physical.Table{table("public", "orders", []string{"id"}, "ix_a", "ix_b")}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Compare(physical.SchemaSnapshot{Tables: tc.desired}, physical.SchemaSnapshot{})
			if tc.want == "" && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	// A repetition the database holds and nothing declares is not this refusal.
	observed := physical.SchemaSnapshot{Tables: []physical.Table{table("public", "a", nil), table("public", "A", nil)}}
	if _, err := Compare(physical.SchemaSnapshot{Tables: []physical.Table{table("public", "orders", nil)}}, observed); err != nil {
		t.Fatalf("refused for what the database holds: %v", err)
	}
}
