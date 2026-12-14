package migration_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A planned migration renders as a `.tei` declaration, and reading that
// declaration back gives the same statements.
//
// The expectation is written from the plan the test builds, not from the
// rendered text: the statements below are the ones put into the Definition.
func TestAPlanRendersAsADeclarationThatReadsBackTheSame(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_001",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider: environment.ProviderPostgres,
			Statements: []string{
				`ALTER TABLE "public"."orders" ADD COLUMN "status" text`,
				`CREATE INDEX "orders_customer_idx" ON "public"."orders" ("customer_id")`,
			},
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render the plan as a declaration: %v", err)
	}
	if !strings.HasPrefix(source, "migration sales_core_20261208_001 {") {
		t.Fatalf("the declaration does not open with the migration ID:\n%s", source)
	}
	// The declaration names the database and the recovery strategy the plan
	// states, because a declaration must say how a failed attempt recovers.
	if !strings.Contains(source, "    database sales_core\n") {
		t.Fatalf("the declaration does not name the database:\n%s", source)
	}
	if !strings.Contains(source, "    recovery forward-fix\n") {
		t.Fatalf("the declaration does not name the recovery strategy:\n%s", source)
	}

	// Read the declaration back through the Workspace loader, which is the
	// path a person's file takes.
	root := writeMigrationWorkspace(t, source)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the declaration does not load as a Workspace:\n%s\n%v", source, err)
	}
	var found *migration.Definition
	for i := range loaded.World.Migrations {
		if loaded.World.Migrations[i].ID == definition.ID {
			found = &loaded.World.Migrations[i]
		}
	}
	if found == nil {
		t.Fatalf("the loaded Workspace carries no migration %s: %+v", definition.ID, loaded.World.Migrations)
	}
	if found.Database != definition.Database {
		t.Fatalf("the declaration names database %q, the plan %q", found.Database, definition.Database)
	}
	if found.Recovery != definition.Recovery {
		t.Fatalf("the declaration states recovery %q, the plan %q", found.Recovery, definition.Recovery)
	}
	// The statements carried by the declaration are the ones the plan holds.
	// This is the round-trip the whole point rests on: a statement lost or
	// rewritten here would be a declaration the database does not follow.
	var declared []string
	for _, step := range found.Steps {
		if step.SQL == nil {
			continue
		}
		for _, line := range strings.Split(step.SQL.Source, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			declared = append(declared, trimmed)
		}
	}
	if len(declared) != len(definition.Realizations[0].Statements) {
		t.Fatalf("the declaration carries %d statement line(s), the plan %d:\n%s",
			len(declared), len(definition.Realizations[0].Statements), source)
	}
	for i, want := range definition.Realizations[0].Statements {
		if declared[i] != want {
			t.Fatalf("statement %d reads back as %q, the plan holds %q", i+1, declared[i], want)
		}
	}
}

