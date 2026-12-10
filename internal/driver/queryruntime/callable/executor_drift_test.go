package callablequery_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/driver/queryresult"
	callablequery "tei/internal/driver/queryruntime/callable"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

type recordingRunner struct {
	calls int
}

func (r *recordingRunner) ExecuteCallable(context.Context, realization.ContractQueryCallableRealization, map[string]any) (callablequery.RawExecution, error) {
	r.calls++
	return callablequery.RawExecution{Result: queryresult.RawResult{Columns: []string{"customer_id"}, Rows: [][]any{{int64(1)}}}, Payload: nil}, nil
}

// TestCallableExecutorRefusesAStaleContractRevision is the execution-boundary
// half of the contract-drift rule: the plan refuses a stale realization as a
// candidate, and the executor refuses to carry the same known mismatch to the
// Runner. The evidence is that the Runner is never called; the refusal names
// the stale revision. An unbound revision keeps its explicit "not checked"
// meaning and stays runnable.
func TestCallableExecutorRefusesAStaleContractRevision(t *testing.T) {
	contract := database.QueryContract{
		Name:              "find_by_id",
		Inputs:            []database.QueryInput{{Name: "id", Type: "customer.customer_id"}},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	runner := &recordingRunner{}
	executor := callablequery.Executor{
		Provider: environment.ProviderPostgres,
		Realizations: []realization.ContractQueryCallableRealization{{
			Target:   target,
			Provider: environment.ProviderPostgres,
			Form:     realization.DBExecutionFormDatabaseFunction,
			Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "customer_id"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "customer_id", Attribute: "customer.customer.customer_id"},
			},
			ContractRevision: "sha256:authored-against-an-older-signature",
		}},
		Runner: runner,
	}

	_, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(1)})
	if err == nil {
		t.Fatal("a stale realization reached the Runner")
	}
	if runner.calls != 0 {
		t.Fatalf("the Runner was called %d times for a stale realization, want 0", runner.calls)
	}
	if !strings.Contains(err.Error(), "sha256:authored-against-an-older-signature") || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("the refusal does not name the stale revision: %v", err)
	}

	// The same declaration with no declared revision keeps its explicit
	// "not checked" meaning and stays runnable.
	executor.Realizations[0].ContractRevision = ""
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(1)}); err != nil {
		t.Fatalf("an unbound revision was refused: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("the Runner was called %d times for an unbound revision, want 1", runner.calls)
	}
}
