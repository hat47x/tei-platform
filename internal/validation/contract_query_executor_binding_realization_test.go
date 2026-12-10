package validation

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

func executorBindingValidationTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
}

func executorBindingValidationContract() database.QueryContract {
	return database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
}

func executorBindingSQLRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target:   executorBindingValidationTarget(),
		Provider: environment.ProviderPostgres,
		Source:   "select CUSTOMER_ID from CUSTOMER_MASTER where CUSTOMER_ID = :customer_id",
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
		},
	}
}

func executorBindingCallableRealization(form realization.DBExecutionForm) realization.ContractQueryCallableRealization {
	return realization.ContractQueryCallableRealization{
		Target:   executorBindingValidationTarget(),
		Provider: environment.ProviderPostgres,
		Form:     form,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
		},
	}
}

func executorBindingValidationWorld() ir.World {
	return ir.World{
		Environments: []environment.Environment{{
			ID: "development",
			Instances: []environment.DatabaseInstance{{
				ID:         "master_data.dev",
				Definition: "master_data",
				Provider:   environment.ProviderPostgres,
			}},
		}},
		Databases: []database.Database{{
			ID: "master_data",
			Contracts: []database.Contract{{
				ID:      "master_data.customer",
				Version: database.ContractVersion{Major: 1, Minor: 0},
				Queries: []database.QueryContract{executorBindingValidationContract()},
			}},
		}},
		ContractQuerySQLRealizations: []realization.ContractQuerySQLRealization{
			executorBindingSQLRealization(),
		},
		ContractQueryExecutorBindings: []realization.ContractQueryExecutorBinding{{
			Environment: "development",
			Instance:    "master_data.dev",
			Target:      executorBindingValidationTarget(),
			Executor:    "database.query.postgres",
		}},
	}
}

func TestAConsistentExecutorBindingHasNoDiagnostics(t *testing.T) {
	world := executorBindingValidationWorld()
	if diagnostics := ValidateContractQueryExecutorBindings(world); len(diagnostics) != 0 {
		t.Fatalf("a consistent executor binding produced diagnostics: %#v", diagnostics)
	}
}

func TestACallableExecutorBindingFindsItsFormRealization(t *testing.T) {
	world := executorBindingValidationWorld()
	world.ContractQuerySQLRealizations = nil
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{
		executorBindingCallableRealization(realization.DBExecutionFormDatabaseFunction),
	}
	world.ContractQueryExecutorBindings[0].Form = realization.DBExecutionFormDatabaseFunction
	if diagnostics := ValidateContractQueryExecutorBindings(world); len(diagnostics) != 0 {
		t.Fatalf("a callable binding with its form realization produced diagnostics: %#v", diagnostics)
	}
}

