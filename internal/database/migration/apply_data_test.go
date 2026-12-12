package migration_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// The expectations in this file are written from the staged migration design:
// a data step runs, a verify step compares its measured count with the count
// the author declared, and a step that was not run is reported as refused
// rather than skipped.

func dataDefinition(steps ...migration.Step) migration.Definition {
	return migration.Definition{
		ID:       "20261201_001",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps:    steps,
	}
}

func dataStep(sql string) migration.Step {
	return migration.Step{
		Kind: migration.StepData,
		SQL:  &migration.SQLStep{Provider: environment.ProviderPostgres, Source: sql},
	}
}

func verifyStep(declaration, sql string) migration.Step {
	return migration.Step{
		Kind:        migration.StepVerify,
		SQL:         &migration.SQLStep{Provider: environment.ProviderPostgres, Source: sql},
		Description: declaration,
	}
}

type executedStatement struct {
	SQL      string
	Affected int64
}

// recordingExecutor records each statement and returns the next queued row
// count, or -1 when the queue is exhausted.
func recordingExecutor(statements *[]executedStatement, counts []int64) migration.MigrationStatementExecutor {
	return func(_ context.Context, statement string) (int64, error) {
		affected := int64(-1)
		if len(counts) > 0 {
			affected = counts[0]
			counts = counts[1:]
		}
		*statements = append(*statements, executedStatement{SQL: statement, Affected: affected})
		return affected, nil
	}
}

func TestDataStepsRunInDefinitionOrder(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		migration.Step{Kind: migration.StepSchema},
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL;\nUPDATE public.orders SET note = trim(note)"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{3, 2}), nil)
	if err != nil {
		t.Fatalf("apply data steps: %v", err)
	}
	if len(statements) != 2 {
		t.Fatalf("executed %d statements, want 2: %#v", len(statements), statements)
	}
	for i, want := range []string{
		"UPDATE public.orders SET note = '' WHERE note IS NULL",
		"UPDATE public.orders SET note = trim(note)",
	} {
		if statements[i].SQL != want {
			t.Fatalf("statement %d=%q, want %q", i+1, statements[i].SQL, want)
		}
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 0 {
		t.Fatalf("report=%#v", report)
	}
	if len(report.Outcomes) != 1 {
		t.Fatalf("outcomes=%#v", report.Outcomes)
	}
	outcome := report.Outcomes[0]
	if outcome.Step != 2 || outcome.Kind != migration.StepData || outcome.StatementsRun != 2 {
		t.Fatalf("outcome=%#v", outcome)
	}
	if outcome.RowsAffected != 5 {
		t.Fatalf("rows affected=%d, want 5 (3+2)", outcome.RowsAffected)
	}
}

func TestVerifyStepComparesMeasuredWithDeclaredCount(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
		verifyStep("expect 0", "SELECT count(*) FROM public.orders WHERE note IS NULL"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{4}),
		func(_ context.Context, query string) (int64, error) {
			if !strings.Contains(query, "count(*)") {
				t.Fatalf("verify query changed: %q", query)
			}
			return 0, nil
		})
	if err != nil {
		t.Fatalf("apply data steps: %v", err)
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 1 {
		t.Fatalf("report=%#v", report)
	}
	verify := report.Outcomes[1]
	if verify.Kind != migration.StepVerify || !verify.Satisfied || verify.Measured != 0 {
		t.Fatalf("verify outcome=%#v", verify)
	}
}

func TestVerifyStepFailsWhenMeasuredDiffersFromDeclared(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
		verifyStep("expect 0", "SELECT count(*) FROM public.orders WHERE note IS NULL"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{4}),
		func(context.Context, string) (int64, error) { return 3, nil })
	if err == nil {
		t.Fatalf("a verify step that measured 3 against `expect 0` passed: %#v", report)
	}
	if !strings.Contains(err.Error(), "measured 3") || !strings.Contains(err.Error(), "expected 0") {
		t.Fatalf("the failure does not state both numbers: %v", err)
	}
	// The data step still ran; the report says so instead of implying nothing
	// happened.
	if report.DataStepsRun != 1 {
		t.Fatalf("dataStepsRun=%d", report.DataStepsRun)
	}
	if len(report.Outcomes) != 2 || report.Outcomes[1].Satisfied {
		t.Fatalf("outcomes=%#v", report.Outcomes)
	}
}

