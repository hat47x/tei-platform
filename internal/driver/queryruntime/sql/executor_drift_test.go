package sqlquery_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/driver/queryresult"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

type recordingSQLRunner struct {
	calls int
}

func (r *recordingSQLRunner) ExecuteSQL(context.Context, string, map[string]any) (sqlquery.RawExecution, error) {
	r.calls++
	return sqlquery.RawExecution{Result: queryresult.RawResult{Columns: []string{"customer_id"}, Rows: [][]any{{int64(1)}}}, Payload: nil}, nil
}

// TestSQLExecutorRefusesAStaleContractRevision pins the execution-boundary half
// of the contract-drift rule for the native SQL form: a realization authored
// against an older Contract signature is a known mismatch the plan refuses, so
// the executor refuses it before the Runner. An unbound revision stays runnable.
func TestSQLExecutorRefusesAStaleContractRevision(t *testing.T) {
	contract := database.QueryContract{
		Name:              "find_by_id",
		Inputs:            []database.QueryInput{{Name: "id", Type: "customer.customer_id"}},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	runner := &recordingSQLRunner{}
	executor := sqlquery.Executor{
		Provider: environment.ProviderPostgres,
		Realizations: []realization.ContractQuerySQLRealization{{
			Target:   target,
			Provider: environment.ProviderPostgres,
			Source:   "SELECT 1",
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
		t.Fatal("a stale SQL realization reached the Runner")
	}
	if runner.calls != 0 {
		t.Fatalf("the Runner was called %d times for a stale realization, want 0", runner.calls)
	}
	if !strings.Contains(err.Error(), "sha256:authored-against-an-older-signature") || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("the refusal does not name the stale revision: %v", err)
	}

	executor.Realizations[0].ContractRevision = ""
	if _, err := executor.ExecuteContractQuery(context.Background(), target, contract, map[string]any{"id": int64(1)}); err != nil {
		t.Fatalf("an unbound revision was refused: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("the Runner was called %d times for an unbound revision, want 1", runner.calls)
	}
}
