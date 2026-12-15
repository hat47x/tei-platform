package main

import (
	"fmt"

	"tei/internal/driver"
	callablequery "tei/internal/driver/queryruntime/callable"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
)

// composeContractQueryExecutor builds the executor one explicit Contract Query
// executor binding selects.
//
// The binding names the execution form; this function does not choose a form
// because one realizations happens to exist. A form the product read path does
// not compose is an error, not a fallback to another form: a PostgreSQL stored
// procedure invoked with CALL does not return a rowset, so the stored-procedure
// form is refused here instead of being approximated by a function call.
func composeContractQueryExecutor(
	world ir.World,
	binding realization.ContractQueryExecutorBinding,
	provider environment.DatabaseProvider,
	runner sqlquery.Runner,
) (driver.ContractQueryExecutor, error) {
	switch binding.EffectiveForm() {
	case realization.DBExecutionFormNativeSQL:
		return sqlquery.Executor{
			Provider:     provider,
			Realizations: world.ContractQuerySQLRealizations,
			Runner:       runner,
		}, nil
	case realization.DBExecutionFormDatabaseFunction:
		// The call this form builds is PostgreSQL's: named arguments, the
		// procedure-form refusal and the catalog shape are all PostgreSQL rules
		// (see BuildDatabaseFunctionSelect). Composing that builder around
		// another provider's runner would send a statement that provider never
		// asked for and report whatever the database happened to say, which is
		// a database error rather than a product answer. Refusing here names the
		// provider instead.
		if provider != environment.ProviderPostgres {
			return nil, fmt.Errorf(
				"Contract Query executor binding %s selects the database-function form, which this read path composes only for PostgreSQL: the call is built with PostgreSQL's named-argument and procedure rules, so it is refused for provider %q",
				binding.Identity(), provider,
			)
		}
		return callablequery.Executor{
			Provider:     provider,
			Form:         binding.EffectiveForm(),
			Realizations: world.ContractQueryCallableRealizations,
			Runner:       postgresquery.CallableRunner{Runner: runner},
		}, nil
	case realization.DBExecutionFormStoredProcedure:
		return nil, fmt.Errorf(
			"Contract Query executor binding %s selects the stored-procedure form, which this read path does not compose: a PostgreSQL CALL does not return a rowset",
			binding.Identity(),
		)
	default:
		return nil, fmt.Errorf(
			"Contract Query executor binding %s selects an unknown execution form %q",
			binding.Identity(),
			binding.Form,
		)
	}
}
