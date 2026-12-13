package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/syntax"
)

// The grammar for a data migration step is written here, not read from the
// implementation: a schema step is unchanged, a data step keeps its SQL, and a
// verify step must declare the number it expects so the check has something to
// compare against.
func TestParseMigrationKeepsDataAndVerifySteps(t *testing.T) {
	src := `migration 20261201_001 {
        database sales_core
        recovery forward-fix
        schema sql postgres {
            ALTER TABLE public.orders ADD COLUMN note text
        }
        data sql postgres {
            UPDATE public.orders SET note = '' WHERE note IS NULL;
            UPDATE public.orders SET note = trim(note)
        }
        verify sql postgres expect 0 {
            SELECT count(*) FROM public.orders WHERE note IS NULL
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if definition.ID != "20261201_001" {
		t.Fatalf("id=%q", definition.ID)
	}
	if definition.Database != "sales_core" {
		t.Fatalf("database=%q", definition.Database)
	}
	if definition.Recovery != migration.RecoveryForwardFix {
		t.Fatalf("recovery=%q", definition.Recovery)
	}
	if len(definition.Steps) != 3 {
		t.Fatalf("steps=%d: %#v", len(definition.Steps), definition.Steps)
	}

	wantKinds := []migration.StepKind{migration.StepSchema, migration.StepData, migration.StepVerify}
	for i, want := range wantKinds {
		if definition.Steps[i].Kind != want {
			t.Fatalf("step %d kind=%q, want %q", i+1, definition.Steps[i].Kind, want)
		}
		if definition.Steps[i].SQL == nil {
			t.Fatalf("step %d has no sql", i+1)
		}
		if definition.Steps[i].SQL.Provider != environment.ProviderPostgres {
			t.Fatalf("step %d provider=%q", i+1, definition.Steps[i].SQL.Provider)
		}
	}

	// The data step keeps both statements, separated by the semicolon the
	// author wrote; the parse does not re-order or re-join them.
	dataSQL := definition.Steps[1].SQL.Source
	for _, fragment := range []string{
		"UPDATE public.orders SET note = '' WHERE note IS NULL",
		"UPDATE public.orders SET note = trim(note)",
	} {
		if !strings.Contains(dataSQL, fragment) {
			t.Fatalf("data step lost %q:\n%s", fragment, dataSQL)
		}
	}

	// The verify step's declared expectation is stored where the apply
	// boundary reads it.
	expected, ok := migration.ParseExpectedRows(definition.Steps[2].Description)
	if !ok || expected != 0 {
		t.Fatalf("verify expectation=%d ok=%v description=%q", expected, ok, definition.Steps[2].Description)
	}
	if err := migration.ValidateVerifySteps(definition); err != nil {
		t.Fatalf("a declared expectation must validate: %v", err)
	}
}

// A verify step without an expectation still parses: every Source written
// before the clause existed keeps loading. It is refused where it would be
// checked, not at parse time, so a Workspace is not broken by a check that has
// not run.
func TestParseMigrationKeepsVerifyWithoutExpectationButValidationRefusesIt(t *testing.T) {
	src := `migration 20261201_002 {
        database sales_core
        verify sql postgres {
            SELECT count(*) FROM public.orders
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("a pre-existing verify step stopped parsing: %v", err)
	}
	if len(definition.Steps) != 1 || definition.Steps[0].Kind != migration.StepVerify {
		t.Fatalf("steps=%#v", definition.Steps)
	}
	if _, ok := migration.ParseExpectedRows(definition.Steps[0].Description); ok {
		t.Fatal("a verify step with no expectation produced one")
	}
	err = migration.ValidateVerifySteps(definition)
	if err == nil {
		t.Fatal("a verify step with no declared count validated")
	}
	if !strings.Contains(err.Error(), "expect") {
		t.Fatalf("the refusal does not say how to declare it: %v", err)
	}
}

// A data step needs no expectation: the number of rows it writes is a
// measurement, not a contract.
func TestParseMigrationAcceptsDataWithoutExpectation(t *testing.T) {
	src := `migration 20261201_003 {
        database sales_core
        data sql postgres {
            DELETE FROM public.orders WHERE order_id IS NULL
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.Steps) != 1 || definition.Steps[0].Kind != migration.StepData {
		t.Fatalf("steps=%#v", definition.Steps)
	}
	if err := migration.ValidateVerifySteps(definition); err != nil {
		t.Fatalf("a migration without verify steps must validate: %v", err)
	}
}

// The stored declaration and the authored form are one grammar: whatever
// FormatExpectedRows writes, ParseExpectedRows reads.
func TestExpectedRowsDeclarationRoundTrips(t *testing.T) {
	for _, count := range []int64{0, 1, 42, 1000} {
		declaration := migration.DeclarationFromExpectedRows(count)
		read, ok := migration.ParseExpectedRows(declaration)
		if !ok || read != count {
			t.Fatalf("count %d round-tripped to %d ok=%v (declaration %q)", count, read, ok, declaration)
		}
	}
	// The count token an author writes is accepted by the same function the
	// parser calls, so the two spellings stay one grammar.
	for _, token := range []string{"0", "1", "42"} {
		declaration, err := migration.ExpectedRowsDeclaration(token)
		if err != nil {
			t.Fatalf("token %q: %v", token, err)
		}
		if _, ok := migration.ParseExpectedRows(declaration); !ok {
			t.Fatalf("token %q produced declaration %q that ParseExpectedRows rejects", token, declaration)
		}
	}
	for _, bad := range []string{"", "expect", "expect -1", "expect not-a-number", "0"} {
		if _, ok := migration.ParseExpectedRows(bad); ok {
			t.Errorf("ParseExpectedRows accepted %q", bad)
		}
	}
	for _, bad := range []string{"", "expect 0", "-1", "abc"} {
		if _, err := migration.ExpectedRowsDeclaration(bad); err == nil {
			t.Errorf("ExpectedRowsDeclaration accepted %q", bad)
		}
	}
}

// A data step may declare how its write behaves after the provider. The
// declarations are optional and each may appear at most once; the parsed
// values are carried on the Step for the apply boundary to report.
func TestParseMigrationReadsDataStepDeclarations(t *testing.T) {
	src := `migration 20261207_010 {
        database sales_core
        recovery forward-fix
        data sql postgres idempotent batch 500 reversible {
            UPDATE public.orders SET note = '' WHERE note IS NULL
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.Steps) != 1 {
		t.Fatalf("steps=%d", len(definition.Steps))
	}
	declared := definition.Steps[0].Declarations
	if declared == nil {
		t.Fatal("a declared step carried no declarations")
	}
	if !declared.Idempotent || declared.BatchLimit != 500 || !declared.Reversible {
		t.Fatalf("declarations=%+v", declared)
	}
	// The SQL block is still read whole, including a semicolon the
	// declaration must not swallow.
	if !strings.Contains(definition.Steps[0].SQL.Source, "UPDATE public.orders") {
		t.Fatalf("sql=%q", definition.Steps[0].SQL.Source)
	}

	// A step with no declaration parses as before.
	plain := `migration 20261207_011 {
        database sales_core
        data sql postgres {
            DELETE FROM public.orders WHERE order_id IS NULL
        }
    }`
	definition, err = syntax.NewParser(plain).ParseMigration()
	if err != nil {
		t.Fatalf("parse plain: %v", err)
	}
	if definition.Steps[0].Declarations != nil {
		t.Fatalf("an undeclared step produced declarations: %+v", *definition.Steps[0].Declarations)
	}
}

// An unknown declaration word is refused with the word itself, so the author
// sees what the parser stopped at.
func TestParseMigrationRefusesAnUnknownDataDeclaration(t *testing.T) {
	src := `migration 20261207_012 {
        database sales_core
        data sql postgres eventually {
            UPDATE public.orders SET note = ''
        }
    }`
	_, err := syntax.NewParser(src).ParseMigration()
	if err == nil {
		t.Fatal("an unknown declaration word was accepted")
	}
	if !strings.Contains(err.Error(), "eventually") {
		t.Fatalf("the refusal does not name the word: %v", err)
	}
}

// A person can write an instruction step by hand: prose the caller must act on,
// carrying no provider and no SQL. The grammar reads it as an instruction step,
// not as a schema step that lost its SQL.
func TestParseMigrationKeepsAHandWrittenInstruction(t *testing.T) {
	src := `migration 20261213_010 {
        database sales_core
        recovery forward-fix
        schema sql postgres {
            CREATE TABLE "public"."probe" ("id" text NOT NULL)
        }
        instruction {
            re-introspect database and compare with desired physical schema
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.Steps) != 2 {
		t.Fatalf("steps=%d, want schema and instruction", len(definition.Steps))
	}
	instruction := definition.Steps[1]
	if instruction.Kind != migration.StepInstruction {
		t.Fatalf("step 2 kind=%q, want instruction", instruction.Kind)
	}
	if instruction.SQL != nil {
		t.Fatalf("an instruction parsed carrying SQL: %#v", instruction.SQL)
	}
	if instruction.Description != "re-introspect database and compare with desired physical schema" {
		t.Fatalf("the prose reads back as %q", instruction.Description)
	}
}

// An instruction block with no prose is a step that says nothing; the parser
// carries it as empty rather than inventing text, and the declaration renderer
// refuses it by name.
func TestParseMigrationKeepsAnEmptyInstructionEmpty(t *testing.T) {
	src := `migration 20261213_011 {
        database sales_core
        recovery forward-fix
        instruction {
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.Steps) != 1 || definition.Steps[0].Kind != migration.StepInstruction {
		t.Fatalf("steps=%#v", definition.Steps)
	}
	if definition.Steps[0].Description != "" {
		t.Fatalf("an empty instruction carries prose %q", definition.Steps[0].Description)
	}
}
