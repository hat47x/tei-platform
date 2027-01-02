package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
)

// migrationApplySchema is the envelope this command returns. The envelope is
// assembled by resultSchemaVersion, and the test names this constant, so the
// contract has one spelling in the source and one in the test.
const migrationApplySchema = "tei.cli.migration-apply/v0"

// migrationApplyArgs are the flags the command reads.
type migrationApplyArgs struct {
	planPath string
	dsn      string
	// apply turns a planned migration into an executed one. Without it the
	// command only reports what would run, so a caller has to say twice that
	// it means to change the database.
	apply bool
	// allowDestructive names the versions whose destructive statements this
	// one execution may run. A destructive version is refused by default
	// because the version's text alone does not show whether the current rows
	// survive it; naming the version says the caller has read it. The naming
	// is per execution and is recorded nowhere (ADR-0049, decision 3).
	allowDestructive versionFlags
	// confirm names the database instance the caller believes it is
	// changing. The command refuses when the plan names another one, so a
	// stale plan cannot be applied to the wrong database.
	confirm string
	// workspace and version name a migration the Workspace declares as
	// Source, instead of a plan file. A declared migration carries the SQL its
	// author wrote, so it is applied without the plan's re-render precondition.
	workspace string
	version   string
	// instance names one database-instance when several environments instance
	// the same definition; the connection the caller did not choose cannot be
	// told apart from another one by name alone (ADR-0049, decision 5).
	instance string
	// application and alias name the binding whose instance the migration
	// reaches, so a caller uses the key the application's declaration already
	// states instead of an instance ID. -instance and -alias are two names for
	// one choice and are refused together.
	application string
	alias       string
}

// migrationApplyResult is what the command reports.
type migrationApplyResult struct {
	// Planned says what the plan declares: its ID, database and provider.
	Planned migrationApplyPlanIdentity `json:"planned"`
	// ObservationFingerprint is the fingerprint of the schema the command
	// observed immediately before applying. It is empty when -apply was not
	// given, because then nothing was observed at the apply boundary.
	ObservationFingerprint string `json:"observationFingerprint,omitempty"`
	// Statements are the statements that were executed, or that would be
	// executed without -apply.
	Statements []string `json:"statements"`
	// Applied is true only when the statements ran.
	Applied bool `json:"applied"`
	// Model compares the database with the model after a declared version ran. It
	// is absent when the comparison could not be made.
	Model *migration.ModelComparison `json:"model,omitempty"`
	// Boundary states what this result does not claim.
	Boundary string `json:"boundary"`
}

// migrationApplyPlanIdentity is the plan's own identity, restated so a reader
// does not have to re-read the plan file.
type migrationApplyPlanIdentity struct {
	ID       string `json:"id"`
	Database string `json:"database"`
	Provider string `json:"provider"`
}

// migrationApplyBoundary states the limit of the result. Running the statements
// is a change to the database; it is not proof that the resulting schema is the
// one the design intends, and it is not a claim that the rows survived.
const migrationApplyBoundary = "the planned statements ran against the database named in the plan; this does not show that the resulting schema is accepted, that the design expected this state, or that every row survived a destructive step"