// writeMigrationWorkspace writes one declaration into a temporary Workspace
// and returns its root.
func writeMigrationWorkspace(t *testing.T, declaration string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte("workspace: migration_declaration_probe\nformatVersion: 1\nsources:\n  - databases\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A migration hangs off a database unit, so the fixture declares one.
	databaseDir := filepath.Join(root, "databases", "sales-core")
	if err := os.MkdirAll(databaseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(databaseDir, "database.tei"),
		[]byte("database sales_core {\n    kind relational\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "databases", "sales-core", "migrations", "20261208_001")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "migration.tei"), []byte(declaration), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// A plan the declaration grammar cannot carry is refused, and the refusal
// names what it cannot express. A plan rendered anyway would be a declaration
// a reader trusts and the database does not follow.
func TestARefusedPlanSaysWhatItCannotDeclare(t *testing.T) {
	for _, trial := range []struct {
		why        string
		definition migration.Definition
		want       string
	}{
		{
			why:        "no ID",
			definition: migration.Definition{Database: "sales_core", Recovery: migration.RecoveryForwardFix},
			want:       "has no ID",
		},
		{
			why:        "no database",
			definition: migration.Definition{ID: "m1", Recovery: migration.RecoveryForwardFix},
			want:       "names no database",
		},
		{
			why: "no recovery",
			definition: migration.Definition{ID: "m1", Database: "sales_core", Realizations: []migration.Realization{{
				Provider: environment.ProviderPostgres, Statements: []string{"SELECT 1"},
			}}},
			want: "declares recovery",
		},
		{
			why: "two realizations",
			definition: migration.Definition{ID: "m1", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
				Realizations: []migration.Realization{
					{Provider: environment.ProviderPostgres, Statements: []string{"SELECT 1"}},
					{Provider: environment.ProviderSQLite, Statements: []string{"SELECT 2"}},
				}},
			want: "carries 2 realizations",
		},
		{
			why:        "nothing to declare",
			definition: migration.Definition{ID: "m1", Database: "sales_core", Recovery: migration.RecoveryForwardFix},
			want:       "nothing to declare",
		},
		{
			why: "an ID the grammar cannot read",
			definition: migration.Definition{ID: "not a name", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
				Realizations: []migration.Realization{{Provider: environment.ProviderPostgres, Statements: []string{"SELECT 1"}}}},
			want: "not a name the declaration grammar can carry",
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			source, err := migration.RenderSource(trial.definition)
			if err == nil {
				t.Fatalf("%s was declared instead of refused:\n%s", trial.why, source)
			}
			if !strings.Contains(err.Error(), trial.want) {
				t.Fatalf("%s: the refusal does not say %q:\n%v", trial.why, trial.want, err)
			}
			if source != "" {
				t.Fatalf("%s: a refused plan still produced text:\n%s", trial.why, source)
			}
		})
	}
}

// The statements are carried verbatim, including a brace inside a string
// literal. The declaration's raw block reader is quote-aware, so a plan whose
// SQL contains '}' must still read back unchanged.
func TestADeclarationKeepsABraceInsideAStatement(t *testing.T) {
	definition := migration.Definition{
		ID:       "m_brace",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`UPDATE "public"."orders" SET "note" = 'a } brace' WHERE "id" = 1`},
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	loaded, err := workspace.Load(writeMigrationWorkspace(t, source))
	if err != nil {
		t.Fatalf("a statement carrying a brace did not load:\n%s\n%v", source, err)
	}
	var declared string
	for _, m := range loaded.World.Migrations {
		if m.ID != definition.ID {
			continue
		}
		for _, step := range m.Steps {
			if step.SQL != nil {
				declared = strings.TrimSpace(step.SQL.Source)
			}
		}
	}
	if declared != definition.Realizations[0].Statements[0] {
		t.Fatalf("the statement with a brace read back as %q, want %q", declared, definition.Realizations[0].Statements[0])
	}
}

// A plan whose data steps declare properties and whose verify steps declare an
// expectation must come back from RenderSource with those declarations intact.
// Dropping them would render a declaration a reader trusts that says less than
// the author stated: the idempotence claim, the batch limit, the reversibility,
// and the number a verify step is held to would all vanish.
func TestRenderSourceCarriesDeclarationsAndExpectations(t *testing.T) {
	definition := migration.Definition{
		ID:       "20261209_100",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{
				Kind: migration.StepData,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
				},
				Declarations: &migration.DataStepDeclarations{
					Idempotent: true, BatchLimit: 250, Reversible: true,
				},
			},
			{
				Kind: migration.StepVerify,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   "SELECT count(*) FROM public.orders WHERE note IS NULL",
				},
				Description: migration.DeclarationFromExpectedRows(0),
			},
		},
	}

	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	// The declaration tokens sit between the provider and the block.
	if !strings.Contains(source, "data sql postgres idempotent batch 250 reversible {") {
		t.Fatalf("rendered source lost the data declarations:\n%s", source)
	}
	// The verify expectation is rendered as the authored clause.
	if !strings.Contains(source, "verify sql postgres expect 0 {") {
		t.Fatalf("rendered source lost the verify expectation:\n%s", source)
	}

	// The rendered source parses back to the same declarations.
	parsed, err := syntax.NewParser(source).ParseMigration()
	if err != nil {
		t.Fatalf("re-parse the rendered source: %v\n%s", err, source)
	}
	if len(parsed.Steps) != 2 {
		t.Fatalf("parsed steps=%d, want 2", len(parsed.Steps))
	}
	dataDeclarations := parsed.Steps[0].Declarations
	if dataDeclarations == nil || !dataDeclarations.Idempotent || dataDeclarations.BatchLimit != 250 || !dataDeclarations.Reversible {
		t.Fatalf("round trip lost the data declarations: %+v", dataDeclarations)
	}
	expected, ok := migration.ParseExpectedRows(parsed.Steps[1].Description)
	if !ok || expected != 0 {
		t.Fatalf("round trip lost the verify expectation: %d ok=%v", expected, ok)
	}
}