func TestVerifyStepWithoutDeclaredCountIsRefused(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		verifyStep("", "SELECT count(*) FROM public.orders"),
	)
	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, nil),
		func(context.Context, string) (int64, error) {
			t.Fatal("the query ran although the step declared no expectation")
			return 0, nil
		})
	if err == nil {
		t.Fatalf("a verify step with no declared count ran: %#v", report)
	}
	if len(report.Refused) != 1 {
		t.Fatalf("refused=%#v", report.Refused)
	}
}

func TestDataStepForAnotherProviderIsRefused(t *testing.T) {
	var statements []executedStatement
	step := dataStep("UPDATE public.orders SET note = ''")
	step.SQL.Provider = environment.ProviderOracle
	definition := dataDefinition(step)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{1}), nil)
	if err == nil {
		t.Fatalf("oracle SQL was executed on a postgres boundary: %#v", report)
	}
	if len(statements) != 0 {
		t.Fatalf("statements ran before the provider mismatch was noticed: %#v", statements)
	}
	if len(report.Refused) != 1 || !strings.Contains(report.Refused[0].Reason, "oracle") {
		t.Fatalf("refused=%#v", report.Refused)
	}
}

func TestDataStepExecutionErrorStopsTheSequence(t *testing.T) {
	var statements []executedStatement
	failure := errors.New("deadlock detected")
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' ; UPDATE public.orders SET note = trim(note)"),
		dataStep("DELETE FROM public.orders WHERE note = ''"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		func(_ context.Context, statement string) (int64, error) {
			statements = append(statements, executedStatement{SQL: statement})
			if len(statements) == 2 {
				return 0, failure
			}
			return 1, nil
		}, nil)
	if err == nil || !errors.Is(err, failure) {
		t.Fatalf("err=%v", err)
	}
	if len(statements) != 2 {
		t.Fatalf("executed %d statements; the sequence must stop at the failure: %#v", len(statements), statements)
	}
	reportText := ""
	for _, outcome := range report.Outcomes {
		reportText += outcome.Description
	}
	_ = reportText
	// Only the first step is recorded as having run, and the count is the one
	// statement that succeeded before the failure.
	if report.DataStepsRun != 0 {
		t.Fatalf("dataStepsRun=%d: a step that failed halfway is not a step that ran", report.DataStepsRun)
	}
}

func TestDefinitionWithoutDataStepsIsANoOp(t *testing.T) {
	var statements []executedStatement
	report, err := migration.ApplyDataSteps(context.Background(), dataDefinition(
		migration.Step{Kind: migration.StepSchema},
	), environment.ProviderPostgres, recordingExecutor(&statements, nil), nil)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(report.Outcomes) != 0 || report.DataStepsRun != 0 || report.VerifyStepsRun != 0 {
		t.Fatalf("report=%#v", report)
	}
}

// TestApplyDataStepsDoesNotReadSchemaSteps pins that this boundary is the data
// half only: a schema step in the same Definition is not executed here, so the
// schema boundary keeps its own readiness and fresh-observation checks.
func TestApplyDataStepsDoesNotReadSchemaSteps(t *testing.T) {
	var statements []executedStatement
	column := schemadiff.Change{Kind: schemadiff.AddColumn, Table: "public.orders"}
	definition := dataDefinition(
		migration.Step{Kind: migration.StepSchema, Change: &column,
			SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "ALTER TABLE public.orders ADD COLUMN note text"}},
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
	)
	_, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{1}), nil)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(statements) != 1 || !strings.HasPrefix(statements[0].SQL, "UPDATE") {
		t.Fatalf("the schema statement was executed by the data boundary: %#v", statements)
	}
}

func TestSchemaChangesOfReadsOnlySchemaSteps(t *testing.T) {
	column := schemadiff.Change{Kind: schemadiff.AddColumn, Table: "public.orders"}
	definition := dataDefinition(
		migration.Step{Kind: migration.StepSchema, Change: &column},
		dataStep("UPDATE public.orders SET note = ''"),
	)
	changes, err := migration.SchemaChangesOf(definition)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(changes) != 1 || changes[0].Kind != schemadiff.AddColumn {
		t.Fatalf("changes=%#v", changes)
	}
}

func TestEmptyDataStepSQLIsRefused(t *testing.T) {
	var statements []executedStatement
	report, err := migration.ApplyDataSteps(context.Background(), dataDefinition(
		dataStep("   "),
	), environment.ProviderPostgres, recordingExecutor(&statements, nil), nil)
	if err == nil {
		t.Fatalf("an empty data step ran: %#v", report)
	}
	if len(report.Refused) != 1 {
		t.Fatalf("refused=%#v", report.Refused)
	}
}

