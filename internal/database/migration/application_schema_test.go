package migration_test

import (
	"reflect"
	"slices"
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

func TestApplicationSchemaKeepsTheSQLiteHistoryOutOfPlans(t *testing.T) {
	table := func(schema, name string, columns ...string) physical.Table {
		out := physical.Table{Schema: schema, Name: name, Kind: physical.TableKindTable}
		for _, column := range columns {
			out.Columns = append(out.Columns, physical.Column{Name: column, PhysicalType: "TEXT"})
		}
		return out
	}
	const name = migration.MigrationHistoryTable
	history := table("main", name, "version", "checksum", "applied_at", "tool")
	capitals := table("main", strings.ToUpper(name), "VERSION", "checksum", "applied_at", "tool")
	view := history
	view.Kind = physical.TableKindView
	for _, tc := range []struct {
		name            string
		desired, actual []physical.Table
		changes         int
	}{
		{"the history table", nil, []physical.Table{history}, 0},
		{"the history table in capitals", nil, []physical.Table{capitals}, 0},
		{"beside an undeclared table", nil, []physical.Table{history, table("main", "other", "id")}, 1},
		{"a business table of the same name", nil, []physical.Table{table("main", name, "id", "note")}, 1},
		{"a business table of the same name in capitals", nil, []physical.Table{table("main", strings.ToUpper(name), "id", "note")}, 1},
		{"one more column", nil, []physical.Table{table("main", name, "version", "checksum", "applied_at", "tool", "note")}, 0},
		{"one more column in capitals", nil, []physical.Table{table("main", strings.ToUpper(name), "NOTE", "VERSION", "CHECKSUM", "APPLIED_AT", "TOOL")}, 0},
		{"without version", nil, []physical.Table{table("main", name, "checksum", "applied_at", "tool", "note")}, 1},
		{"without checksum", nil, []physical.Table{table("main", name, "version", "applied_at", "tool", "note")}, 1},
		{"without applied_at", nil, []physical.Table{table("main", name, "version", "checksum", "tool", "note")}, 1},
		{"without tool", nil, []physical.Table{table("main", name, "version", "checksum", "applied_at", "note")}, 1},
		{"a view of the same shape", nil, []physical.Table{view}, 1},
		{"another schema, one more column", nil, []physical.Table{table("archive", name, "version", "checksum", "applied_at", "tool", "note")}, 1},
		{"another schema", nil, []physical.Table{table("archive", name, "version", "checksum", "applied_at", "tool")}, 1},
		{"a declared table of the same shape", []physical.Table{history}, []physical.Table{history}, 0},
		{"a declared history beside another table", []physical.Table{history}, []physical.Table{history, table("main", "other", "id")}, 1},
		{"a declared table of the same shape in capitals", []physical.Table{capitals}, []physical.Table{history}, 0},
		{"a declared table of the same shape, missing", []physical.Table{history}, nil, 1 + len(history.Columns)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.actual)
			actual := physical.SchemaSnapshot{Database: "sales", Tables: tc.actual}
			diff, err := migration.CompareApplicationSchema(physical.SchemaSnapshot{Database: "sales", Tables: tc.desired}, actual, environment.ProviderSQLite)
			if err != nil || len(diff.Changes) != tc.changes {
				t.Fatalf("want %d changes: %+v, %v", tc.changes, diff, err)
			}
			if !reflect.DeepEqual(tc.actual, before) {
				t.Fatal("the measured snapshot must retain the operational table")
			}
		})
	}
	extra := table("main", name, "version", "checksum", "applied_at", "tool", "note")
	number := table("main", strings.ToUpper(name), "version", "checksum", "applied_at", "tool")
	number.Columns[0].PhysicalType = "INTEGER"
	if diff, err := migration.CompareApplicationSchema(physical.SchemaSnapshot{Database: "sales", Tables: []physical.Table{history}}, physical.SchemaSnapshot{Database: "sales", Tables: []physical.Table{extra}}, environment.ProviderSQLite); err == nil || !strings.Contains(err.Error(), "migration history") {
		t.Fatalf("a declared history must not take a column away: %+v, %v", diff, err)
	}
	for _, declared := range []physical.Table{
		table("main", name, "id", "note"),
		table("main", strings.ToUpper(name), "id", "note"),
		extra,
		number,
		view,
	} {
		desired := physical.SchemaSnapshot{Database: "sales", Tables: []physical.Table{declared}}
		actual := physical.SchemaSnapshot{Database: "sales", Tables: []physical.Table{history}}
		if diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderSQLite); err == nil || !strings.Contains(err.Error(), "migration history") {
			t.Fatalf("a declared %s must not turn into a change of the history: %+v, %v", declared.Name, diff, err)
		}
		actual.Tables = []physical.Table{declared}
		if diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderSQLite); err != nil || len(diff.Changes) != 0 {
			t.Fatalf("a declared %s without a history compares as before: %+v, %v", declared.Name, diff, err)
		}
	}
}
