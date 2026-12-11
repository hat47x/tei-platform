package migration_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// ApplyDeclaredSteps only forwards SQL to an executor; it has no query
// callback or history writer. ApplyDataSteps and the PostgreSQL CLI's
// ApplyDeclaredStepsInLockedTransaction both check declared counts.
// TestDeclaredVerifyBeforeRecording covers the latter with real PostgreSQL.
func TestDeclaredApplyRunsDataAndVerifyAlike(t *testing.T) {
	definition := migration.Definition{
		ID:       "20261209_001",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{Kind: migration.StepData, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
			}},
			{Kind: migration.StepVerify, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   "SELECT count(*) FROM public.orders WHERE note IS NULL",
			}},
		},
	}

	var run []string
	err := migration.ApplyDeclaredSteps(context.Background(), definition,
		func(_ context.Context, statements []string) error {
			run = append(run, statements...)
			return nil
		})
	if err != nil {
		t.Fatalf("declared apply: %v", err)
	}
	// Both blocks ran, in declaration order, as authored.
	if len(run) != 2 {
		t.Fatalf("declared apply ran %d block(s), want 2: %#v", len(run), run)
	}
	if !strings.Contains(run[0], "UPDATE public.orders") || !strings.Contains(run[1], "count(*)") {
		t.Fatalf("declared apply changed the authored order: %#v", run)
	}
}

func TestApplyDataStepsChecksTheExpectationDeclaredApplyDoesNot(t *testing.T) {
	definition := migration.Definition{
		ID:       "20261209_002",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{Kind: migration.StepVerify, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   "SELECT count(*) FROM public.orders WHERE note IS NULL",
			}, Description: migration.DeclarationFromExpectedRows(0)},
		},
	}

	// Declared apply is satisfied by running the query; it does not compare a
	// measured number, because it has no reader.
	declaredRan := false
	if err := migration.ApplyDeclaredSteps(context.Background(), definition,
		func(_ context.Context, statements []string) error {
			declaredRan = true
			return nil
		}); err != nil {
		t.Fatalf("declared apply: %v", err)
	}
	if !declaredRan {
		t.Fatal("declared apply did not run the verify SQL")
	}

	// ApplyDataSteps reads the measured number and compares it with the
	// declaration. Measured 2 against `expect 0` fails when the measured count is available.
	_, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		nil,
		func(context.Context, string) (int64, error) { return 2, nil })
	if err == nil {
		t.Fatal("ApplyDataSteps did not compare the measured number with the declared expectation")
	}
	if !strings.Contains(err.Error(), "measured 2") || !strings.Contains(err.Error(), "expected 0") {
		t.Fatalf("the failure does not state both numbers: %v", err)
	}
}

func TestMyDeclarationsSurviveOntoMainApplyPath(t *testing.T) {
	// The declaration properties are carried on the Step. Declared apply passes
	// the SQL through; it must not lose the step, and the step must still carry
	// the declarations for a caller that reads them afterwards.
	definition := migration.Definition{
		ID:       "20261209_003",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{
			Kind: migration.StepData,
			SQL:  &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "UPDATE t SET note = ''"},
			Declarations: &migration.DataStepDeclarations{
				Idempotent: true, BatchLimit: 250, Reversible: true,
			},
		}},
	}
	var ran []string
	if err := migration.ApplyDeclaredSteps(context.Background(), definition,
		func(_ context.Context, statements []string) error {
			ran = append(ran, statements...)
			return nil
		}); err != nil {
		t.Fatalf("declared apply with declarations: %v", err)
	}
	if len(ran) != 1 {
		t.Fatalf("declared apply ran %d block(s), want 1", len(ran))
	}
	// The Step object still carries the declarations after the apply path read
	// it, so a caller that reports what was declared can do so.
	if definition.Steps[0].Declarations == nil || definition.Steps[0].Declarations.BatchLimit != 250 {
		t.Fatalf("declarations were lost on the declared apply path: %+v", definition.Steps[0].Declarations)
	}
}
