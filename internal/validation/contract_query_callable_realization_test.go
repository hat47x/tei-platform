package validation

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic"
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
			{Column: persistedCustomerColumn, Attribute: "customer.customer.customer_id"},
			{Column: persistedNameColumn, Attribute: "customer.customer.name"},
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
			name: "ambiguous database",
			mutate: func(w *ir.World) {
				w.Databases = append(w.Databases, w.Databases[0])
			},
			want: "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_DATABASE",
		},
		{
			name: "unknown contract",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Target.Contract = "master_data.missing"
			},
			want: "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT",
		},
		{
			name: "ambiguous contract",
			mutate: func(w *ir.World) {
				w.Databases[0].Contracts = append(w.Databases[0].Contracts, w.Databases[0].Contracts[0])
			},
			want: "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT",
		},
		{
			name: "unknown query",
			mutate: func(w *ir.World) {
				w.ContractQueryCallableRealizations[0].Target.Query = "missing"
			},
			want: "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_QUERY",
		},
		{
			name: "ambiguous query",
			mutate: func(w *ir.World) {
				queryContract := w.Databases[0].Contracts[0].Queries[0]
				w.Databases[0].Contracts[0].Queries = append(w.Databases[0].Contracts[0].Queries, queryContract)
			},
			want: "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_QUERY",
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

// persistedCallableWorld is the consistent world above, with the persistence
// mapping that creates the two columns the Query returns.
func persistedCallableWorld() ir.World {
	world := callableValidationWorld()
	world.Persistence = []persistence.Mapping{{
		ID: "master_data.customer", Database: "master_data", SemanticData: "customer.customer",
		Table: "public.customer",
		Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: persistedCustomerColumn,
				Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: "customer.customer.name", Column: persistedNameColumn,
				Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
		},
	}}
	return world
}

func TestACallableColumnTheSchemaDoesNotCreateIsRefused(t *testing.T) {
	// The same rule the native SQL form holds: a column the persistence mapping
	// does not store is a warning (the attribute arrives as not read), and a
	// column the mapping stores under another name is an error (the read names a
	// column the Desired Schema does not create).
	missing := persistedCallableWorld()
	missing.Semantics[0].Data[0].Attributes = append(missing.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "customer.customer.note", Symbol: "note", TypeRef: "std.text"})
	missing.ContractQueryCallableRealizations[0].ResultColumns = append(
		missing.ContractQueryCallableRealizations[0].ResultColumns,
		query.ResultColumnMapping{Column: "NOTE", Attribute: "customer.customer.note"})

	renamed := persistedCallableWorld()
	renamed.ContractQueryCallableRealizations[0].ResultColumns[1].Column = "SURNAME"

	cases := []struct {
		name     string
		world    ir.World
		wanted   bool
		severity Severity
	}{
		{"the read names the stored columns", persistedCallableWorld(), false, ""},
		{"a column the mapping does not store", missing, true, Warning},
		{"a column the mapping stores elsewhere", renamed, true, Error},
	}
	code := "CONTRACT_QUERY_CALLABLE_RESULT_COLUMN_NOT_PERSISTED"
	for _, testCase := range cases {
		diagnostics := ValidateContractQueryCallableRealizations(testCase.world)
		matched := false
		for _, diagnostic := range diagnostics {
			if diagnostic.Code != code {
				continue
			}
			matched = true
			if diagnostic.Severity != testCase.severity {
				t.Fatalf("%s: severity = %v, want %v", testCase.name, diagnostic.Severity, testCase.severity)
			}
		}
		if matched != testCase.wanted {
			t.Fatalf("%s: %s present = %v, want %v", testCase.name, code, matched, testCase.wanted)
		}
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
