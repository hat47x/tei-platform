package migration

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// ModelComparison is what a plan made right after an apply would say: the
// database is what the model states when no statement is left (ADR-0049,
// decision 2). What the catalog does not report, such as a CHECK constraint or a
// trigger, does not show here.
type ModelComparison struct {
	// Pending names the declared versions that have not run. While there is one the
	// model may be ahead of the database, so nothing is compared.
	Pending []string `json:"pending,omitempty"`
	// Statements are what a plan made now would still write.
	Statements []string `json:"statements,omitempty"`
	// Kept and NotCompared are reported and are not a difference, as in a plan.
	Kept        []string                      `json:"kept,omitempty"`
	NotCompared []schemadiff.UndeclaredAction `json:"notCompared,omitempty"`
}

// CompareWithModel compares the database with the model once every declared
// version has run. It may run on another connection than the apply did, so the
// database it reaches must hold recorded, the history row that apply wrote: one
// where the same version ran separately has a row of its own.
func CompareWithModel(ctx context.Context, conn *sql.DB, expectedDatabase string, database core.CanonicalID, recorded AppliedMigration, declarations []Definition, desired func() (physical.SchemaSnapshot, error)) (ModelComparison, error) {
	// One snapshot, so another migrate cannot commit between the two readings.
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return ModelComparison{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := checkConnectedDatabase(ctx, tx, expectedDatabase); err != nil {
		return ModelComparison{}, err
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, database)
	if err != nil {
		return ModelComparison{}, err
	}
	server, err := ConnectionServerIdentity(ctx, tx)
	if err != nil {
		return ModelComparison{}, err
	}
	if checkServerIdentity(history, server) != nil {
		return ModelComparison{}, fmt.Errorf("the comparison reached server %s, and the migration history records another one", server)
	}
	if !slices.Contains(history.Entries, recorded) {
		return ModelComparison{}, fmt.Errorf("the database this comparison reached does not hold the history row that this apply wrote for migration %s", recorded.ID)
	}
	versions, err := CompareHistory(database, declarations, history)
	if err != nil {
		return ModelComparison{}, err
	}
	var result ModelComparison
	for _, version := range versions.Entries {
		switch {
		case version.State == RepoApplied && strings.TrimSpace(version.AppliedChecksum) != "":
		case version.State == RepoPending:
			result.Pending = append(result.Pending, version.ID)
		default:
			return ModelComparison{}, fmt.Errorf("the migration history does not show migration %s as this apply left it (state %s)", version.ID, version.State)
		}
	}
	if len(result.Pending) != 0 {
		return result, nil
	}
	observation, err := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: tx}}.ObserveSchema(ctx,
		environment.DatabaseInstance{Definition: database, Provider: environment.ProviderPostgres})
	if err != nil {
		return ModelComparison{}, fmt.Errorf("observe the database: %w", err)
	}
	model, err := desired()
	if err != nil {
		return ModelComparison{}, err
	}
	return compareSnapshots(model, observation.Snapshot)
}

func compareSnapshots(desired, actual physical.SchemaSnapshot) (ModelComparison, error) {
	diff, err := CompareApplicationSchema(desired, actual, environment.ProviderPostgres)
	if err != nil {
		return ModelComparison{}, err
	}
	diff, kept, err := KeepUnmapped(diff, actual)
	if err != nil {
		return ModelComparison{}, err
	}
	statements, err := Render(environment.ProviderPostgres, diff)
	if err != nil {
		return ModelComparison{}, err
	}
	return ModelComparison{Statements: statements, Kept: kept, NotCompared: diff.Undeclared}, nil
}
