package migration_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// The expectations below are written from the history contract, not from the
// implementation: a recorded application is handled by the declarations (skip
// when every data step declares idempotent, refuse when one does not), a
// diverged or failed record refuses whatever the declarations say, and a
// pending migration runs and is recorded.

type fakeGateway struct {
	snapshot migration.HistorySnapshot
	recorded []migration.AppliedMigration
	readErr  error
	recErr   error
}

func (g *fakeGateway) ReadMigrationHistory(context.Context) (migration.HistorySnapshot, error) {
	if g.readErr != nil {
		return migration.HistorySnapshot{}, g.readErr
	}
	return g.snapshot, nil
}

func (g *fakeGateway) RecordApplied(_ context.Context, entry migration.AppliedMigration) error {
	if g.recErr != nil {
		return g.recErr
	}
	g.recorded = append(g.recorded, entry)
	return nil
}

func historyDefinition(steps ...migration.Step) migration.Definition {
	return migration.Definition{
		ID:       "20261210_001",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps:    steps,
	}
}

func idempotentDataStep() migration.Step {
	return migration.Step{
		Kind: migration.StepData,
		SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres,
			Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
		},
		Declarations: &migration.DataStepDeclarations{Idempotent: true},
	}
}

func plainDataStep() migration.Step {
	return migration.Step{
		Kind: migration.StepData,
		SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres,
			Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
		},
	}
}

func pendingHistory() migration.HistorySnapshot {
	return migration.HistorySnapshot{Database: core.MustCanonicalID("sales_core"), Tool: migration.ToolNative}
}

func appliedHistory(t *testing.T, definition migration.Definition) migration.HistorySnapshot {
	t.Helper()
	checksum, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	return migration.HistorySnapshot{
		Database: definition.Database, Tool: migration.ToolNative,
		Entries: []migration.AppliedMigration{{
			Database: definition.Database, ID: definition.ID,
			State: migration.AppliedSucceeded, Checksum: checksum,
		}},
	}
}

func divergedHistory(t *testing.T, definition migration.Definition) migration.HistorySnapshot {
	t.Helper()
	return migration.HistorySnapshot{
		Database: definition.Database, Tool: migration.ToolNative,
		Entries: []migration.AppliedMigration{{
			Database: definition.Database, ID: definition.ID,
			State: migration.AppliedSucceeded, Checksum: "sha256:different-content",
		}},
	}
}

func TestPendingHistoryRunsStepsAndRecordsTheApplication(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(
		idempotentDataStep(),
		migration.Step{
			Kind:        migration.StepVerify,
			SQL:         &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "SELECT count(*) FROM public.orders WHERE note IS NULL"},
			Description: migration.DeclarationFromExpectedRows(0),
		},
	)
	gateway := &fakeGateway{snapshot: pendingHistory()}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{2}),
		func(context.Context, string) (int64, error) { return 0, nil })
	if err != nil {
		t.Fatalf("apply with history: %v", err)
	}
	if report.AlreadyApplied {
		t.Fatal("a pending migration reported already applied")
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 1 {
		t.Fatalf("report=%#v", report)
	}
	if len(gateway.recorded) != 1 {
		t.Fatalf("nothing was recorded: %#v", gateway.recorded)
	}
	entry := gateway.recorded[0]
	if entry.ID != definition.ID || entry.State != migration.AppliedSucceeded {
		t.Fatalf("recorded entry=%#v", entry)
	}
	// The record carries the checksum the repository computes, so a later run
	// can tell a re-run of the same content from a diverged one.
	want, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Checksum != want {
		t.Fatalf("recorded checksum=%q, want %q", entry.Checksum, want)
	}
}

func TestAlreadyAppliedWithIdempotentDeclarationIsSkipped(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(idempotentDataStep())
	gateway := &fakeGateway{snapshot: appliedHistory(t, definition)}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{0}), nil)
	if err != nil {
		t.Fatalf("apply with history: %v", err)
	}
	if !report.AlreadyApplied {
		t.Fatalf("a recorded idempotent migration was re-run: %#v", report)
	}
	if len(statements) != 0 {
		t.Fatalf("statements ran on a skipped run: %#v", statements)
	}
	// The skip is reported per step with the declaration it relied on.
	if len(report.Outcomes) != 1 || !report.Outcomes[0].AlreadyApplied {
		t.Fatalf("outcomes=%#v", report.Outcomes)
	}
	if len(gateway.recorded) != 0 {
		t.Fatalf("a skipped run recorded a second application: %#v", gateway.recorded)
	}
}