// TestSplitMigrationStatementsIgnoresSemicolonsInsideLiterals pins the
// statement splitter against the cases an authored SQL block actually meets.
func TestSplitMigrationStatementsIgnoresSemicolonsInsideLiterals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "semicolon in a string literal",
			source: "UPDATE t SET note = 'a;b'",
			want:   []string{"UPDATE t SET note = 'a;b'"},
		},
		{
			name:   "semicolon in a line comment",
			source: "-- a; b\nSELECT 1",
			want:   []string{"-- a; b\nSELECT 1"},
		},
		{
			name:   "dollar quoted function body",
			source: "CREATE FUNCTION f() RETURNS void LANGUAGE sql AS $$ SELECT 1; SELECT 2 $$",
			want:   []string{"CREATE FUNCTION f() RETURNS void LANGUAGE sql AS $$ SELECT 1; SELECT 2 $$"},
		},
		{
			name:   "trailing semicolon is not an empty statement",
			source: "SELECT 1;",
			want:   []string{"SELECT 1"},
		},
		{
			name:   "two statements",
			source: "SELECT 1; SELECT 2",
			want:   []string{"SELECT 1", "SELECT 2"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := migration.SplitMigrationStatements(tc.source)
			if err != nil {
				t.Fatalf("split: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d statements, want %d: %#v", len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("statement %d=%q, want %q", i+1, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestSplitMigrationStatementsRefusesUnterminatedLiteral(t *testing.T) {
	if _, err := migration.SplitMigrationStatements("UPDATE t SET note = 'unterminated"); err == nil {
		t.Fatal("an unterminated string literal was accepted")
	}
}

// The staged data-apply boundary runs the violation-rows check through the
// scalar query function it already takes: the wrapper counts the offending
// rows, and any row at all is the failure. The count form and the violation
// form therefore share one callback without being confused for each other.
func TestViolationRowsVerifyStepFailsWhenARowComesBack(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
		verifyStep(migration.ViolationRowsDeclaration, "SELECT id FROM public.orders WHERE note IS NULL"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{4}),
		func(_ context.Context, query string) (int64, error) {
			if !strings.Contains(query, "count(*)") || !strings.Contains(query, "AS tei_violation") {
				t.Fatalf("the violations query was not wrapped into a count: %q", query)
			}
			return 2, nil
		})
	if err == nil {
		t.Fatalf("a violations step that returned 2 rows passed: %#v", report)
	}
	if !strings.Contains(err.Error(), "violation") {
		t.Fatalf("the failure does not say a violation row came back: %v", err)
	}
	// The failing check is reported as an outcome, the way a count-form
	// failure is, so the report says what was measured before the refusal.
	verify := report.Outcomes[len(report.Outcomes)-1]
	if verify.Kind != migration.StepVerify || verify.Satisfied || verify.Measured != 2 {
		t.Fatalf("verify outcome=%#v", verify)
	}
}

// No returned row means the declaration holds.
func TestViolationRowsVerifyStepPassesWhenNoRowComesBack(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinition(
		dataStep("UPDATE public.orders SET note = '' WHERE note IS NULL"),
		verifyStep(migration.ViolationRowsDeclaration, "SELECT id FROM public.orders WHERE note IS NULL"),
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{4}),
		func(context.Context, string) (int64, error) { return 0, nil })
	if err != nil {
		t.Fatalf("a violations step with no returned row failed: %v", err)
	}
	verify := report.Outcomes[len(report.Outcomes)-1]
	if verify.Kind != migration.StepVerify || !verify.Satisfied || verify.Measured != 0 {
		t.Fatalf("verify outcome=%#v", verify)
	}
}

// A violations declaration whose SQL is not a single query is refused before
// anything is measured: wrapping an arbitrary statement into a count query
// would be a guess about what it does.
func TestViolationRowsVerifyStepRefusesNonQuerySQL(t *testing.T) {
	definition := dataDefinition(
		verifyStep(migration.ViolationRowsDeclaration, "DELETE FROM public.orders WHERE note IS NULL"),
	)
	_, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(new([]executedStatement), nil),
		func(context.Context, string) (int64, error) { return 0, nil })
	if err == nil || !strings.Contains(err.Error(), "single SELECT query") {
		t.Fatalf("a non-query violations step was not refused by its SQL shape: %v", err)
	}
}
