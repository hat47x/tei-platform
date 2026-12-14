package migration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tei/internal/environment"
)

// HistoryGateway is the seam between the staged data/verify apply boundary and
// the migration history store. The real implementation reads and writes the
// database record through ReadHistoryFromDatabase, EnsureHistoryTable and
// RecordAppliedMigration; tests supply a fake.
//
// The gateway exists so the boundary keeps its own shape: it never opens a
// transaction itself, and it never decides when the history table exists —
// the caller's transaction and the store's DDL guard stay outside.
type HistoryGateway interface {
	// ReadMigrationHistory returns the history recorded for the definition's
	// database. A database with no record yet returns an empty snapshot, not
	// an error.
	ReadMigrationHistory(ctx context.Context) (HistorySnapshot, error)
	// RecordApplied writes one applied record. It is called at most once, and
	// only after every data step ran and every verify step passed.
	RecordApplied(ctx context.Context, entry AppliedMigration) error
}

// ApplyDataStepsWithHistory runs the data and verify steps of one Definition
// and records the application in the migration history, so a re-run sees what
// already ran instead of guessing.
//
// It answers the gap between the two apply paths this package carries:
// ApplyDeclaredSteps runs a declaration's SQL in one transaction and records
// history, while ApplyDataSteps checks verify expectations but records nothing.
// This function is the staged path that does both, in this order:
//
//  1. read the history and place the Definition with DeclaredMigrationState;
//  2. a recorded application is handled by the declarations, not guessed:
//     every data step declaring idempotent lets the run be skipped with a
//     report, any data step without the declaration refuses the re-run;
//  3. a diverged or failed record refuses the run whatever the declarations
//     say, because a checksum that differs from the repository covers no
//     idempotence claim and a failed application must be recovered, not
//     repeated;
//  4. the data steps run statement by statement and the verify steps are
//     checked against their declared expectations (the same behaviour as
//     ApplyDataSteps);
//  5. only after every step succeeded is the application recorded, with the
//     checksum the repository computes for this Definition.
//
// The record is written through the gateway, which the caller binds to its own
// transaction: this function never opens one, because a data write and its
// history record must commit together or not at all.
func ApplyDataStepsWithHistory(ctx context.Context, definition Definition, provider environment.DatabaseProvider, gateway HistoryGateway, execute MigrationStatementExecutor, query MigrationQueryFunc) (DataApplyReport, error) {
	if gateway == nil {
		return DataApplyReport{}, fmt.Errorf("migration history gateway is nil")
	}
	snapshot, err := gateway.ReadMigrationHistory(ctx)
	if err != nil {
		return DataApplyReport{}, fmt.Errorf("migration %s read history: %w", definition.ID, err)
	}
	state, err := DeclaredMigrationState(definition.Database, []Definition{definition}, snapshot, definition.ID)
	if err != nil {
		return DataApplyReport{}, fmt.Errorf("migration %s compare history: %w", definition.ID, err)
	}

	report := DataApplyReport{Database: string(definition.Database)}
	switch state.State {
	case RepoApplied:
		skipped, refusal := handleAlreadyApplied(definition, state)
		if refusal != "" {
			report.Refused = append(report.Refused, DataStepRefusal{Step: 0, Kind: StepData, Reason: refusal})
			return report, fmt.Errorf("migration %s: %s", definition.ID, refusal)
		}
		report.AlreadyApplied = true
		report.Outcomes = append(report.Outcomes, skipped...)
		return report, nil
	case RepoDiverged:
		reason := fmt.Sprintf("the history records migration %s with a different checksum (%s vs %s); an idempotent claim covers one content, not every content",
			definition.ID, state.AppliedChecksum, state.RepositoryChecksum)
		report.Refused = append(report.Refused, DataStepRefusal{Step: 0, Kind: StepData, Reason: reason})
		return report, fmt.Errorf("migration %s: %s", definition.ID, reason)
	case RepoFailed:
		reason := fmt.Sprintf("the history records migration %s as failed on %s; recover the failed application instead of repeating it",
			definition.ID, firstHistoryTime(state))
		report.Refused = append(report.Refused, DataStepRefusal{Step: 0, Kind: StepData, Reason: reason})
		return report, fmt.Errorf("migration %s: %s", definition.ID, reason)
	case RepoPending, RepoOrphanApplied:
		// Pending is the normal first run. An orphan record means the history
		// knows this ID without this repository defining it, which cannot
		// happen for a Definition the caller holds; run and record.
	}

	report, err = runSteps(ctx, definition, provider, execute, query)
	if err != nil {
		return report, err
	}

	entry, err := NewAppliedEntry(definition.Database, definition, time.Now())
	if err != nil {
		return report, fmt.Errorf("migration %s build history entry: %w", definition.ID, err)
	}
	if err := gateway.RecordApplied(ctx, entry); err != nil {
		return report, fmt.Errorf("migration %s record history: %w", definition.ID, err)
	}
	return report, nil
}

