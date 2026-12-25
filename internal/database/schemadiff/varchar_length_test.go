package schemadiff_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// A mapping may state a varchar length or leave it out. Left out, the length the
// database has is not a difference, and a change of something else keeps it.
func TestAVarcharLengthDiffersOnlyWhenItIsStated(t *testing.T) {
	const bare, seven, nine = "pg_catalog.varchar", "pg_catalog.varchar(7)", "pg_catalog.varchar(9)"
	for name, tc := range map[string]struct {
		desired, actual string
		required        bool
		want            string // the type the planned change carries; "" for no change
	}{
		"the same length":                      {seven, seven, false, ""},
		"another length":                       {seven, nine, false, seven},
		"stated, and the database has none":    {seven, bare, false, seven},
		"unstated":                             {bare, seven, false, ""},
		"unstated, and the column is required": {bare, seven, true, seven},
		"text is not an unstated varchar":      {"pg_catalog.text", seven, false, "pg_catalog.text"},
	} {
		t.Run(name, func(t *testing.T) {
			snapshot := func(physicalType string, nullable bool) physical.SchemaSnapshot {
				return physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{{Schema: "public", Name: "orders",
					Kind: physical.TableKindTable, Columns: []physical.Column{{Name: "code", PhysicalType: physicalType, Nullable: nullable}}}}}.Normalize()
			}
			diff, err := schemadiff.Compare(snapshot(tc.desired, !tc.required), snapshot(tc.actual, true))
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, change := range diff.Changes {
				got += change.Column.PhysicalType
			}
			if got != tc.want {
				t.Fatalf("changes carry %q, want %q: %#v", got, tc.want, diff.Changes)
			}
		})
	}
}
