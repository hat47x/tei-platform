package driver_test

import (
	"context"
	"testing"

	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	callablequery "tei/internal/driver/queryruntime/callable"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

type referenceCallableRunner struct {
	calls       int
	realization realization.ContractQueryCallableRealization
	parameters  map[string]any
	result      callablequery.RawExecution
}

func (r *referenceCallableRunner) ExecuteCallable(
	_ context.Context,
	realizationDef realization.ContractQueryCallableRealization,
	parameters map[string]any,
) (callablequery.RawExecution, error) {
	r.calls++
	r.realization = realizationDef
	r.parameters = make(map[string]any, len(parameters))
	for key, value := range parameters {
		r.parameters[key] = value
	}
	return r.result, nil
}

// referenceCallableRealization names an existing database function that
// realizes the reference Contract Query. It is the callable counterpart of the
// SQL reference fixture: same target, same explicit input and result mappings,
// a physical object identity instead of SQL bytes.
func referenceCallableRealization() realization.ContractQueryCallableRealization {
	return realization.ContractQueryCallableRealization{
		Target: realization.ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
		Provider: environment.ProviderOracle,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
		},
	}
}

// TestReferenceContractQueryEnvironmentCompositionReachesCallableExecutor
// composes the existing environment resolver, the explicit executor binding and
// the callable executor, then reads a synthetic result. It proves the seam the
// product composition would use; it does NOT call a database, so the physical
// object's existence and its signature stay unverified.
func TestReferenceContractQueryEnvironmentCompositionReachesCallableExecutor(t *testing.T) {
	world := contractQueryEnvironmentWorld()
	world.ContractQuerySQLRealizations = nil
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{referenceCallableRealization()}
	runner := &referenceCallableRunner{
		result: callablequery.RawExecution{
			Result: queryresult.RawResult{
				Columns: []string{"CUSTOMER_ID"},
				Rows:    [][]any{{int64(42)}},
			},
			Payload: "synthetic-callable-evidence",
		},
	}
	executor := callablequery.Executor{
		Provider:     environment.ProviderOracle,
		Realizations: world.ContractQueryCallableRealizations,
		Runner:       runner,
	}
	registry := contractQueryExecutorRegistry("master_data.dev", executor)

	result, err := driver.NewResolver(world).ExecuteReferenceContractQueryInEnvironment(
		context.Background(),
		"development",
		"order_entry",
		"order_entry.customer_reference",
		customerMappedResult(),
		0,
		registry,
	)
	if err != nil {
		t.Fatalf("callable realizationをEnvironment compositionから実行できません: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("callable Runner calls = %d, want 1", runner.calls)
	}
	if runner.parameters["customer_id"] != int64(42) {
		t.Fatalf("Relation key → Contract input → 物理parameterの明示経路が切れています: %#v", runner.parameters)
	}
	if _, exists := runner.parameters["id"]; exists {
		t.Fatalf("Contract input名を物理parameterへ暗黙流用しています: %#v", runner.parameters)
	}
	if runner.realization.Callable.Identity() != "customer_api.find_customer" {
		t.Fatalf("Runnerへ渡したdatabase object identityが変わっています: %s", runner.realization.Callable.Identity())
	}
	if len(result.Execution.Result.Rows) != 1 || result.Execution.Result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("raw result → Semantic rowの明示mappingが切れています: %#v", result.Execution.Result.Rows)
	}
	if result.Execution.Result.Payload != "synthetic-callable-evidence" {
		t.Fatalf("provider固有Evidenceが失われています: %#v", result.Execution.Result.Payload)
	}
}
