package settingseed

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

// migrationFixture is a definition that already carries one schema statement,
// so the tests can prove the seed lands after it.
func migrationFixture() migration.Definition {
	return migration.Definition{
		ID:       "m1",
		Database: "shop_core",
		Steps: []migration.Step{
			{Kind: migration.StepSchema, Description: "create the settings table"},
		},
		Realizations: []migration.Realization{
			{Provider: environment.ProviderPostgres, Statements: []string{"CREATE TABLE \"sales.return_reason\" (\"setting\" text primary key, \"value\" text);"}},
		},
	}
}

// seedDeclarations is one operation-owned sheet with initial values.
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

// The seed statements land after the schema statements: a row cannot be
// inserted before its table exists.
func TestAppendToDefinitionSeedsAfterTheSchemaStatements(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if len(definition.Realizations) != 2 {
		t.Fatalf("realizations=%d, want 2", len(definition.Realizations))
	}
	schema := definition.Realizations[0]
	seed := definition.Realizations[1]
	if len(seed.Statements) != 1 {
		t.Fatalf("seed statements=%d, want 1", len(seed.Statements))
	}
	if !strings.Contains(seed.Statements[0], "INSERT INTO") {
		t.Fatalf("seed statement=%q", seed.Statements[0])
	}
	if seed.Provider != environment.ProviderPostgres {
		t.Fatalf("seed provider=%q", seed.Provider)
	}
	_ = schema
	// The data step names what it seeds and says the skip rule.
	var dataStep *migration.Step
	for i := range definition.Steps {
		if definition.Steps[i].Kind == migration.StepData {
			dataStep = &definition.Steps[i]
			break
		}
	}
	if dataStep == nil {
		t.Fatal("no data step was appended")
	}
	if dataStep.SQL == nil || !strings.Contains(dataStep.SQL.Source, "sales.return_reason") {
		t.Fatalf("data step=%+v", dataStep)
	}
	if !strings.Contains(dataStep.Description, "skipping rows the store already has") {
		t.Fatalf("description=%q", dataStep.Description)
	}
}

// A design with no operation-owned settings plans exactly the migration it
// planned before: appending nothing changes nothing.
func TestAppendToDefinitionChangesNothingWithoutDeclarations(t *testing.T) {
	before := migrationFixture()
	after, err := AppendToDefinition(before, environment.ProviderPostgres, nil)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if len(after.Realizations) != 1 || len(after.Steps) != 1 {
		t.Fatalf("realizations=%d steps=%d, want 1 and 1", len(after.Realizations), len(after.Steps))
	}
}

// A sheet with no initial value is skipped, and the other sheets still seed:
// one sheet having nothing to say does not silence the rest.
func TestAppendToDefinitionSkipsASheetWithNoInitialValues(t *testing.T) {
	empty := settingsop.Sheet{
		Sheet:    "sales.no_initial",
		Mode:     settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{{Name: "note", Type: "std.text", Required: true}},
	}
	declarations := append(seedDeclarations(), empty)
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, declarations)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if len(definition.Realizations) != 2 {
		t.Fatalf("realizations=%d, want 2 (the empty sheet is skipped, not fatal)", len(definition.Realizations))
	}
	seed := definition.Realizations[1]
	if len(seed.Statements) != 1 {
		t.Fatalf("seed statements=%d, want 1", len(seed.Statements))
	}
	if strings.Contains(seed.Statements[0], "no_initial") {
		t.Fatalf("seed statement=%q seeds the empty sheet", seed.Statements[0])
	}
}

// An unknown provider is refused: the migration must not carry a statement the
// deployment cannot read.
func TestAppendToDefinitionRefusesAnUnknownProvider(t *testing.T) {
	if _, err := AppendToDefinition(migrationFixture(), environment.DatabaseProvider("oracle"), seedDeclarations()); err == nil {
		t.Fatal("an unknown provider was accepted")
	}
}

// The seeded statement keeps the insert-or-skip rule the package generates:
// the definition's rows never update an existing key.
func TestAppendToDefinitionKeepsTheSkipRule(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	seed := definition.Realizations[1]
	for _, statement := range seed.Statements {
		if strings.Contains(statement, "DO UPDATE") {
			t.Fatalf("statement=%q updates existing rows", statement)
		}
		if !strings.Contains(statement, "DO NOTHING") {
			t.Fatalf("statement=%q does not skip", statement)
		}
	}
	_ = core.CanonicalID("unused")
}