// handleAlreadyApplied decides what a recorded application means for this run.
// It returns the skip outcomes and an empty refusal when every data step
// declares idempotent, and a refusal sentence when any data step does not.
// Verify steps need no declaration: their expectation was checked when the
// migration first ran, and re-running a check is safe by construction.
func handleAlreadyApplied(definition Definition, state HistoryComparisonEntry) ([]DataStepOutcome, string) {
	var outcomes []DataStepOutcome
	var missing []string
	for i, step := range definition.Steps {
		if step.Kind != StepData {
			continue
		}
		if step.Declarations != nil && step.Declarations.Idempotent {
			outcomes = append(outcomes, DataStepOutcome{
				Step:           i + 1,
				Kind:           StepData,
				Description:    step.Description,
				Declarations:   *step.Declarations,
				AlreadyApplied: true,
			})
			continue
		}
		missing = append(missing, fmt.Sprintf("step %d", i+1))
	}
	if len(missing) > 0 {
		return nil, fmt.Sprintf("the history records migration %s as applied on %s, and data %s carry no idempotent declaration; repeating an unqualified write is refused",
			definition.ID, firstHistoryTime(state), strings.Join(missing, ", "))
	}
	if len(outcomes) == 0 && !hasDataStep(definition) {
		// A migration with no data steps (verify only) that is already applied:
		// nothing to skip, and re-checking expectations against rows that the
		// first run already satisfied can only fail if the rows moved. Refuse
		// with the same sentence, naming that there is nothing to repeat.
		return nil, fmt.Sprintf("the history records migration %s as applied on %s and it carries no data step to repeat",
			definition.ID, firstHistoryTime(state))
	}
	return outcomes, ""
}

func hasDataStep(definition Definition) bool {
	for _, step := range definition.Steps {
		if step.Kind == StepData {
			return true
		}
	}
	return false
}

func firstHistoryTime(state HistoryComparisonEntry) string {
	if strings.TrimSpace(state.AppliedAt) != "" {
		return strings.TrimSpace(state.AppliedAt)
	}
	return "an unrecorded time"
}

// runSteps is the step-running half shared by ApplyDataSteps and
// ApplyDataStepsWithHistory. It runs data steps statement by statement and
// checks verify steps against their declared expectations, reporting what ran
// and what was refused. It records nothing.
func runSteps(ctx context.Context, definition Definition, provider environment.DatabaseProvider, execute MigrationStatementExecutor, query MigrationQueryFunc) (DataApplyReport, error) {
	report := DataApplyReport{Database: string(definition.Database)}

	dataSteps := 0
	for _, step := range definition.Steps {
		switch step.Kind {
		case StepData:
			dataSteps++
		case StepVerify:
		}
	}
	if dataSteps == 0 && !hasVerifyStep(definition) {
		return report, nil
	}

	for i, step := range definition.Steps {
		switch step.Kind {
		case StepData:
			outcome, err := runDataStep(ctx, i+1, step, provider, execute)
			if err != nil {
				report.Refused = append(report.Refused, DataStepRefusal{Step: i + 1, Kind: step.Kind, Reason: err.Error()})
				return report, fmt.Errorf("migration %s data step %d: %w", definition.ID, i+1, err)
			}
			report.Outcomes = append(report.Outcomes, outcome)
			report.DataStepsRun++
		case StepVerify:
			outcome, err := checkVerifyStep(ctx, i+1, step, provider, query)
			if err != nil {
				report.Refused = append(report.Refused, DataStepRefusal{Step: i + 1, Kind: step.Kind, Reason: err.Error()})
				return report, fmt.Errorf("migration %s verify step %d: %w", definition.ID, i+1, err)
			}
			if !outcome.Satisfied {
				report.Outcomes = append(report.Outcomes, outcome)
				report.VerifyStepsRun++
				if IsViolationRowsDeclaration(step.Description) {
					return report, fmt.Errorf("migration %s verify step %d: the violations query returned %d row(s), which the declaration treats as a violation", definition.ID, i+1, outcome.Measured)
				}
				return report, fmt.Errorf("migration %s verify step %d: measured %d, expected %d", definition.ID, i+1, outcome.Measured, expectedCount(step))
			}
			report.Outcomes = append(report.Outcomes, outcome)
			report.VerifyStepsRun++
		}
	}
	return report, nil
}
