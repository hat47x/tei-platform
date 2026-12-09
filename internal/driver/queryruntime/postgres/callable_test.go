package postgresquery

import (
	"context"
	"strings"
	"testing"

	"tei/internal/driver/queryresult"
	callablequery "tei/internal/driver/queryruntime/callable"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

func postgresCallableFixture() realization.ContractQueryCallableRealization {
	return realization.ContractQueryCallableRealization{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
			{Input: "tenant", Parameter: "tenant_code"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
		},
	}
}

// The expected call text is written from the Builder contract: a SELECT over
// the declared function, quoted identifiers, named-argument notation and one
// named placeholder per declared input in declaration order.
func TestBuildDatabaseFunctionSelectUsesNamedArgumentsInDeclarationOrder(t *testing.T) {
	source, err := BuildDatabaseFunctionSelect(postgresCallableFixture())
	if err != nil {
		t.Fatalf("a valid function realization was refused: %v", err)
	}
	want := `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id, "tenant_code" => :tenant_code)`
	if source != want {
		t.Fatalf("call text changed:\n got: %s\nwant: %s", source, want)
	}
}

func TestBuildDatabaseFunctionSelectSupportsAnUnqualifiedFunction(t *testing.T) {
	realizationDef := postgresCallableFixture()
	realizationDef.Callable.Schema = ""
	source, err := BuildDatabaseFunctionSelect(realizationDef)
	if err != nil {
		t.Fatalf("an unqualified function name was refused: %v", err)
	}
	want := `SELECT * FROM "find_customer"("customer_id" => :customer_id, "tenant_code" => :tenant_code)`
	if source != want {
		t.Fatalf("unqualified call text changed: %s", source)
	}
}

func TestBuildDatabaseFunctionSelectRefusesTheProcedureForm(t *testing.T) {
	realizationDef := postgresCallableFixture()
	realizationDef.Form = realization.DBExecutionFormStoredProcedure

	_, err := BuildDatabaseFunctionSelect(realizationDef)
	if err == nil || !strings.Contains(err.Error(), "database-function realizationだけ") {
		t.Fatalf("a procedure was rendered as a function SELECT: %v", err)
	}
}

func TestBuildDatabaseFunctionSelectRefusesCallTextInjection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*realization.ContractQueryCallableRealization)
	}{
		{"schema with a quote", func(r *realization.ContractQueryCallableRealization) { r.Callable.Schema = `x"; DROP` }},
		{"schema with uppercase", func(r *realization.ContractQueryCallableRealization) { r.Callable.Schema = "CustomerApi" }},
		{"name with a parenthesis", func(r *realization.ContractQueryCallableRealization) { r.Callable.Name = "find_customer()" }},
		{"name with a space", func(r *realization.ContractQueryCallableRealization) { r.Callable.Name = "find customer" }},
		{"parameter with a placeholder", func(r *realization.ContractQueryCallableRealization) { r.Inputs[0].Parameter = "customer_id;SELECT 1" }},
		{"parameter with uppercase", func(r *realization.ContractQueryCallableRealization) { r.Inputs[0].Parameter = "CustomerID" }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			realizationDef := postgresCallableFixture()
			testCase.mutate(&realizationDef)
			if _, err := BuildDatabaseFunctionSelect(realizationDef); err == nil {
				t.Fatalf("unusual identifier was accepted into call text: %#v", realizationDef)
			}
		})
	}
}

type recordingSQLRunner struct {
	source     string
	parameters map[string]any
	raw        sqlquery.RawExecution
	err        error
}

func (r *recordingSQLRunner) ExecuteSQL(_ context.Context, source string, parameters map[string]any) (sqlquery.RawExecution, error) {
	r.source = source
	r.parameters = parameters
	if r.err != nil {
		return sqlquery.RawExecution{}, r.err
	}
	return r.raw, nil
}

func TestCallableRunnerDelegatesBindingToTheSQLRunner(t *testing.T) {
	runner := &recordingSQLRunner{}
	callableRunner := CallableRunner{Runner: runner}
	if _, err := callableRunner.ExecuteCallable(context.Background(), postgresCallableFixture(), map[string]any{"customer_id": int64(42)}); err != nil {
		t.Fatalf("a valid function call failed: %v", err)
	}
	want := `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id, "tenant_code" => :tenant_code)`
	if runner.source != want {
		t.Fatalf("SQL runner did not receive the rendered call:\n got: %s\nwant: %s", runner.source, want)
	}
	if runner.parameters["customer_id"] != int64(42) {
		t.Fatalf("physical parameters were not forwarded unchanged: %#v", runner.parameters)
	}
}

func TestCallableRunnerRefusesMissingInnerRunner(t *testing.T) {
	if _, err := (CallableRunner{}).ExecuteCallable(context.Background(), postgresCallableFixture(), map[string]any{}); err == nil || !strings.Contains(err.Error(), "SQL Runnerが指定されていません") {
		t.Fatalf("a callable runner without an SQL runner was accepted: %v", err)
	}
}

func TestCallableRunnerKeepsPayloadAndResult(t *testing.T) {
	runner := &recordingSQLRunner{raw: sqlquery.RawExecution{
		Result: queryresult.RawResult{
			Columns: []string{"CUSTOMER_ID"},
			Rows:    [][]any{{int64(42)}},
		},
		Payload: map[string]any{"plan": "observed"},
	}}
	// The callable runner passes the SQL runner's observation through; the
	// executor above this layer confirms the mapping.
	out, err := (CallableRunner{Runner: runner}).ExecuteCallable(context.Background(), postgresCallableFixture(), map[string]any{})
	if err != nil {
		t.Fatalf("callable runner failed: %v", err)
	}
	if out.Payload == nil {
		t.Fatalf("the SQL runner's payload was dropped")
	}
	if len(out.Result.Columns) != 1 {
		t.Fatalf("the SQL runner's raw result was dropped: %#v", out.Result)
	}
}

var _ callablequery.Runner = CallableRunner{}
