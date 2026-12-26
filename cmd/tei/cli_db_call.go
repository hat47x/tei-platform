package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"tei/internal/core"
	"tei/internal/database"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/workspace"
)

// DBCallSchemaVersion identifies the read-only answer `tei db-call` writes.
const DBCallSchemaVersion = "tei.cli.db-call/v0"

// dbCallSurface is the one-attempt answer. It carries the resolved target and
// provider, the Semantic rows the declared function returned, and the limits of
// what this answer grants.
type dbCallSurface struct {
	SchemaVersion   string                             `json:"schemaVersion"`
	Effect          string                             `json:"effect"`
	Database        core.CanonicalID                   `json:"database"`
	Contract        core.CanonicalID                   `json:"contract"`
	Query           core.LocalName                     `json:"query"`
	Provider        environment.DatabaseProvider       `json:"provider"`
	Form            realization.DBExecutionForm        `json:"form"`
	Callable        *realization.ContractQueryCallable `json:"callable,omitempty"`
	Rows            []map[string]any                   `json:"rows"`
	RowAccounting   string                             `json:"rowAccounting"`
	AuthorityLimits []string                           `json:"authorityLimits"`
}

// runDBCallCommand executes one declared database-function realization
// read-only and prints the Semantic rows.
//
// This is the direct CLI entry to an existing database asset: it does not need
// an application Pattern or a full Environment composition, but it also does
// not infer one. The target, provider and form are selected explicitly, the
// connection is a server-enforced read-only transaction, and the DSN comes from
// the environment rather than the Workspace.
func runDBCallCommand(workspacePath, databaseFilter, queryFilter, providerFlag, inputJSONPath, outPath string) error {
	return runDBCallFormCommand(workspacePath, databaseFilter, queryFilter, providerFlag, "", inputJSONPath, outPath)
}

