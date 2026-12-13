package migration_test

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// An instruction step is prose the caller must act on, not SQL the boundary
// runs. The data-apply boundary has to treat it as a legitimate step rather
// than as a verify step with nothing to compare against.
func TestAnInstructionStepIsNotExecutedAsAStep(t *testing.T) {
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
		migration.Step{
			Kind:        migration.StepInstruction,
			Description: "re-introspect database and compare with desired physical schema",
		},
	)

	var statements []executedStatement
	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{2}), nil)
	if err != nil {
		t.Fatalf("an instruction step stopped the data apply: %v", err)
	}
	if len(statements) != 1 {
		t.Fatalf("the apply executed %d statement(s), want only the data step: %#v", len(statements), statements)
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 0 {
		t.Fatalf("an instruction was counted as an executed step: %#v", report)
	}
	if len(report.Outcomes) != 1 {
		t.Fatalf("an instruction was reported as an outcome: %#v", report.Outcomes)
	}
}

// The instruction's prose is part of the definition, so the fingerprint covers
// it: editing only the prose makes the version a different one. That is a
// deliberate decision — the version states something a person must do, and a
// database that recorded the old prose did not record the new one.
func TestAnInstructionProseIsPartOfTheFingerprint(t *testing.T) {
	build := func(prose string) migration.Definition {
		return migration.Definition{
			ID:       "20261203_010",
			Database: core.MustCanonicalID("sales_core"),
			Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{
				{Kind: migration.StepSchema, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "SELECT 1"}},
				{Kind: migration.StepInstruction, Description: prose},
			},
		}
	}
	before, err := migration.Fingerprint(build("re-introspect and compare"))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	after, err := migration.Fingerprint(build("re-introspect, compare, and record the owner's decision"))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if before == after {
		t.Fatalf("editing only the instruction prose left the fingerprint unchanged: %s", before)
	}
}
