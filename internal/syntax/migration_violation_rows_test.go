package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/syntax"
)

// A verify step can declare the violation-rows form instead of an expected
// count. The grammar keeps the two apart, so the SQL's meaning is stated once
// and never inferred: `expect <count>` compares a number, `violations` treats
// a returned row as the failure.
func TestParseMigrationKeepsAViolationRowsVerifyStep(t *testing.T) {
	src := `migration 20261201_002 {
        database sales_core
        recovery forward-fix
        schema sql postgres {
            CREATE TABLE public.orders (id text primary key, note text)
        }
        verify sql postgres violations {
            SELECT id FROM public.orders WHERE note IS NULL
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.Steps) != 2 {
		t.Fatalf("steps=%d", len(definition.Steps))
	}
	verify := definition.Steps[1]
	if verify.Kind != migration.StepVerify {
		t.Fatalf("kind=%q", verify.Kind)
	}
	if !migration.IsViolationRowsDeclaration(verify.Description) {
		t.Fatalf("declaration=%q, want the violation-rows form", verify.Description)
	}
	if _, ok := migration.ParseExpectedRows(verify.Description); ok {
		t.Fatal("a violations declaration was read as an expected count")
	}
	if err := migration.ValidateVerifySteps(definition); err != nil {
		t.Fatalf("a violations declaration was refused at validation: %v", err)
	}
	if err := migration.ValidatePostgresVerifySteps(definition); err != nil {
		t.Fatalf("a violations declaration was refused at the apply preflight: %v", err)
	}
}

// The two declarations are exclusive and neither is a synonym for the other:
// writing both is not a verify step the grammar accepts.
func TestParseMigrationRefusesBothVerifyDeclarations(t *testing.T) {
	src := `migration 20261201_003 {
        database sales_core
        recovery forward-fix
        verify sql postgres expect 0 violations {
            SELECT id FROM public.orders WHERE note IS NULL
        }
    }`
	_, err := syntax.NewParser(src).ParseMigration()
	if err == nil {
		t.Fatal("a verify step declaring both an expected count and violations parsed")
	}
	if !strings.Contains(err.Error(), "violations") {
		t.Fatalf("the refusal does not name the token it stopped at: %v", err)
	}
}

// A verify step that declares nothing stays refused: no default is inferred
// from an omitted declaration.
func TestParseMigrationRefusesAVerifyStepWithoutADeclaration(t *testing.T) {
	src := `migration 20261201_004 {
        database sales_core
        recovery forward-fix
        verify sql postgres {
            SELECT id FROM public.orders
        }
    }`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := migration.ValidateVerifySteps(definition); err == nil {
		t.Fatal("a verify step with no declaration passed validation")
	}
}
