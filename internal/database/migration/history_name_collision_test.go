package migration_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

func TestApplicationSchemaRejectsHistoryNameCollisions(t *testing.T) {
	empty := physical.SchemaSnapshot{Database: "sales_core"}
	history := physical.Table{Schema: "public", Name: "tei_migration_history", Kind: physical.TableKindTable}
	for _, tc := range []struct {
		name  string
		table physical.Table
	}{
		{"exact", history},
		{"uppercase table", physical.Table{Schema: "public", Name: "TEI_MIGRATION_HISTORY"}},
		{"uppercase schema", physical.Table{Schema: "Public", Name: "tei_migration_history"}},
		{"unqualified uppercase", physical.Table{Name: "TEI_MIGRATION_HISTORY"}},
		{"literal dot", physical.Table{Name: "public.tei_migration_history"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := physical.SchemaSnapshot{Database: empty.Database, Tables: []physical.Table{tc.table}}
			if _, err := migration.CompareApplicationSchema(candidate, empty, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), "reserved") {
				t.Fatalf("desired history collision must be refused: %v", err)
			}
			if tc.name != "exact" {
				// Even if the real history table also exists, an ambiguous
				// observed table must not turn into a DROP of that history.
				candidate.Tables = append(candidate.Tables, history)
				if _, err := migration.CompareApplicationSchema(empty, candidate, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), tc.table.QualifiedName()) {
					t.Fatalf("observed history alias must be refused by name: %v", err)
				}
			}
		})
	}
	actual := physical.SchemaSnapshot{Database: empty.Database, Tables: []physical.Table{history}}
	diff, err := migration.CompareApplicationSchema(empty, actual, environment.ProviderPostgres)
	if err != nil || len(diff.Changes) != 0 {
		t.Fatalf("the actual history table must still be excluded: %+v, %v", diff, err)
	}
	for _, tc := range []struct {
		name     string
		table    physical.Table
		provider environment.DatabaseProvider
		want     string
	}{
		{"other schema", physical.Table{Schema: "audit", Name: "tei_migration_history"}, environment.ProviderPostgres, "audit.tei_migration_history"},
		{"ordinary", physical.Table{Schema: "public", Name: "orders"}, environment.ProviderPostgres, "public.orders"},
		{"sqlite", physical.Table{Schema: "main", Name: "tei_migration_history"}, environment.ProviderSQLite, "main.tei_migration_history"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desired := physical.SchemaSnapshot{Database: empty.Database, Tables: []physical.Table{tc.table}}
			diff, err := migration.CompareApplicationSchema(desired, empty, tc.provider)
			if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Kind != schemadiff.CreateTable || diff.Changes[0].Table != tc.want {
				t.Fatalf("unrelated name must retain its normal plan: %+v, %v", diff, err)
			}
		})
	}
}
