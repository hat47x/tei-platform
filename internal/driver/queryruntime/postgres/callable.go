package postgresquery

import (
	"context"
	"fmt"

	"tei/internal/dbcallexpr"
	callablequery "tei/internal/driver/queryruntime/callable"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/realization"
)

// BuildDatabaseFunctionSelect renders the SELECT that calls a declared
// PostgreSQL database function with named-argument notation.
//
// The rendering rule lives in internal/dbcallexpr so the read-only plan and the
// physical runner cannot disagree about the call text. The function body and its
// IN/OUT signature are NOT read here: this builder assumes the database object
// has IN parameters with the declared names and returns a rowset. That
// assumption is a declared boundary, not an observation.
func BuildDatabaseFunctionSelect(realizationDef realization.ContractQueryCallableRealization) (string, error) {
	invocation, err := dbcallexpr.Render(realizationDef.Provider, realizationDef)
	if err != nil {
		return "", err
	}
	return invocation.CallText, nil
}

// CallableRunner performs a declared PostgreSQL database function call through
// the same SQL runner native SQL uses.
//
// A PostgreSQL stored procedure invoked with CALL does not return a rowset, and
// a Contract Query realization needs one, so the procedure form is refused by
// name instead of being approximated. The refusal is part of the measured
// boundary, not a preference: executing CALL and then reading no rows would
// turn "this procedure returns nothing" into "this Query matched no row".
type CallableRunner struct {
	Runner sqlquery.Runner
}

var _ callablequery.Runner = CallableRunner{}

// ExecuteCallable renders the function SELECT and delegates binding and
// execution to the injected SQL runner.
func (r CallableRunner) ExecuteCallable(
	ctx context.Context,
	realizationDef realization.ContractQueryCallableRealization,
	parameters map[string]any,
) (callablequery.RawExecution, error) {
	if r.Runner == nil {
		return callablequery.RawExecution{}, fmt.Errorf("PostgreSQL callable runnerにSQL Runnerが指定されていません")
	}
	source, err := BuildDatabaseFunctionSelect(realizationDef)
	if err != nil {
		return callablequery.RawExecution{}, err
	}
	raw, err := r.Runner.ExecuteSQL(ctx, source, parameters)
	if err != nil {
		return callablequery.RawExecution{}, err
	}
	return callablequery.RawExecution{Result: raw.Result, Payload: raw.Payload}, nil
}
