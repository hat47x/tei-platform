package migration_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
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

func TestStructuredPlansCannotChangeTheReservedHistoryTable(t *testing.T) {
	empty := physical.SchemaSnapshot{Database: "sales_core"}
	observation := postgres.SchemaObservation{Snapshot: empty, PartitionObservationComplete: true}
	for _, tc := range []struct {
		name   string
		change schemadiff.Change
		sql    string
	}{
		{"create", schemadiff.Change{Kind: schemadiff.CreateTable, Table: "public.tei_migration_history"}, `CREATE TABLE "public"."tei_migration_history" ();`},
		{"drop", schemadiff.Change{Kind: schemadiff.DropTable, Table: "public.tei_migration_history"}, `DROP TABLE "public"."tei_migration_history";`},
		{"unqualified drop", schemadiff.Change{Kind: schemadiff.DropTable, Table: "tei_migration_history"}, `DROP TABLE "tei_migration_history";`},
		{"normalized alias", schemadiff.Change{Kind: schemadiff.CreateTable, Table: "Public.TEI_MIGRATION_HISTORY"}, `CREATE TABLE "Public"."TEI_MIGRATION_HISTORY" ();`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff := schemadiff.Diff{Database: string(empty.Database), Changes: []schemadiff.Change{tc.change}}
			if _, err := migration.Plan("m002", empty.Database, "fp", diff, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), "reserved") {
				t.Fatalf("ordinary planning must refuse the reserved change: %v", err)
			}
			if _, err := migration.PlanPostgresWithObservation("m002", empty.Database, "fp", diff, observation); err == nil || !strings.Contains(err.Error(), "reserved") {
				t.Fatalf("observation-aware planning must refuse the reserved change: %v", err)
			}

			// An older stored plan can contain both the change and matching SQL.
			// A new apply must refuse it independently of the planner.
			definition := migration.Definition{
				ID: "m002", Database: empty.Database, Recovery: migration.RecoveryForwardFix,
				Steps:        []migration.Step{{Kind: migration.StepSchema, Change: &tc.change}},
				Realizations: []migration.Realization{{Provider: environment.ProviderPostgres, Statements: []string{tc.sql}}},
			}
			observed, executed := 0, 0
			err := migration.ApplyPostgresWithFreshObservation(context.Background(), definition,
				func(context.Context) (postgres.SchemaObservation, error) {
					observed++
					return observation, nil
				},
				func(context.Context, []string) error {
					executed++
					return nil
				})
			if err == nil || !strings.Contains(err.Error(), "reserved") || observed != 0 || executed != 0 {
				t.Fatalf("stored plan reached apply: error=%v observed=%d executed=%d", err, observed, executed)
			}
		})
	}

	// The same unreserved name in a different schema retains normal apply.
	diff := schemadiff.Diff{Database: string(empty.Database), Changes: []schemadiff.Change{{Kind: schemadiff.CreateTable, Table: "audit.tei_migration_history"}}}
	definition, err := migration.Plan("m003", empty.Database, "fp", diff, environment.ProviderPostgres)
	if err != nil {
		t.Fatal(err)
	}
	executed := 0
	err = migration.ApplyPostgresWithFreshObservation(context.Background(), definition,
		func(context.Context) (postgres.SchemaObservation, error) { return observation, nil },
		func(_ context.Context, sql []string) error {
			executed++
			if len(sql) != 1 || sql[0] != `CREATE TABLE "audit"."tei_migration_history" ();` {
				t.Fatalf("unexpected SQL: %v", sql)
			}
			return nil
		})
	if err != nil || executed != 1 {
		t.Fatalf("ordinary apply changed: %v, executed=%d", err, executed)
	}
}
