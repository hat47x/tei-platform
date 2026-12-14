package callablequery

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/driver/queryresult"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

// callableExecutorFixture is one Contract Query, one database function
// realization and one stored procedure realization for the same target and
// provider. The expected answers below are written from the rule "the same
// target+provider must name exactly one callable" and not from the executor.
func callableExecutorFixture() (database.QueryContract, []realization.ContractQueryCallableRealization) {
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	base := realization.ContractQueryCallableRealization{
		Target: realization.ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
		Provider: environment.ProviderPostgres,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			{Column: "NAME", Attribute: "customer.customer.name"},
		},
	}
	function := base
	function.Form = realization.DBExecutionFormDatabaseFunction
	function.Callable = realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"}
	procedure := base
	procedure.Form = realization.DBExecutionFormStoredProcedure
	procedure.Callable = realization.ContractQueryCallable{Schema: "customer_api", Name: "read_customer"}
	return contract, []realization.ContractQueryCallableRealization{function, procedure}
}

type fakeCallableRunner struct {
	calls          int
	realization    realization.ContractQueryCallableRealization
	parameters     map[string]any
	raw            queryresult.RawResult
	err            error
	observedParams []string
}

func (f *fakeCallableRunner) ExecuteCallable(_ context.Context, realizationDef realization.ContractQueryCallableRealization, parameters map[string]any) (RawExecution, error) {
	f.calls++
	f.realization = realizationDef
	f.parameters = parameters
	keys := make([]string, 0, len(parameters))
	for key := range parameters {
		keys = append(keys, key)
	}
	f.observedParams = keys
	if f.err != nil {
		return RawExecution{}, f.err
	}
	return RawExecution{Result: f.raw, Payload: map[string]any{"observed": true}}, nil
}

func TestCallableExecutorRunsTheOnlyFunctionAndMapsTheResult(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	// Keep exactly one callable for the pair, as a Workspace may only declare one.
	realizations = realizations[:1]
	runner := &fakeCallableRunner{raw: queryresult.RawResult{
		Columns: []string{"CUSTOMER_ID", "NAME"},
		Rows:    [][]any{{int64(42), "Ada"}},
	}}
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: realizations,
		Runner:       runner,
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	result, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err != nil {
		t.Fatalf("a declared function realization did not execute: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls = %d, want 1", runner.calls)
	}
	if len(runner.parameters) != 1 || runner.parameters["customer_id"] != int64(42) {
		t.Fatalf("runtime input was not mapped through the declared parameter name: %#v", runner.parameters)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("result rows = %d, want 1", len(result.Rows))
	}
	if result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("raw result was not mapped through the declared result columns: %#v", result.Rows[0].Attributes)
	}
	if result.Rows[0].Attributes["customer.customer.name"] != "Ada" {
		t.Fatalf("the second result column was not mapped: %#v", result.Rows[0].Attributes)
	}
	if result.Payload == nil {
		t.Fatalf("the runner's non-secret payload was dropped")
	}
}

func TestCallableExecutorRefusesAmbiguousCallablesForOnePair(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: realizations,
		Runner:       &fakeCallableRunner{},
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(err.Error(), "callable realizationが複数あります") {
		t.Fatalf("two callable realizations for one pair were not refused: %v", err)
	}
}

func TestCallableExecutorHonorsExplicitForm(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	target := realizations[0].Target
	runner := &fakeCallableRunner{raw: queryresult.RawResult{
		Columns: []string{"CUSTOMER_ID", "NAME"},
		Rows:    [][]any{{int64(42), "Ada"}},
	}}
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Form:         realization.DBExecutionFormDatabaseFunction,
		Realizations: realizations,
		Runner:       runner,
	}
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)}); err != nil {
		t.Fatalf("procedure declaration blocked an explicitly selected function: %v", err)
	}
	if runner.calls != 1 || runner.realization.Callable.Name != "find_customer" {
		t.Fatalf("wrong callable reached the runner: calls=%d realization=%#v", runner.calls, runner.realization)
	}
	runner.calls = 0
	executor.Realizations = append(realizations, realizations[0])
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)}); err == nil || runner.calls != 0 {
		t.Fatalf("duplicate selected form was not refused before the runner: calls=%d err=%v", runner.calls, err)
	}
	executor.Realizations = realizations[1:2]
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)}); err == nil || runner.calls != 0 {
		t.Fatalf("absent selected form fell back to procedure: calls=%d err=%v", runner.calls, err)
	}
}

func TestCallableExecutorRefusesAnAbsentCallable(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	executor := Executor{
		Provider:     environment.ProviderSQLite, // no realization for this provider
		Realizations: realizations,
		Runner:       &fakeCallableRunner{},
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(err.Error(), "callable realizationがありません") {
		t.Fatalf("an absent realization was not refused: %v", err)
	}
}

func TestCallableExecutorRefusesTheNativeSQLForm(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	notCallable := realizations[0]
	notCallable.Form = realization.DBExecutionFormNativeSQL
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: []realization.ContractQueryCallableRealization{notCallable},
		Runner:       &fakeCallableRunner{},
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(err.Error(), "手続き・関数ではありません") {
		t.Fatalf("a native SQL form was executed as a callable: %v", err)
	}
}

func TestCallableExecutorRefusesAnInvalidContractMapping(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	realizations[0].Inputs = nil
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: realizations,
		Runner:       &fakeCallableRunner{},
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(err.Error(), "を実行できません") {
		t.Fatalf("a realization that contradicts the Query signature was executed: %v", err)
	}
}

func TestCallableExecutorRefusesMissingInputWithoutReachingTheRunner(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	runner := &fakeCallableRunner{}
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: realizations,
		Runner:       runner,
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "runtime値がありません") {
		t.Fatalf("a missing runtime input was not refused: %v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("the runner was called for an input error: calls=%d", runner.calls)
	}
}

func TestCallableExecutorRefusesARawResultThatDoesNotMatchTheMapping(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	runner := &fakeCallableRunner{raw: queryresult.RawResult{
		Columns: []string{"CUSTOMER_ID", "SURNAME"},
		Rows:    [][]any{{int64(42), "Ada"}},
	}}
	executor := Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: realizations,
		Runner:       runner,
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(err.Error(), "Semantic rowへ変換できません") {
		t.Fatalf("a raw result that does not match the declared columns was accepted: %v", err)
	}
}

func TestCallableExecutorRefusesMissingRunnerAndGenericProvider(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}

	executor := Executor{Provider: environment.ProviderPostgres, Realizations: realizations}
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)}); err == nil || !strings.Contains(err.Error(), "callable Runnerが指定されていません") {
		t.Fatalf("a missing runner was accepted: %v", err)
	}

	executor = Executor{Provider: environment.ProviderGeneric, Realizations: realizations, Runner: &fakeCallableRunner{}}
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(42)}); err == nil || !strings.Contains(err.Error(), "実行に使用できません") {
		t.Fatalf("the generic provider was accepted: %v", err)
	}
}

func TestCallableExecutorRefusesAnIncompleteTarget(t *testing.T) {
	contract, realizations := callableExecutorFixture()
	realizations = realizations[:1]
	executor := Executor{Provider: environment.ProviderPostgres, Realizations: realizations, Runner: &fakeCallableRunner{}}
	if _, err := executor.ExecuteContractQuery(context.Background(), realization.ContractQueryTarget{}, contract, map[string]any{"id": int64(42)}); err == nil || !strings.Contains(err.Error(), "target identityが不完全") {
		t.Fatalf("an incomplete target was accepted: %v", err)
	}
}
