package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/realization"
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
			fmt.Errorf("%s", noDeclaredMigrationMessage(loaded, cli.version))), 2)
	}
	if !cli.apply {
		if err := migration.ValidatePostgresVerifySteps(definition); err != nil {
			return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused, err), 1)
		}
	}
	// The connection resolves through the environment's credential (ADR-0049,
	// decision 5): the version names a database definition, the environment
	// declares an instance of it, and the credential resource injects the
	// connection string the caller set. The -confirm check is replaced by the
	// current_database comparison at the connection, because a database name
	// typed twice proves nothing — what the connection reached does.
	//
	// The instance is named either directly (-instance) or through the
	// application binding the caller knows (-application with -alias); the two
	// are two names for one choice, so both together is refused rather than
	// resolved by an arbitrary precedence.
	if strings.TrimSpace(cli.instance) != "" && (strings.TrimSpace(cli.application) != "" || strings.TrimSpace(cli.alias) != "") {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("-instance and -alias both name the connection target; pass one of them so the choice is the caller's")), 1)
	}
	var target ConnectionTarget
	if strings.TrimSpace(cli.application) != "" || strings.TrimSpace(cli.alias) != "" {
		target, err = resolveConnectionTargetFromBinding(loaded.World.Environments, definition.Database, cli.application, cli.alias)
	} else {
		target, err = resolveConnectionTarget(loaded.World.Environments, definition.Database, cli.instance)
	}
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
	config, err := pgx.ParseConfig(target.DSN)
	if err != nil || config.Database == "" {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed, errors.New("connect: invalid migration credential or missing database name")), 1)
	}
	conn := stdlib.OpenDB(*config)
	defer conn.Close()
	if err := conn.PingContext(context.Background()); err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed, errors.New("connect: cannot reach the configured migration database")), 1)
	}
	var recorded migration.AppliedMigration
	err = migration.ApplyDeclaredStepsInLockedTransaction(context.Background(), definition, loaded.World.Migrations, conn, target.DSN, config.Database,
		migration.DeclaredApplyPolicy{AllowDestructive: destructiveAllowedFor(cli.allowDestructive, definition.ID), Recorded: &recorded})
	if errors.Is(err, migration.ErrDeclarationRefused) {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused, err), 1)
	}

	if err != nil {
		return emitResult(out, resultFailureMigrationApply(resultCodeMigrationApplyFailed, err, false, len(result.Statements)), 1)
	}
	result.Applied = true
	comparison, err := migration.CompareWithModel(context.Background(), conn, config.Database, definition.Database, recorded, loaded.World.Migrations, func() (physical.SchemaSnapshot, error) {
		mappings := realization.WithSemanticVarcharWidths(loaded.World.Persistence, realization.SemanticAttributeIndex(loaded.World))
		return realization.RealizeDesired(mappings, string(definition.Database), environment.ProviderPostgres)
	})
	// The version is committed and stays recorded: only a later version, or the
	// model, can correct what is left. Applying it again is refused, so the way to
	// check afterwards is a plan.
	const recheck = "Then observe the database with db-introspect and check that plan-migration writes nothing"
	code := resultCodeMigrationModelDiffers
	switch {
	case err != nil:
		// No Model: an empty one would read as a database that matches.
		code = resultCodeMigrationModelNotCompared
		err = fmt.Errorf("version %s was applied and recorded, but the database could not be compared with the model: %w. Correct the cause. "+recheck, definition.ID, err)
	case len(comparison.Statements) != 0:
		result.Model = &comparison
		err = fmt.Errorf("version %s was applied and recorded, but the database is not what the model states. plan-migration would still write:\n%s\nAdd a version with these changes, or correct the model. "+recheck,
			definition.ID, strings.Join(comparison.Statements, "\n"))
	default:
		result.Model = &comparison
		return emitResult(out, resultEnvelope("migration-apply", "declared-apply", result), 0)
	}
	envelope := resultFailure("migration-apply", code, err)
	envelope.Result = result
	return emitResult(out, envelope, 1)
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

// declaredMigration returns the one migration -version names, and whether it
// names exactly one.
func declaredMigration(loaded workspace.Result, version string) (migration.Definition, bool) {
	matches := declaredMigrations(loaded, version)
	if len(matches) != 1 {
		return migration.Definition{}, false
	}
	return matches[0], true
}

// declaredMigrations returns the migrations version names, by ID or by
// "database/ID". IDs are unique per database only, so a bare ID may name more
// than one, and picking the first would run one database's SQL for another's
// request (#4128).
func declaredMigrations(loaded workspace.Result, version string) []migration.Definition {
	var out []migration.Definition
	for _, candidate := range loaded.World.Migrations {
		if candidate.ID == version || string(candidate.Database)+"/"+candidate.ID == version {
			out = append(out, candidate)
		}
	}
	return out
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
