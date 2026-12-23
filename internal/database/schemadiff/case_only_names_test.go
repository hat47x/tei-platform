package schemadiff

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
)

// Comparing names without case let one of two observed names stand for the
// other: an index on "Legacy" was planned for removal as if it were on legacy,
// and a change declared for "Orders" was planned for orders.
func TestCompareRefusesADeclaredNameTwoObservedObjectsAnswerTo(t *testing.T) {
	table := func(name string, columns []string, indexes ...string) physical.Table {
		out := physical.Table{Schema: "public", Name: name}
		for _, column := range columns {
			out.Columns = append(out.Columns, physical.Column{Name: column, PhysicalType: "text"})
		}
		for _, index := range indexes {
			out.Indexes = append(out.Indexes, physical.Index{Name: index, Keys: []physical.IndexKey{{Column: "id"}}})
		}
		return out
	}
	for name, desired := range map[string][]physical.Table{
		"the declarations name tables":                   {table("orders", []string{"id"}), table("Orders", []string{"code"})},
		"the declarations name indexes on public.orders": {table("orders", []string{"id"}, "ix_a", "IX_A")},
	} {
		if _, err := Compare(physical.SchemaSnapshot{Tables: desired}, physical.SchemaSnapshot{}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("got %v, want %q", err, name)
		}
	}
	for name, tc := range map[string]struct {
		desired physical.Table
		actual  []physical.Table
		want    string
	}{
		"columns":                   {table("orders", []string{"id", "legacy"}), []physical.Table{table("orders", []string{"id", "legacy", "Legacy"})}, `columns of public.orders that differ only in case: "legacy", "Legacy"`},
		"tables":                    {table("Orders", []string{"id"}), []physical.Table{table("orders", []string{"id"}), table("Orders", []string{"id"})}, `"public.orders", "public.Orders"`},
		"indexes":                   {table("orders", []string{"id"}, "ix_a"), []physical.Table{table("orders", []string{"id"}, "ix_a", "IX_A")}, `indexes on public.orders that differ only in case`},
		"a pair nothing declares":   {table("orders", []string{"id"}), []physical.Table{table("orders", []string{"id", "legacy", "Legacy"}, "ix_a", "IX_A"), table("a", nil), table("A", nil)}, ""},
		"one name in another case":  {table("orders", []string{"id"}), []physical.Table{table("ORDERS", []string{"ID"})}, ""},
		"the same name, two tables": {table("orders", []string{"id"}), []physical.Table{table("orders", []string{"id"}), table("lines", []string{"ID"})}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Compare(physical.SchemaSnapshot{Tables: []physical.Table{tc.desired}}, physical.SchemaSnapshot{Tables: tc.actual})
			if tc.want == "" && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