// A version planned against an observation carries the observation's
// fingerprint as based-on, and reading the declaration back gives the same
// fingerprint: the apply compares the database with what the plan saw, so the
// value must survive the round trip unchanged.
func TestAPlannedVersionCarriesItsBasedOnThroughTheRoundTrip(t *testing.T) {
	definition := migration.Definition{
		ID:                       "sales_core_20261210_001",
		Database:                 "sales_core",
		Recovery:                 migration.RecoveryForwardFix,
		BasedOnActualFingerprint: "sha256:0f1e2d3c4b5a69788796a5b4c3d2e1f0",
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`CREATE TABLE "public"."based_probe" ("probe_id" text NOT NULL)`},
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(source, `based-on "sha256:0f1e2d3c4b5a69788796a5b4c3d2e1f0"`) {
		t.Fatalf("the declaration does not carry the based-on line:\n%s", source)
	}
	loaded, err := workspace.Load(writeMigrationWorkspace(t, source))
	if err != nil {
		t.Fatalf("the declaration does not load:\n%s\n%v", source, err)
	}
	var found *migration.Definition
	for i := range loaded.World.Migrations {
		if loaded.World.Migrations[i].ID == definition.ID {
			found = &loaded.World.Migrations[i]
		}
	}
	if found == nil {
		t.Fatalf("the loaded Workspace carries no migration %s", definition.ID)
	}
	if found.BasedOnActualFingerprint != definition.BasedOnActualFingerprint {
		t.Fatalf("based-on read back as %q, the plan holds %q",
			found.BasedOnActualFingerprint, definition.BasedOnActualFingerprint)
	}
}

// A model-first plan always ends with an instruction step: prose the caller
// must act on ("re-introspect and compare"), carrying no SQL. The declaration
// must keep it, or the declaration states less than the plan that produced it.
func TestAnInstructionStepSurvivesTheDeclaration(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_002",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`ALTER TABLE "public"."orders" ADD COLUMN "note" text`},
		}},
		Steps: []migration.Step{{
			Kind:        migration.StepInstruction,
			Description: "re-introspect database and compare with desired physical schema",
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render the plan as a declaration: %v", err)
	}
	if !strings.Contains(source, "    instruction {\n") {
		t.Fatalf("the declaration carries no instruction block:\n%s", source)
	}
	if !strings.Contains(source, "re-introspect database and compare with desired physical schema") {
		t.Fatalf("the instruction prose was dropped:\n%s", source)
	}
	if strings.Contains(source, "instruction sql") {
		t.Fatalf("an instruction was rendered as a SQL step:\n%s", source)
	}

	roundTripped, err := syntax.NewParser(source).ParseMigration()
	if err != nil {
		t.Fatalf("the declaration does not parse back: %v\n%s", err, source)
	}
	// The declaration carries the realization as a schema step and then the
	// instruction, so it holds one more step than the definition's own list.
	if len(roundTripped.Steps) != len(definition.Steps)+1 {
		t.Fatalf("the declaration carries %d step(s), the plan %d plus its realization:\n%s",
			len(roundTripped.Steps), len(definition.Steps), source)
	}
	if roundTripped.Steps[0].Kind != migration.StepSchema {
		t.Fatalf("the realization did not read back as a schema step: %q", roundTripped.Steps[0].Kind)
	}
	instruction := roundTripped.Steps[len(roundTripped.Steps)-1]
	if instruction.Kind != migration.StepInstruction {
		t.Fatalf("the last step reads back as %q, want instruction", instruction.Kind)
	}
	if instruction.SQL != nil {
		t.Fatalf("an instruction read back carrying SQL: %#v", instruction.SQL)
	}
	if instruction.Description != definition.Steps[0].Description {
		t.Fatalf("the prose reads back as %q, the plan holds %q",
			instruction.Description, definition.Steps[0].Description)
	}
}

