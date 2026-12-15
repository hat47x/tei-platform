package main

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	callablequery "tei/internal/driver/queryruntime/callable"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

type recordingCompositionRunner struct {
	calls      int
	source     string
	parameters map[string]any
	raw        sqlquery.RawExecution
}

func (r *recordingCompositionRunner) ExecuteSQL(_ context.Context, source string, parameters map[string]any) (sqlquery.RawExecution, error) {
	r.calls++
	r.source = source
	r.parameters = make(map[string]any, len(parameters))
	for key, value := range parameters {
		r.parameters[key] = value
	}
	return r.raw, nil
}

const compositionTargetIdentity = "master_data/master_data.customer/find_by_id"

func compositionContract() database.QueryContract {
	return database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
}

func compositionTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
}

func compositionWorld() ir.World {
	target := compositionTarget()
	return ir.World{
		ContractQuerySQLRealizations: []realization.ContractQuerySQLRealization{{
			Target:   target,
			Provider: environment.ProviderPostgres,
			Source:   "select CUSTOMER_ID from CUSTOMER_MASTER where CUSTOMER_ID = :customer_id",
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "customer_id"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			},
		}},
		ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{{
			Target:   target,
			Provider: environment.ProviderPostgres,
			Form:     realization.DBExecutionFormDatabaseFunction,
			Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "customer_id"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			},
		}},
	}
}

func compositionBinding(form realization.DBExecutionForm) realization.ContractQueryExecutorBinding {
	return realization.ContractQueryExecutorBinding{
		Environment: "development",
		Instance:    "master_data.dev",
		Target:      compositionTarget(),
		Executor:    "database.query.postgres",
		Form:        form,
	}
}

func compositionRawResult() sqlquery.RawExecution {
	return sqlquery.RawExecution{Result: queryresult.RawResult{
		Columns: []string{"CUSTOMER_ID"},
		Rows:    [][]any{{int64(42)}},
	}}
}

func TestComposeContractQueryExecutorSelectsEachDeclaredForm(t *testing.T) {
	world := compositionWorld()
	procedure := world.ContractQueryCallableRealizations[0]
	procedure.Form = realization.DBExecutionFormStoredProcedure
	procedure.Callable.Name = "read_customer"
	world.ContractQueryCallableRealizations = append(world.ContractQueryCallableRealizations, procedure)
	contract := compositionContract()

	// Native SQL is the default form; the composed executor runs the declared
	// SQL through the injected runner.
	runner := &recordingCompositionRunner{raw: compositionRawResult()}
	executor, err := composeContractQueryExecutor(world, compositionBinding(""), environment.ProviderPostgres, runner)
	if err != nil {
		t.Fatalf("native SQL composition failed: %v", err)
	}
	if _, ok := executor.(sqlquery.Executor); !ok {
		t.Fatalf("the native SQL form did not compose a SQL executor: %T", executor)
	}
	result, err := executor.ExecuteContractQuery(context.Background(), compositionTarget(), contract, map[string]any{"id": int64(42)})
	if err != nil {
		t.Fatalf("native SQL composed executor failed: %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("native SQL result mapping changed: %#v", result.Rows)
	}

	// The database-function form composes the callable executor; its runner
	// renders the function call and binds the declared parameter.
	callableRunner := &recordingCompositionRunner{raw: compositionRawResult()}
	executor, err = composeContractQueryExecutor(world, compositionBinding(realization.DBExecutionFormDatabaseFunction), environment.ProviderPostgres, callableRunner)
	if err != nil {
		t.Fatalf("callable composition failed: %v", err)
	}
	if _, ok := executor.(callablequery.Executor); !ok {
		t.Fatalf("the database-function form did not compose a callable executor: %T", executor)
	}
	result, err = executor.ExecuteContractQuery(context.Background(), compositionTarget(), contract, map[string]any{"id": int64(42)})
	if err != nil {
		t.Fatalf("callable composed executor failed: %v", err)
	}
	wantCall := `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id)`
	if callableRunner.calls != 1 || callableRunner.source != wantCall {
		t.Fatalf("rendered call text changed:\n got: %s\nwant: %s", callableRunner.source, wantCall)
	}
	if callableRunner.parameters["customer_id"] != int64(42) {
		t.Fatalf("physical parameter was not passed to the runner: %#v", callableRunner.parameters)
	}
	if len(result.Rows) != 1 || result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("callable result mapping changed: %#v", result.Rows)
	}
}

func TestComposeContractQueryExecutorRefusesTheProcedureForm(t *testing.T) {
	_, err := composeContractQueryExecutor(compositionWorld(), compositionBinding(realization.DBExecutionFormStoredProcedure), environment.ProviderPostgres, &recordingCompositionRunner{})
	if err == nil || !strings.Contains(err.Error(), "stored-procedure form") {
		t.Fatalf("a PostgreSQL procedure form was composed as a read: %v", err)
	}
}

// TestComposeContractQueryExecutorRefusesTheFunctionFormOnOtherProviders pins
// the guard the composition needs: the database-function call is built with
// PostgreSQL's own rules, so composing it around another provider's runner
// would send a statement that provider never asked for and report whatever the
// database said. The refusal names the provider instead of letting a database
// error stand as the answer.
func TestComposeContractQueryExecutorRefusesTheFunctionFormOnOtherProviders(t *testing.T) {
	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderSQLite,
		environment.ProviderOracle,
		environment.ProviderMySQL,
	} {
		t.Run(string(provider), func(t *testing.T) {
			_, err := composeContractQueryExecutor(
				compositionWorld(),
				compositionBinding(realization.DBExecutionFormDatabaseFunction),
				provider,
				&recordingCompositionRunner{},
			)
			if err == nil {
				t.Fatalf("the database-function form was composed for provider %q", provider)
			}
			if !strings.Contains(err.Error(), "database-function form") {
				t.Fatalf("the refusal does not name the form: %v", err)
			}
			if !strings.Contains(err.Error(), string(provider)) {
				t.Fatalf("the refusal does not name the provider %q: %v", provider, err)
			}
		})
	}
}

// The composed executor reports the provider it was composed for; the
// environment runtime compares that with the selected instance provider.
func TestComposeContractQueryExecutorKeepsTheProviderBinding(t *testing.T) {
	executor, err := composeContractQueryExecutor(compositionWorld(), compositionBinding(realization.DBExecutionFormDatabaseFunction), environment.ProviderPostgres, &recordingCompositionRunner{})
	if err != nil {
		t.Fatalf("composition failed: %v", err)
	}
	providerBound, ok := executor.(driver.DatabaseProviderBoundContractQueryExecutor)
	if !ok {
		t.Fatalf("the composed executor does not report its provider: %T", executor)
	}
	if providerBound.DatabaseProvider() != environment.ProviderPostgres {
		t.Fatalf("the composed executor provider changed: %s", providerBound.DatabaseProvider())
	}
}
