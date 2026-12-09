package validation

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

// callableValidationWorld reuses the accepted native SQL world and moves the
// realization to the callable form. The Database, Contract, Query and result
// Data stay the same, so a diagnostic here is about the callable declaration and
// not about a different World shape.
func callableValidationWorld() ir.World {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations = nil
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderOracle,
		Form:     realization.DBExecutionFormStoredProcedure,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs:   []realization.ContractQueryInputParameterMapping{{Input: "id", Parameter: "customer_id"}},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			{Column: "NAME", Attribute: "customer.customer.name"},
		},
	}}
	return world
}

func TestAConsistentCallableRealizationHasNoDiagnostics(t *testing.T) {
	world := callableValidationWorld()
	if diagnostics := ValidateContractQueryCallableRealizations(world); len(diagnostics) != 0 {
		t.Fatalf("a consistent callable realization produced diagnostics: %#v", diagnostics)
	}
}

func TestCallableRealizationCodesAreProduced(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ir.World)
		want   string
	}{
		{
			name: "unknown database",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Target.Database = "missing_db"
			},
			want: "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_DATABASE",
		},
		{
			name: "unknown contract",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Target.Contract = "master_data.missing"
			},
			want: "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT",
		},
		{
			name: "unknown query",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Target.Query = "missing"
			},
			want: "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_QUERY",
		},
		{
			name: "duplicate realization",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations = append(w.ContractQueryCallableRealizations,
					w.ContractQueryCallableRealizations[0])
			},
			want: "DUPLICATE_CONTRACT_QUERY_CALLABLE_REALIZATION",
		},
		{
			name: "mapping does not agree with the signature",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Inputs = nil
			},
			want: "INVALID_CONTRACT_QUERY_CALLABLE_REALIZATION",
		},
		{
			name: "result attribute outside the result Data",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].ResultColumns = append(
					w.ContractQueryCallableRealizations[0].ResultColumns,
					query.ResultColumnMapping{Column: "NOTE", Attribute: "customer.customer.note"})
			},
			want: "CONTRACT_QUERY_CALLABLE_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			world := callableValidationWorld()
			testCase.mutate(&world)
			assertHasDiagnostic(t, ValidateContractQueryCallableRealizations(world), testCase.want)
		})
	}
}

// The shared data-access validation path must include the callable declaration,
// otherwise `tei validate` stays silent about a callable realization that its
// own CLI plan would report as invalid.
func TestDataAccessValidationIncludesCallableRealizations(t *testing.T) {
	world := callableValidationWorld()
	world.ContractQueryCallableRealizations[0].Inputs = nil

	diagnostics := validateApplicationDataAccessContracts(world)
	assertHasDiagnostic(t, diagnostics, "INVALID_CONTRACT_QUERY_CALLABLE_REALIZATION")
}