// A brace inside the prose survives the same way a brace inside SQL does: the
// block reader counts nested braces and honours quotes.
func TestAnInstructionKeepsABraceInsideTheProse(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_003",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`SELECT 1`},
		}},
		Steps: []migration.Step{{
			Kind:        migration.StepInstruction,
			Description: `compare the "public"."orders" { column set } with the desired schema`,
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	roundTripped, err := syntax.NewParser(source).ParseMigration()
	if err != nil {
		t.Fatalf("the declaration does not parse back: %v\n%s", err, source)
	}
	if roundTripped.Steps[len(roundTripped.Steps)-1].Description != definition.Steps[0].Description {
		t.Fatalf("the prose reads back as %q, the plan holds %q",
			roundTripped.Steps[len(roundTripped.Steps)-1].Description, definition.Steps[0].Description)
	}
}

// An instruction with no prose is refused by name: rendering it would emit a
// block that says nothing.
func TestAnEmptyInstructionIsRefused(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_004",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`SELECT 1`},
		}},
		Steps: []migration.Step{{Kind: migration.StepInstruction, Description: "   "}},
	}
	source, err := migration.RenderSource(definition)
	if err == nil {
		t.Fatalf("an empty instruction was declared:\n%s", source)
	}
	if !strings.Contains(err.Error(), "instruction step with no prose") {
		t.Fatalf("the refusal does not name the empty instruction: %v", err)
	}
}

// Prose with an unpaired quote cannot be carried by the block reader, so the
// renderer refuses it by name instead of writing a declaration that does not
// read back.
func TestInstructionProseTheReaderCannotCarryIsRefused(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_005",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`SELECT 1`},
		}},
		Steps: []migration.Step{{
			Kind:        migration.StepInstruction,
			Description: "record the owner's decision",
		}},
	}
	source, err := migration.RenderSource(definition)
	if err == nil {
		t.Fatalf("prose with an unpaired quote was declared:\n%s", source)
	}
	if !strings.Contains(err.Error(), "quote") {
		t.Fatalf("the refusal does not name the open quote: %v", err)
	}
}

// A quoted phrase the reader can carry round-trips unchanged.
func TestInstructionProseWithBalancedQuotesRoundTrips(t *testing.T) {
	definition := migration.Definition{
		ID:       "sales_core_20261208_006",
		Database: "sales_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`SELECT 1`},
		}},
		Steps: []migration.Step{{
			Kind:        migration.StepInstruction,
			Description: `record the "owner decision" and compare "public"."orders"`,
		}},
	}
	source, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("balanced quotes were refused: %v", err)
	}
	roundTripped, err := syntax.NewParser(source).ParseMigration()
	if err != nil {
		t.Fatalf("the declaration does not parse back: %v\n%s", err, source)
	}
	if got := roundTripped.Steps[len(roundTripped.Steps)-1].Description; got != definition.Steps[0].Description {
		t.Fatalf("the prose reads back as %q, the plan holds %q", got, definition.Steps[0].Description)
	}
}
