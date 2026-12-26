package settingseed

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

func migrationFixture() migration.Definition {
	return migration.Definition{
		ID:       "m1",
		Database: "shop_core",
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{Kind: migration.StepSchema, Description: "create the order table"},
		},
		Realizations: []migration.Realization{
			{Provider: environment.ProviderPostgres, Statements: []string{`CREATE TABLE "orders" ("id" text PRIMARY KEY);`}},
		},
	}
}

func seedDeclarations() []settingsop.Sheet {
	return []settingsop.Sheet{
		{
			Sheet: "sales.return_reason",
			Mode:  settingsop.ReadModeInterval,
			Settings: []settingsop.Setting{
				{Name: "damaged", Type: "std.text", Required: true, Initial: "破損", HasInitial: true},
				{Name: "other", Type: "std.text", Initial: "その他", HasInitial: true},
			},
		},
	}
}

// The existing version renderer must accept the augmented plan. SQL must
// occur in its proper block exactly once, not in both schema and data.
func TestAppendToDefinitionSeedsAfterTheSchemaStatements(t *testing.T) {
	before := migrationFixture()
	definition, err := AppendToDefinition(before, environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, migrationFixture()) {
		t.Fatal("the input plan was modified")
	}
	if len(definition.Realizations) != 1 || len(definition.Realizations[0].Statements) != 1 {
		t.Fatal("expected only the original schema statement")
	}
	if len(definition.Steps) != 2 || definition.Steps[1].Kind != migration.StepData || definition.Steps[1].SQL == nil {
		t.Fatal("the seed is not a SQL data step")
	}
	if definition.Steps[1].SQL.Provider != environment.ProviderPostgres {
		t.Fatal("the seed changed provider")
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatal(err)
	}
	parts := []string{
		"schema sql postgres {",
		`CREATE TABLE "orders"`,
		"data sql postgres {",
		`INSERT INTO "sales.return_reason"`,
		`ON CONFLICT ("setting") DO NOTHING;`,
	}
	last := -1
	for _, part := range parts {
		at := strings.Index(source, part)
		if at <= last || strings.Count(source, part) != 1 {
			t.Fatalf("missing, duplicated or misplaced %q in version source", part)
		}
		last = at
	}
	if strings.Contains(source, "seed initial rows for") || strings.Contains(source, "DO UPDATE") {
		t.Fatal("the version contains prose as SQL or overwrites a stored value")
	}
}

func TestAppendToDefinitionDoesNotAddDDL(t *testing.T) {
	before := migrationFixture()
	after, err := AppendToDefinition(before, environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Realizations, after.Realizations) {
		t.Fatal("seed changed the schema plan")
	}
}

func TestAppendToDefinitionChangesNothingWithoutDeclarations(t *testing.T) {
	before := migrationFixture()
	after, err := AppendToDefinition(before, environment.ProviderPostgres, nil)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("a design without operation settings changed its plan")
	}
}

func TestAppendToDefinitionSkipsASheetWithNoInitialValues(t *testing.T) {
	empty := settingsop.Sheet{
		Sheet:    "sales.no_initial",
		Mode:     settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{{Name: "note", Type: "std.text", Required: true}},
	}
	before := migrationFixture()
	after, err := AppendToDefinition(before, environment.ProviderPostgres, []settingsop.Sheet{empty})
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("a sheet with no selected initial rows changed the plan")
	}
}

func TestAppendToDefinitionSupportsDataOnlyVersion(t *testing.T) {
	before := migration.Definition{
		ID: "m2", Database: "shop_core", Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{Provider: environment.ProviderPostgres}},
	}
	sheet := seedDeclarations()[0]
	// The caller chooses only the new key, not every current declaration.
	sheet.Settings = sheet.Settings[1:]
	after, err := AppendToDefinition(before, environment.ProviderPostgres, []settingsop.Sheet{sheet})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Realizations) != 0 || len(before.Realizations) != 1 {
		t.Fatal("empty realization was not omitted without changing input")
	}
	source, err := migration.RenderSource(after)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(source, "schema sql") || strings.Count(source, "data sql postgres {") != 1 ||
		strings.Contains(source, "'damaged'") || !strings.Contains(source, "('other', 'その他')") {
		t.Fatal("data-only version did not retain just the selected row")
	}
}

func TestAppendToDefinitionRefusesAnUnknownProvider(t *testing.T) {
	before := migration.Definition{ID: "m1", Database: "shop_core", Recovery: migration.RecoveryForwardFix}
	if _, err := AppendToDefinition(before, environment.DatabaseProvider("oracle"), seedDeclarations()); err == nil {
		t.Fatal("an unknown provider was accepted")
	}
}

func TestAppendToDefinitionRefusesIncompatiblePlanProviders(t *testing.T) {
	mixed := migrationFixture()
	mixed.Realizations = append(mixed.Realizations, mixed.Realizations[0])
	different := migrationFixture()
	different.Realizations[0].Provider = environment.DatabaseProvider("sqlite")
	step := migrationFixture()
	step.Steps = append(step.Steps, migration.Step{
		Kind: migration.StepData,
		SQL:  &migration.SQLStep{Provider: environment.DatabaseProvider("sqlite"), Source: "SELECT 1;"},
	})
	for _, before := range []migration.Definition{mixed, different, step} {
		after, err := AppendToDefinition(before, environment.ProviderPostgres, seedDeclarations())
		if err == nil || !reflect.DeepEqual(before, after) {
			t.Fatal("incompatible plan was accepted or changed")
		}
	}
}

func TestAppendToDefinitionKeepsTheSkipRule(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	statement := definition.Steps[1].SQL.Source
	if !strings.Contains(statement, "DO NOTHING") || strings.Contains(statement, "DO UPDATE") {
		t.Fatal("seed changes existing rows")
	}
}