func TestExecutorBindingDiagnosticsAreProduced(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ir.World)
		code   string
	}{
		{
			name: "duplicate binding",
			mutate: func(w *ir.World) {
				w.ContractQueryExecutorBindings = append(w.ContractQueryExecutorBindings, w.ContractQueryExecutorBindings[0])
			},
			code: "DUPLICATE_CONTRACT_QUERY_EXECUTOR_BINDING",
		},
		{
			name:   "unknown environment",
			mutate: func(w *ir.World) { w.ContractQueryExecutorBindings[0].Environment = "missing" },
			code:   "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_ENVIRONMENT",
		},
		{
			name:   "ambiguous environment",
			mutate: func(w *ir.World) { w.Environments = append(w.Environments, w.Environments[0]) },
			code:   "AMBIGUOUS_CONTRACT_QUERY_EXECUTOR_BINDING_ENVIRONMENT",
		},
		{
			name:   "unknown instance",
			mutate: func(w *ir.World) { w.ContractQueryExecutorBindings[0].Instance = "missing.dev" },
			code:   "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_INSTANCE",
		},
		{
			name: "ambiguous instance",
			mutate: func(w *ir.World) {
				w.Environments[0].Instances = append(w.Environments[0].Instances, w.Environments[0].Instances[0])
			},
			code: "AMBIGUOUS_CONTRACT_QUERY_EXECUTOR_BINDING_INSTANCE",
		},
		{
			name: "unknown provider",
			mutate: func(w *ir.World) {
				w.Environments[0].Instances[0].Provider = environment.DatabaseProvider("unknown-db")
			},
			code: "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_PROVIDER",
		},
		{
			name: "unknown target database",
			mutate: func(w *ir.World) {
				w.ContractQueryExecutorBindings[0].Target.Database = "missing_db"
			},
			code: "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
		},
		{
			name: "unknown target contract",
			mutate: func(w *ir.World) {
				w.ContractQueryExecutorBindings[0].Target.Contract = "master_data.missing"
			},
			code: "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
		},
		{
			name: "unknown target query",
			mutate: func(w *ir.World) {
				w.ContractQueryExecutorBindings[0].Target.Query = "missing"
			},
			code: "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
		},
		{
			name: "unknown form",
			mutate: func(w *ir.World) {
				w.ContractQueryExecutorBindings[0].Form = realization.DBExecutionForm("native-sql-v2")
			},
			code: "UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_FORM",
		},
		{
			name:   "no realization for the selected form",
			mutate: func(w *ir.World) { w.ContractQuerySQLRealizations = nil },
			code:   "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION",
		},
		{
			name: "form mismatch between binding and realization",
			mutate: func(w *ir.World) {
				w.ContractQuerySQLRealizations = nil
				w.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{
					executorBindingCallableRealization(realization.DBExecutionFormDatabaseFunction),
				}
				w.ContractQueryExecutorBindings[0].Form = realization.DBExecutionFormStoredProcedure
			},
			code: "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_EXECUTOR",
		},
		{
			// A procedure realization that matches the stored-procedure binding
			// still cannot be executed: this binary declares procedures but
			// never runs them, so validate refuses the binding instead of
			// leaving the refusal to the read path.
			name: "stored-procedure binding is refused even with a matching realization",
			mutate: func(w *ir.World) {
				w.ContractQuerySQLRealizations = nil
				w.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{
					executorBindingCallableRealization(realization.DBExecutionFormStoredProcedure),
				}
				w.ContractQueryExecutorBindings[0].Form = realization.DBExecutionFormStoredProcedure
			},
			code: "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_EXECUTOR",
		},
		{
			// The callable executor composes the database-function form for
			// postgres only; an oracle instance cannot run it.
			name: "database-function binding on a provider without the callable capability",
			mutate: func(w *ir.World) {
				w.ContractQuerySQLRealizations = nil
				w.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{
					executorBindingCallableRealization(realization.DBExecutionFormDatabaseFunction),
				}
				w.ContractQueryExecutorBindings[0].Form = realization.DBExecutionFormDatabaseFunction
				for i := range w.Environments {
					for j := range w.Environments[i].Instances {
						w.Environments[i].Instances[j].Provider = environment.ProviderOracle
					}
				}
			},
			code: "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_EXECUTOR",
		},
		{
			name: "ambiguous realization for the selected pair",
			mutate: func(w *ir.World) {
				w.ContractQuerySQLRealizations = append(w.ContractQuerySQLRealizations, w.ContractQuerySQLRealizations[0])
			},
			code: "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_REALIZATION_AMBIGUOUS",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			world := executorBindingValidationWorld()
			testCase.mutate(&world)
			assertHasDiagnostic(t, ValidateContractQueryExecutorBindings(world), testCase.code)
		})
	}
}

// The binding validation is part of the shared data-access path that `tei
// validate` runs, so a binding that cannot be honoured appears there too.
func TestDataAccessValidationIncludesExecutorBindings(t *testing.T) {
	world := executorBindingValidationWorld()
	world.ContractQuerySQLRealizations = nil

	diagnostics := validateApplicationDataAccessContracts(world)
	assertHasDiagnostic(t, diagnostics, "CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION")
}

var _ = core.CanonicalID("")
