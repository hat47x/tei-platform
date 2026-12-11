package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// runDeclaredMigrationApply applies a migration the Workspace declares as
// Source, instead of a plan file.
//
// A declared migration is the form a person maintains, so applying it is the
// step that makes the declaration the one place a migration's judgment lives.
// It is a different input from a plan and is guarded differently: a plan is
// re-rendered against a fresh observation before it runs, while a declaration
// carries the SQL its author wrote and has no diff to re-render. The shared
// guards still hold — -confirm must name the database, the provider must be
// PostgreSQL, and a destructive declaration needs -allow-destructive.
func runDeclaredMigrationApply(cli migrationApplyArgs, out io.Writer) (int, error) {
	loaded, err := workspace.Load(cli.workspace)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeWorkspaceLoadFailed, err), 2)
	}
	if diagnostics := validationErrorsOfWorkspace(loaded); len(diagnostics) != 0 {
		return emitResult(out, resultFailure("migration-apply", resultCodeValidationFailed,
			fmt.Errorf("the Workspace does not validate:\n  %s", strings.Join(diagnostics, "\n  "))), 1)
	}
	definition, found := declaredMigration(loaded, cli.version)
	if !found {
		return emitResult(out, resultFailure("migration-apply", resultCodeInputLoadFailed,
			fmt.Errorf("the Workspace declares no migration %s", cli.version)), 2)
	}
	if err := migration.ValidatePostgresVerifySteps(definition); err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused, err), 1)
	}
	// The connection resolves through the environment's credential (ADR-0049,
	// decision 5): the version names a database definition, the environment
	// declares an instance of it, and the credential resource injects the
	// connection string the caller set. The -confirm check is replaced by the
	// current_database comparison at the connection, because a database name
	// typed twice proves nothing — what the connection reached does.
	target, err := resolveConnectionTarget(loaded.World.Environments, definition.Database, cli.instance)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused, err), 1)
	}
	// The classification needs no connection, so it runs before the report and
	// the apply branches: a report of a destructive version names the
	// statements too, so the caller learns the naming requirement before they
	// execute anything.
	offending, err := migration.DestructiveStatements(environment.ProviderPostgres,
		definition.ID, declaredStatementsOf(definition))
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed, err), 1)
	}
	result := migrationApplyResult{
		Planned: migrationApplyPlanIdentity{
			ID: definition.ID, Database: string(definition.Database), Provider: string(environment.ProviderPostgres),
		},
		Statements: declaredStatementsOf(definition),
		Boundary:   migrationApplyBoundary,
	}
	if !cli.apply {
		if len(offending) != 0 && !destructiveAllowedFor(cli.allowDestructive, definition.ID) {
			return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
				fmt.Errorf("migration %s carries statements that remove or overwrite what the database holds, or that this provider cannot classify; executing it will require -allow-destructive %s:\n%s",
					definition.ID, definition.ID, migration.DescribeDestructive(offending))), 1)
		}
		return emitResult(out, resultEnvelope("migration-apply", "declared-plan", result), 0)
	}
	if strings.TrimSpace(target.DSN) == "" {
		return resultInvalidArgument(out, "migration-apply", "the resolved connection is empty; set the credential the environment injects")
	}
	conn, err := sql.Open("pgx", target.DSN)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed,
			fmt.Errorf("connect: %w", err)), 1)
	}
	defer conn.Close()
	if err := conn.PingContext(context.Background()); err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed,
			fmt.Errorf("connect: %w", err)), 1)
	}
	// The record has to be read before the declaration runs: a declaration
	// already applied must not run a second time, and one that changed after
	// it ran must not be applied as if it were the same declaration. Reading
	// it needs the connection, so the connection is opened first and the
	// decision is made on what the database remembers.
	history, err := migration.ReadHistoryFromDatabase(context.Background(), conn, definition.Database)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed, err), 1)
	}
	state, err := migration.DeclaredMigrationState(definition.Database,
		declaredMigrationsFor(loaded), history, definition.ID)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed, err), 1)
	}
	switch state.State {
	case migration.RepoApplied:
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("migration %s was already applied to %s at %s (checksum %s); refusing to apply it again, because running the same declaration twice changes a database the first run already changed",
				definition.ID, definition.Database, state.AppliedAt, state.AppliedChecksum)), 1)
	case migration.RepoDiverged:
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("migration %s was applied to %s with checksum %s but the declaration now has checksum %s; the declaration changed after it ran, so applying it would be a different migration under the same name",
				definition.ID, definition.Database, state.AppliedChecksum, state.RepositoryChecksum)), 1)
	}
	// One transaction carries everything the ADR orders before the statements:
	// the advisory lock serializes concurrent applies, the history re-read
	// inside the lock is the authoritative record, the observation the based-on
	// is checked against is taken inside the same transaction after the lock, and the statements plus the history record land with it
	// (ADR-0049, decisions 3-4).
	//
	// The observation inside the transaction sees the database through the
	// same introspection the plan's based-on came from.
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(string(environment.ProviderPostgres)),
		Definition: core.MustCanonicalID(string(environment.ProviderPostgres)),
		Provider:   environment.ProviderPostgres,
	}
	scopeRefused := errors.New("migration requires destructive consent")
	err = migration.ApplyDeclaredStepsInLockedTransaction(context.Background(), definition, conn, target.DSN,
		func(ctx context.Context, tx *sql.Tx, historyInTx migration.HistorySnapshot) error {
			// A preceding migration may have populated the database while we waited.
			if len(offending) != 0 && !destructiveAllowedFor(cli.allowDestructive, definition.ID) {
				empty, err := emptyTargetDatabase(ctx, tx, historyInTx)
				if err != nil {
					return err
				}
				if !empty {
					return fmt.Errorf("%w: name this version with -allow-destructive %s:\n%s", scopeRefused, definition.ID, migration.DescribeDestructive(offending))
				}
			}
			// The drift check: the observation is taken inside the transaction,
			// after other cooperating applies have finished. A version
			// that carries based-on is checked against it; one a person wrote by
			// hand carries no observation, and every other check still applies
			// (ADR-0049, decisions 3 and 6(a)).
			if definition.BasedOnActualFingerprint != "" {
				probe := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: tx}}
				observed, err := probe.ObserveSchema(ctx, instance)
				if err != nil {
					return fmt.Errorf("observe the database before applying: %w", err)
				}
				fingerprint, err := migration.ObservationFingerprint(observed.Snapshot)
				if err != nil {
					return err
				}
				if fingerprint != definition.BasedOnActualFingerprint {
					return fmt.Errorf("the database changed since version %s was planned: the version is based on %s and the database now is %s; refusing to run against a schema the plan did not see",
						definition.ID, definition.BasedOnActualFingerprint, fingerprint)
				}
			}
			return nil
		})
	if errors.Is(err, scopeRefused) {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused, err), 1)
	}
	if err != nil {
		return emitResult(out, resultFailureMigrationApply(resultCodeMigrationApplyFailed, err, false, len(result.Statements)), 1)
	}
	result.Applied = true
	return emitResult(out, resultEnvelope("migration-apply", "declared-apply", result), 0)
}