// runDBCallFormCommand is runDBCallCommand with the execution form chosen
// explicitly: "database-function" (the default) or "native-sql". The form is
// never inferred from which realization happens to be declared.
func runDBCallFormCommand(workspacePath, databaseFilter, queryFilter, providerFlag, formFlag, inputJSONPath, outPath string) error {
	form := realization.DBExecutionFormDatabaseFunction
	switch formFlag {
	case "", string(realization.DBExecutionFormDatabaseFunction):
	case string(realization.DBExecutionFormNativeSQL):
		form = realization.DBExecutionFormNativeSQL
	default:
		return fmt.Errorf("db-call composes the database-function and native-sql forms only, not %q", formFlag)
	}
	if workspacePath == "" {
		return fmt.Errorf("db-call requires -workspace")
	}
	if databaseFilter == "" || queryFilter == "" {
		return fmt.Errorf("db-call requires -database and -query")
	}
	provider := environment.ProviderPostgres
	if providerFlag != "" {
		provider = environment.DatabaseProvider(providerFlag)
	}
	if provider != environment.ProviderPostgres {
		return fmt.Errorf("db-call composes the PostgreSQL database-function form only, not provider %q", provider)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	target := realization.ContractQueryTarget{
		Database: core.CanonicalID(databaseFilter),
		Contract: contractIDForDBCall(loaded.World, databaseFilter, queryFilter),
		Query:    core.LocalName(queryFilter),
	}
	if target.Contract == "" {
		return fmt.Errorf("db-call cannot resolve database %q and query %q to exactly one Contract Query", databaseFilter, queryFilter)
	}
	contract, err := contractForDBCall(loaded.World, target)
	if err != nil {
		return err
	}
	var callable *realization.ContractQueryCallable
	if form == realization.DBExecutionFormNativeSQL {
		if err := sqlRealizationForDBCall(loaded.World, target, provider); err != nil {
			return err
		}
	} else {
		realizationDef, err := callableRealizationForDBCall(loaded.World, target, provider)
		if err != nil {
			return err
		}
		callable = &realizationDef.Callable
	}
	rawInputs, err := readDBCallInputs(inputJSONPath)
	if err != nil {
		return err
	}
	inputs, err := convertDBCallInputs(contract, rawInputs)
	if err != nil {
		return err
	}

	dsn := os.Getenv("TEI_DB_CALL_PG_DSN")
	if dsn == "" {
		return fmt.Errorf("TEI_DB_CALL_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		// The driver error may contain connection details; do not put it in the
		// CLI answer.
		return fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("PostgreSQL connection failed")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()
	executor, err := composeContractQueryExecutor(
		loaded.World,
		realization.ContractQueryExecutorBinding{
			Environment: "db-call",
			Instance:    "db-call",
			Target:      target,
			Executor:    "database.query.postgres",
			Form:        form,
		},
		provider,
		postgresquery.Runner{DB: tx},
	)
	if err != nil {
		return err
	}
	result, err := executor.ExecuteContractQuery(ctx, target, contract, inputs)
	if err != nil {
		// A database error can contain SQL and connection details; the CLI
		// answer names the failure without echoing them.
		return fmt.Errorf("the declared %s realization did not produce a readable result; check the declaration, inputs and database grant", form)
	}
	surface := dbCallSurface{
		SchemaVersion: DBCallSchemaVersion,
		Effect:        "read-only",
		Database:      target.Database,
		Contract:      target.Contract,
		Query:         target.Query,
		Provider:      provider,
		Form:          form,
		Callable:      callable,
		Rows:          make([]map[string]any, 0, len(result.Rows)),
		RowAccounting: "this answer lists the rows the declared function returned; it does not establish that the function, its scope or its coverage is complete",
		AuthorityLimits: []string{
			"a-read-only-transaction-is-not-evidence-that-the-function-is-semantically-read-only",
			"the-declared-result-mapping-is-not-a-semantic-acceptance-of-the-function-body",
			"this-command-does-not-prove-grant-coverage-or-complete-rowset",
		},
	}
	if form == realization.DBExecutionFormNativeSQL {
		surface.RowAccounting = "this answer lists the rows the declared SQL returned; it does not establish that the SQL, its scope or its coverage is complete"
		surface.AuthorityLimits = []string{
			"a-read-only-transaction-is-not-evidence-that-the-sql-is-semantically-read-only",
			"the-declared-result-mapping-is-not-a-semantic-acceptance-of-the-sql",
			"this-command-does-not-prove-grant-coverage-or-complete-rowset",
		}
	}
	for _, row := range result.Rows {
		out := make(map[string]any, len(row.Attributes))
		for attribute, value := range row.Attributes {
			out[string(attribute)] = value
		}
		surface.Rows = append(surface.Rows, out)
	}
	if outPath == "" {
		writeJSON(surface)
		return nil
	}
	encoded, err := json.MarshalIndent(surface, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

// contractIDForDBCall resolves the declared Contract id for one database and
// Query name. It returns empty when the pair is not declared exactly once.
func contractIDForDBCall(world ir.World, databaseID, queryName string) core.CanonicalID {
	var contractID core.CanonicalID
	count := 0
	for _, databaseDef := range world.Databases {
		if string(databaseDef.ID) != databaseID {
			continue
		}
		for _, contract := range databaseDef.Contracts {
			for _, queryContract := range contract.Queries {
				if queryContract.Name == queryName {
					contractID = contract.ID
					count++
				}
			}
		}
	}
	if count != 1 {
		return ""
	}
	return contractID
}

func contractForDBCall(world ir.World, target realization.ContractQueryTarget) (database.QueryContract, error) {
	var found database.QueryContract
	count := 0
	for _, databaseDef := range world.Databases {
		if databaseDef.ID != target.Database {
			continue
		}
		for _, contract := range databaseDef.Contracts {
			if contract.ID != target.Contract {
				continue
			}
			for _, queryContract := range contract.Queries {
				if core.LocalName(queryContract.Name) == target.Query {
					found = queryContract
					count++
				}
			}
		}
	}
	if count != 1 {
		return database.QueryContract{}, fmt.Errorf("db-call needs exactly one Contract Query signature for %s", target.Identity())
	}
	return found, nil
}

func callableRealizationForDBCall(world ir.World, target realization.ContractQueryTarget, provider environment.DatabaseProvider) (realization.ContractQueryCallableRealization, error) {
	var found realization.ContractQueryCallableRealization
	count := 0
	for _, candidate := range world.ContractQueryCallableRealizations {
		if candidate.Target != target || candidate.Provider != provider || candidate.Form != realization.DBExecutionFormDatabaseFunction {
			continue
		}
		found = candidate
		count++
	}
	if count == 0 {
		return realization.ContractQueryCallableRealization{}, fmt.Errorf("no database-function realization is declared for %s / provider %s", target.Identity(), provider)
	}
	if count > 1 {
		return realization.ContractQueryCallableRealization{}, fmt.Errorf("%s / provider %s declares more than one database-function realization; db-call does not choose one", target.Identity(), provider)
	}
	return found, nil
}

// sqlRealizationForDBCall requires exactly one native-sql realization for the
// target and provider; it does not choose between several.
func sqlRealizationForDBCall(world ir.World, target realization.ContractQueryTarget, provider environment.DatabaseProvider) error {
	count := 0
	for _, candidate := range world.ContractQuerySQLRealizations {
		if candidate.Target == target && candidate.Provider == provider {
			count++
		}
	}
	switch {
	case count == 0:
		return fmt.Errorf("no native-sql realization is declared for %s / provider %s", target.Identity(), provider)
	case count > 1:
		return fmt.Errorf("%s / provider %s declares more than one native-sql realization; db-call does not choose one", target.Identity(), provider)
	}
	return nil
}

// readDBCallInputs reads a JSON object of Contract Query inputs. Values are
// passed unchanged; the declared input→parameter mapping and the nullable
// rules decide which of them a function receives.
func readDBCallInputs(path string) (map[string]any, error) {
	if path == "" {
		return map[string]any{}, nil
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read db-call inputs: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("db-call inputs are not a JSON object: %w", err)
	}
	if raw == nil {
		return map[string]any{}, nil
	}
	inputs := make(map[string]any, len(raw))
	for name, value := range raw {
		inputs[name] = jsonInputValue(value)
	}
	return inputs, nil
}

// jsonInputValue keeps whole JSON numbers as int64 so a declared bigint
// parameter receives an integer, not a float8 that the database function's
// named argument would refuse. Other numbers stay float64 and every other
// value is passed unchanged.
func jsonInputValue(value any) any {
	number, ok := value.(json.Number)
	if !ok {
		return value
	}
	if integer, err := number.Int64(); err == nil {
		return integer
	}
	if floating, err := number.Float64(); err == nil {
		return floating
	}
	return string(number)
}