// runMigrationApply applies a migration Definition produced by `plan-migration`
// to a real PostgreSQL database.
//
// It refuses in four cases, so that a plan cannot change a database it was not
// meant for:
//
//   - the plan names a database other than -confirm;
//   - the plan's provider is not PostgreSQL (the apply path is PostgreSQL-only);
//   - -apply was not given (the command reports what would run instead);
//   - the plan is destructive and -allow-destructive was not given.
//
// The apply re-observes the schema immediately before executing and requires
// the fresh observation-aware rendering to equal the planned statements. This
// is migration.ApplyPostgresWithFreshObservation's contract, not something this
// command adds: a plan made against a different schema stops here rather than
// running statements the database no longer warrants.
func runMigrationApplyCommand(args []string, out io.Writer) (int, error) {
	var cli migrationApplyArgs
	fs := migrationApplyFlagSet(&cli)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "migration-apply")
			return 0, nil
		}
		return resultInvalidArgument(out, "migration-apply", err.Error())
	}
	if fs.NArg() != 0 {
		return resultInvalidArgument(out, "migration-apply", "migration-apply does not accept positional arguments")
	}
	if strings.TrimSpace(cli.planPath) == "" && strings.TrimSpace(cli.workspace) == "" {
		return resultInvalidArgument(out, "migration-apply",
			"-plan is required, or -workspace with -version to apply a migration the Workspace declares")
	}
	if strings.TrimSpace(cli.planPath) != "" && strings.TrimSpace(cli.workspace) != "" {
		return resultInvalidArgument(out, "migration-apply",
			"-plan and -workspace are exclusive: a plan and a declared migration are different inputs, so a caller never wonders which one ran")
	}
	if strings.TrimSpace(cli.workspace) != "" && strings.TrimSpace(cli.version) == "" {
		return resultInvalidArgument(out, "migration-apply", "-version is required with -workspace")
	}
	// The declared path resolves its database through the version itself and
	// its connection through the environment, so -confirm has nothing to
	// confirm there — the plan path keeps it, because a JSON plan carries no
	// Workspace the database could be read from.
	if strings.TrimSpace(cli.workspace) != "" {
		return runDeclaredMigrationApply(cli, out)
	}
	// -confirm is checked before the migration is read: a caller that did not
	// say which database it means to change has an argument problem, not an
	// unreadable input.
	if strings.TrimSpace(cli.confirm) == "" {
		return resultInvalidArgument(out, "migration-apply",
			"-confirm is required: it names the database this migration is allowed to change")
	}
	definition, err := readMigrationDefinition(cli.planPath)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeInputLoadFailed, err), 2)
	}
	identity, err := migrationPlanIdentity(definition)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeInvalidPluginLock, err), 2)
	}
	if cli.confirm != identity.Database {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("the plan names database %s but -confirm names %s; a plan is applied only to the database it was made for",
				identity.Database, cli.confirm)), 1)
	}
	if identity.Provider != string(environment.ProviderPostgres) {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("the plan's provider is %s; migration-apply executes PostgreSQL plans only", identity.Provider)), 1)
	}
	var blocks []string
	for _, realization := range definition.Realizations {
		blocks = append(blocks, realization.Statements...)
	}
	offending, err := migration.DestructiveStatements(environment.DatabaseProvider(identity.Provider),
		definition.ID, blocks)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeInputLoadFailed, err), 2)
	}
	if len(offending) != 0 && !destructiveAllowedFor(cli.allowDestructive, definition.ID) {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationScopeRefused,
			fmt.Errorf("the plan carries statements that remove or overwrite what the database holds, or that this provider cannot classify; name this plan with -allow-destructive %s because the plan alone does not show whether the current rows survive it:\n%s",
				definition.ID, migration.DescribeDestructive(offending))), 1)
	}

	result := migrationApplyResult{
		Planned:    identity,
		Statements: plannedStatements(definition),
		Boundary:   migrationApplyBoundary,
	}
	if !cli.apply {
		// Report only. The statements are not run, and nothing is observed at
		// the apply boundary, so the result does not name an observation.
		return emitResult(out, resultEnvelope("migration-apply", "plan", result), 0)
	}
	if strings.TrimSpace(cli.dsn) == "" {
		return resultInvalidArgument(out, "migration-apply", "-dsn is required with -apply")
	}
	conn, err := sql.Open("pgx", cli.dsn)
	if err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed,
			fmt.Errorf("connect: %w", err)), 1)
	}
	defer conn.Close()
	if err := conn.PingContext(context.Background()); err != nil {
		return emitResult(out, resultFailure("migration-apply", resultCodeMigrationApplyFailed,
			fmt.Errorf("connect: %w", err)), 1)
	}

	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(string(environment.ProviderPostgres)),
		Definition: core.MustCanonicalID(string(environment.ProviderPostgres)),
		Provider:   environment.ProviderPostgres,
	}
	probe := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: conn}}
	failed := false
	err = migration.ApplyPostgresWithFreshObservation(context.Background(), definition,
		func(ctx context.Context) (postgres.SchemaObservation, error) {
			observation, err := probe.ObserveSchema(ctx, instance)
			if err != nil {
				return observation, err
			}
			fingerprint, fpErr := migration.ObservationFingerprint(observation.Snapshot)
			if fpErr != nil {
				return observation, fpErr
			}
			result.ObservationFingerprint = fingerprint
			return observation, nil
		},
		func(ctx context.Context, statements []string) error {
			result.Statements = statements
			for _, statement := range statements {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					failed = true
					return err
				}
			}
			return nil
		})
	if err != nil {
		code := resultCodeMigrationApplyFailed
		if !failed {
			// The apply stopped before executing anything: the precondition
			// was not met, so the database is unchanged.
			code = resultCodeMigrationPreconditionFailed
		}
		return emitResult(out, resultFailureMigrationApply(code, err, failed, len(result.Statements)), 1)
	}
	result.Applied = true
	return emitResult(out, resultEnvelope("migration-apply", "apply", result), 0)
}

