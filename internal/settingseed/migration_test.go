package settingseed

import (
	"strings"
	"testing"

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

// The seed statements land after the CREATE TABLE: a row cannot be inserted
// before its table exists. Both travel in one realization, in order.
func TestAppendToDefinitionSeedsAfterTheSchemaStatements(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if len(definition.Realizations) != 2 {
		t.Fatalf("realizations=%d, want 2", len(definition.Realizations))
	}
	seed := definition.Realizations[1]
	if len(seed.Statements) != 2 {
		t.Fatalf("seed statements=%d, want 2 (CREATE TABLE then INSERT)", len(seed.Statements))
	}
	if !strings.Contains(seed.Statements[0], "CREATE TABLE") {
		t.Fatalf("first statement=%q, want the CREATE TABLE", seed.Statements[0])
	}
	if !strings.Contains(seed.Statements[1], "INSERT INTO") {
		t.Fatalf("second statement=%q, want the INSERT", seed.Statements[1])
	}
	if seed.Provider != environment.ProviderPostgres {
		t.Fatalf("seed provider=%q", seed.Provider)
	}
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

// The generated table carries the skip protection at the table level too: an
// IF NOT EXISTS re-apply cannot clobber a table the operator has populated.
func TestAppendToDefinitionGeneratesAnIdempotentTable(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	seed := definition.Realizations[1]
	if !strings.Contains(seed.Statements[0], "IF NOT EXISTS") {
		t.Fatalf("table statement=%q is not idempotent", seed.Statements[0])
	}
	if !strings.Contains(seed.Statements[0], `PRIMARY KEY ("setting")`) {
		t.Fatalf("table statement=%q does not carry the key", seed.Statements[0])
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

// A sheet with no initial value still creates its table — the maintenance
// screen needs the store to exist even before the operator fills anything —
// but it seeds no rows.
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
		t.Fatalf("realizations=%d, want 2", len(definition.Realizations))
	}
	seed := definition.Realizations[1]
	// Each sheet's table is created (2 CREATE TABLEs); only the filled sheet's
	// rows are seeded (1 INSERT).
	if len(seed.Statements) != 3 {
		t.Fatalf("statements=%d, want 3 (2 CREATE TABLEs, 1 INSERT)", len(seed.Statements))
	}
	if !strings.Contains(seed.Statements[1], "no_initial") || !strings.Contains(seed.Statements[1], "CREATE TABLE") {
		t.Fatalf("statement[1]=%q, want the empty sheet's CREATE TABLE", seed.Statements[1])
	}
	if !strings.Contains(seed.Statements[2], "INSERT INTO") || strings.Contains(seed.Statements[2], "no_initial") {
		t.Fatalf("statement[2]=%q, want the filled sheet's INSERT only", seed.Statements[2])
	}
}

// An unknown provider is refused: the migration must not carry a statement the
// deployment cannot read.
func TestAppendToDefinitionRefusesAnUnknownProvider(t *testing.T) {
	if _, err := AppendToDefinition(migrationFixture(), environment.DatabaseProvider("oracle"), seedDeclarations()); err == nil {
		t.Fatal("an unknown provider was accepted")
	}
}

// The generated statements keep their rules: the table is idempotent and the
// rows never update an existing key.
func TestAppendToDefinitionKeepsTheSkipRule(t *testing.T) {
	definition, err := AppendToDefinition(migrationFixture(), environment.ProviderPostgres, seedDeclarations())
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	seed := definition.Realizations[1]
	// The CREATE TABLE is the idempotent form; the INSERTs skip existing keys.
	for _, statement := range seed.Statements[1:] {
		if strings.Contains(statement, "DO UPDATE") {
			t.Fatalf("statement=%q updates existing rows", statement)
		}
		if !strings.Contains(statement, "DO NOTHING") {
			t.Fatalf("statement=%q does not skip", statement)
		}
	}
	if !strings.Contains(seed.Statements[0], "IF NOT EXISTS") {
		t.Fatalf("table statement=%q is not idempotent", seed.Statements[0])
	}
}