func TestAlreadyAppliedWithoutIdempotentDeclarationIsRefused(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(plainDataStep())
	gateway := &fakeGateway{snapshot: appliedHistory(t, definition)}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{0}), nil)
	if err == nil {
		t.Fatalf("a recorded migration without an idempotent declaration was re-run: %#v", report)
	}
	if len(statements) != 0 {
		t.Fatalf("statements ran before the refusal: %#v", statements)
	}
	if !strings.Contains(err.Error(), "idempotent") || !strings.Contains(err.Error(), "step 1") {
		t.Fatalf("the refusal does not name the missing declaration and the step: %v", err)
	}
}

func TestDivergedHistoryRefusesWhateverTheDeclarationsSay(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(idempotentDataStep())
	gateway := &fakeGateway{snapshot: divergedHistory(t, definition)}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{0}), nil)
	if err == nil {
		t.Fatalf("a diverged record was accepted: %#v", report)
	}
	if len(statements) != 0 {
		t.Fatalf("statements ran on a diverged record: %#v", statements)
	}
	if !strings.Contains(err.Error(), "different checksum") {
		t.Fatalf("the refusal does not name the divergence: %v", err)
	}
}

func TestFailedRecordIsNotRepeated(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(idempotentDataStep())
	checksum, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	gateway := &fakeGateway{snapshot: migration.HistorySnapshot{
		Database: definition.Database, Tool: migration.ToolNative,
		Entries: []migration.AppliedMigration{{
			Database: definition.Database, ID: definition.ID,
			State: migration.AppliedFailed, Checksum: checksum,
		}},
	}}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{0}), nil)
	if err == nil {
		t.Fatalf("a failed record was repeated: %#v", report)
	}
	if len(statements) != 0 {
		t.Fatalf("statements ran on a failed record: %#v", statements)
	}
	if !strings.Contains(err.Error(), "failed") {
		t.Fatalf("the refusal does not name the failure: %v", err)
	}
}

func TestVerifyFailureRecordsNothing(t *testing.T) {
	var statements []executedStatement
	definition := historyDefinition(
		plainDataStep(),
		migration.Step{
			Kind:        migration.StepVerify,
			SQL:         &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "SELECT count(*) FROM public.orders WHERE note IS NULL"},
			Description: migration.DeclarationFromExpectedRows(0),
		},
	)
	gateway := &fakeGateway{snapshot: pendingHistory()}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, recordingExecutor(&statements, []int64{1}),
		func(context.Context, string) (int64, error) { return 3, nil })
	if err == nil {
		t.Fatalf("a failing verify passed: %#v", report)
	}
	if len(gateway.recorded) != 0 {
		t.Fatalf("a failed run recorded an application: %#v", gateway.recorded)
	}
}

func TestVerifyOnlyMigrationAlreadyAppliedIsRefused(t *testing.T) {
	definition := historyDefinition(
		migration.Step{
			Kind:        migration.StepVerify,
			SQL:         &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "SELECT count(*) FROM public.orders"},
			Description: migration.DeclarationFromExpectedRows(0),
		},
	)
	gateway := &fakeGateway{snapshot: appliedHistory(t, definition)}

	report, err := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, nil,
		func(context.Context, string) (int64, error) {
			t.Fatal("a verify-only migration ran its query on an already-applied record")
			return 0, nil
		})
	if err == nil {
		t.Fatalf("a verify-only migration was re-run: %#v", report)
	}
	if len(report.Refused) != 1 || !strings.Contains(report.Refused[0].Reason, "no data step") {
		t.Fatalf("refused=%#v", report.Refused)
	}
}

func TestGatewayErrorsAreReportedNotSwallowed(t *testing.T) {
	readErr := context.DeadlineExceeded
	gateway := &fakeGateway{readErr: readErr}
	definition := historyDefinition(plainDataStep())

	_, readFailure := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		gateway, nil, nil)
	if readFailure == nil {
		t.Fatal("a history read failure was swallowed")
	}
	if !strings.Contains(readFailure.Error(), "read history") {
		t.Fatalf("err=%v", readFailure)
	}

	recErr := context.DeadlineExceeded
	recGateway := &fakeGateway{snapshot: pendingHistory(), recErr: recErr}
	_, recFailure := migration.ApplyDataStepsWithHistory(context.Background(), definition, environment.ProviderPostgres,
		recGateway, func(context.Context, string) (int64, error) { return 1, nil }, nil)
	if recFailure == nil {
		t.Fatal("a history record failure was swallowed")
	}
	if !strings.Contains(recFailure.Error(), "record history") {
		t.Fatalf("err=%v", recFailure)
	}
}