// resultFailureMigrationApply reports one apply attempt, saying whether the
// database was changed. A precondition failure ran nothing; an execution
// failure may have run part of the plan, so it is never reported as "no
// change".
func resultFailureMigrationApply(code string, cause error, executed bool, statementCount int) cliResultEnvelope {
	envelope := resultFailure("migration-apply", code, cause)
	if errors.Is(cause, migration.ErrCommitOutcomeUnknown) {
		envelope.Result = map[string]any{"applied": nil, "databaseChanged": nil, "commitOutcome": "unknown", "statementCount": statementCount}
		return envelope
	}
	envelope.Result = map[string]any{
		"applied":         false,
		"databaseChanged": executed,
		"statementCount":  statementCount,
	}
	return envelope
}

// readMigrationDefinition reads one migration Definition from a plan file.
func readMigrationDefinition(path string) (migration.Definition, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return migration.Definition{}, fmt.Errorf("read the migration plan: %w", err)
	}
	var definition migration.Definition
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&definition); err != nil {
		return migration.Definition{}, fmt.Errorf("the migration plan is not a Definition: %w", err)
	}
	return definition, nil
}

// migrationPlanIdentity restates the plan's own identity and refuses a plan
// whose identity is missing, because an unnamed plan cannot be applied to a
// named database.
func migrationPlanIdentity(definition migration.Definition) (migrationApplyPlanIdentity, error) {
	if strings.TrimSpace(definition.ID) == "" {
		return migrationApplyPlanIdentity{}, errors.New("the migration plan has no ID")
	}
	if definition.Database == "" {
		return migrationApplyPlanIdentity{}, errors.New("the migration plan names no database")
	}
	if len(definition.Realizations) != 1 {
		return migrationApplyPlanIdentity{}, fmt.Errorf("the migration plan has %d realization(s); apply requires exactly one",
			len(definition.Realizations))
	}
	provider := string(definition.Realizations[0].Provider)
	if provider == "" {
		return migrationApplyPlanIdentity{}, errors.New("the migration plan's realization names no provider")
	}
	return migrationApplyPlanIdentity{ID: definition.ID, Database: string(definition.Database), Provider: provider}, nil
}

// plannedStatements returns the statements the plan would run, so a caller
// that has not applied yet still sees exactly what would change.
func plannedStatements(definition migration.Definition) []string {
	var statements []string
	for _, realization := range definition.Realizations {
		statements = append(statements, realization.Statements...)
	}
	if statements == nil {
		return []string{}
	}
	return statements
}

// migrationApplyFlagSet returns the FlagSet the command parses, so the help
// text and the parser cannot drift apart.
func migrationApplyFlagSet(args *migrationApplyArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("migration-apply", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.planPath, "plan", "", "migration Definition JSON written by plan-migration")
	fs.StringVar(&args.dsn, "dsn", "", "PostgreSQL DSN; required with -apply")
	fs.BoolVar(&args.apply, "apply", false, "execute the plan; without it the command only reports what would run")
	fs.Var(&args.allowDestructive, "allow-destructive", "allow this execution to run the named version's destructive statements; repeat the flag per version")
	fs.StringVar(&args.confirm, "confirm", "", "the database this migration is allowed to change; must equal the migration's database")
	fs.StringVar(&args.workspace, "workspace", "", "apply the migration this Workspace declares instead of a plan file; requires -version")
	fs.StringVar(&args.instance, "instance", "", "select a unique database-instance ID; instances of the same definition in one environment need separate migration-credential scopes")
	fs.StringVar(&args.application, "application", "", "with -alias, the application whose binding names the database-instance the migration reaches")
	fs.StringVar(&args.alias, "alias", "", "with -application, the binding alias whose instance the migration reaches")
	fs.StringVar(&args.version, "version", "", "with -workspace, the declared migration ID to apply")
	return fs
}
