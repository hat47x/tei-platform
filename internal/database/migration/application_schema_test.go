package migration_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

func TestApplicationSchemaKeepsHistoryOutOfPlans(t *testing.T) {
	desired := physical.SchemaSnapshot{Database: "sales"}
	history := physical.Table{Schema: "public", Name: migration.MigrationHistoryTable, Kind: physical.TableKindTable}
	other := physical.Table{Schema: "archive", Name: migration.MigrationHistoryTable, Kind: physical.TableKindTable}
	actual := desired
	actual.Tables = []physical.Table{history, other}

	diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderPostgres)
	if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Table != other.QualifiedName() || diff.Changes[0].Kind != schemadiff.DropTable {
		t.Fatalf("only the application table should be compared: %+v, %v", diff, err)
	}
	if len(actual.Tables) != 2 || actual.Tables[0].QualifiedName() != history.QualifiedName() {
		t.Fatal("the measured snapshot must retain the operational table")
	}

	desired.Tables = []physical.Table{history}
	if _, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected a refusal to declare the reserved table: %v", err)
	}
	diff, err = migration.CompareApplicationSchema(physical.SchemaSnapshot{Database: "sales"}, actual, environment.ProviderSQLite)
	if err != nil || len(diff.Changes) != 2 {
		t.Fatalf("the PostgreSQL reservation must not affect SQLite: %+v, %v", diff, err)
	}
}