// validationErrorsOfWorkspace returns the Workspace diagnostics that stop a
// command, as report lines. A declared migration comes from a Workspace, so
// the Workspace has to validate before its declaration is applied: a
// declaration read out of an invalid Workspace is one the product would not
// stand behind.
func validationErrorsOfWorkspace(loaded workspace.Result) []string {
	var out []string
	for _, diagnostic := range validation.Validate(loaded.World) {
		if diagnostic.Severity != validation.Error {
			continue
		}
		out = append(out, diagnostic.Code+": "+diagnostic.Message)
	}
	return out
}

// declaredMigration returns the migration with this ID, and whether the
// Workspace declares it.
func declaredMigration(loaded workspace.Result, version string) (migration.Definition, bool) {
	for _, candidate := range loaded.World.Migrations {
		if candidate.ID == version {
			return candidate, true
		}
	}
	return migration.Definition{}, false
}

// declaredStatementsOf returns the SQL the declaration carries, for a report.
func declaredStatementsOf(definition migration.Definition) []string {
	var out []string
	for _, step := range definition.Steps {
		if step.SQL != nil && strings.TrimSpace(step.SQL.Source) != "" {
			out = append(out, step.SQL.Source)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// declaredMigrationsFor returns every migration the Workspace declares for this
// database, so the record is compared against the whole declaration set rather
// than against the one being applied: a migration that is pending, absent or
// orphaned changes what the record means.
func declaredMigrationsFor(loaded workspace.Result) []migration.Definition {
	var out []migration.Definition
	for _, candidate := range loaded.World.Migrations {
		out = append(out, candidate)
	}
	return out
}
