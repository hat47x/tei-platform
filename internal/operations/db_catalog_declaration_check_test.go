package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

func catalogCheckWorld() ir.World {
	callable := func(form realization.DBExecutionForm, schema, name string, parameters ...string) realization.ContractQueryCallableRealization {
		inputs := make([]realization.ContractQueryInputParameterMapping, 0, len(parameters))
		for index, parameter := range parameters {
			inputs = append(inputs, realization.ContractQueryInputParameterMapping{
				Input:     core.LocalName("i" + string(rune('0'+index))),
				Parameter: parameter,
			})
		}
		return realization.ContractQueryCallableRealization{
			Target: realization.ContractQueryTarget{
				Database: "master_data",
				Contract: "master_data.customer",
				Query:    "find_by_id",
			},
			Provider: environment.ProviderPostgres,
			Form:     form,
			Callable: realization.ContractQueryCallable{Schema: schema, Name: name},
			Inputs:   inputs,
		}
	}
	return ir.World{
		ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{
			callable(realization.DBExecutionFormDatabaseFunction, "customer_api", "find_customer", "p_customer_id"),
			callable(realization.DBExecutionFormDatabaseFunction, "customer_api", "missing_function", "p_customer_id"),
		},
	}
}

func catalogCheckRoutines() []DBCatalogRoutine {
	return []DBCatalogRoutine{
		{Schema: "customer_api", Name: "find_customer", Kind: "function", Arguments: "p_customer_id bigint", Result: "TABLE(customer_id bigint, name text)", Volatility: "stable", ReturnsRowset: true},
		{Schema: "customer_api", Name: "total", Kind: "function", Arguments: "amount numeric(12,3)", Result: "numeric", Volatility: "immutable", ReturnsRowset: false},
		{Schema: "customer_api", Name: "maintain", Kind: "procedure", Arguments: "", Result: "", Volatility: "volatile", ReturnsRowset: false},
		{Schema: "customer_api", Name: "scalar_total", Kind: "function", Arguments: "p_amount numeric(12,3)", Result: "numeric", Volatility: "immutable", ReturnsRowset: false},
	}
}

func findCatalogCheck(checks []DBCatalogDeclarationCheck, catalogObject string) (DBCatalogDeclarationCheck, bool) {
	for _, check := range checks {
		if check.CatalogObject == catalogObject {
			return check, true
		}
	}
	return DBCatalogDeclarationCheck{}, false
}

func TestCheckCallableDeclarationsReportsCurrentAndMissing(t *testing.T) {
	checks := CheckCallableDeclarations(catalogCheckWorld(), catalogCheckRoutines(), environment.ProviderPostgres)
	if len(checks) != 2 {
		t.Fatalf("checks = %d, want 2", len(checks))
	}
	current, found := findCatalogCheck(checks, "customer_api.find_customer")
	if !found || current.Status != DBCatalogCheckCurrent {
		t.Fatalf("the existing function was not reported current: %#v", checks)
	}
	if len(current.DeclaredParameters) != 1 || current.DeclaredParameters[0] != "p_customer_id" {
		t.Fatalf("declared parameters changed: %#v", current)
	}
	missing, found := findCatalogCheck(checks, "customer_api.missing_function")
	if !found || missing.Status != DBCatalogCheckObjectMissing {
		t.Fatalf("a missing object was not reported: %#v", checks)
	}
}

func TestCheckCallableDeclarationsDetectsArgumentKindAndRowsetGaps(t *testing.T) {
	callable := func(form realization.DBExecutionForm, name string) realization.ContractQueryCallableRealization {
		return realization.ContractQueryCallableRealization{
			Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
			Provider: environment.ProviderPostgres,
			Form:     form,
			Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: name},
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "p_unknown_parameter"},
			},
		}
	}
	procedure := realization.ContractQueryCallableRealization{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormStoredProcedure,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "maintain"},
	}
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{
		callable(realization.DBExecutionFormDatabaseFunction, "total"),
		callable(realization.DBExecutionFormDatabaseFunction, "maintain"),
		procedure,
	}}
	checks := CheckCallableDeclarations(world, catalogCheckRoutines(), environment.ProviderPostgres)
	if len(checks) != 3 {
		t.Fatalf("checks = %d, want 3", len(checks))
	}
	byKey := map[string]DBCatalogDeclarationCheck{}
	for _, check := range checks {
		byKey[string(check.Form)+"/"+check.CatalogObject] = check
	}
	if got := byKey["database-function/customer_api.total"]; got.Status != DBCatalogCheckArgumentMissing {
		t.Fatalf("an unnamed parameter was reported as matched: %#v", got)
	}
	if got := byKey["database-function/customer_api.maintain"]; got.Status != DBCatalogCheckKindMismatch {
		t.Fatalf("a function form over a procedure was not reported: %#v", got)
	}
	if got := byKey["stored-procedure/customer_api.maintain"]; got.Status != DBCatalogCheckDeclaredNotExecutable {
		t.Fatalf("a matching procedure was accepted as current: %#v", got)
	}
}

func TestStructuredCatalogInputCoverage(t *testing.T) {
	cases := []struct {
		name      string
		declared  []string
		signature DBCatalogInputSignature
		want      string
	}{
		{"required input missing", []string{"p_id"}, DBCatalogInputSignature{Names: []string{"p_id", "p_other"}, RequiredCount: 2}, DBCatalogCheckArgumentMissing},
		{"default omitted", []string{"p_id"}, DBCatalogInputSignature{Names: []string{"p_id", "p_other"}, RequiredCount: 1}, ""},
		{"output is not input", []string{"out_value"}, DBCatalogInputSignature{Names: []string{"p_id"}, RequiredCount: 1}, DBCatalogCheckArgumentMissing},
		{"unnamed required input", []string{"p_id"}, DBCatalogInputSignature{Names: []string{"p_id", ""}, RequiredCount: 2}, DBCatalogCheckArgumentMissing},
		{"no inputs", nil, DBCatalogInputSignature{}, ""},
		{"variadic unverified", []string{"p_id"}, DBCatalogInputSignature{Names: []string{"p_id"}, RequiredCount: 1, Variadic: true}, DBCatalogCheckArgumentShapeUnverified},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, reasons := checkStructuredCatalogInputs(tc.declared, tc.signature)
			if status != tc.want || (status != "" && len(reasons) == 0) {
				t.Fatalf("status %q, reasons %v, want %q", status, reasons, tc.want)
			}
		})
	}
}

func TestStructuredCatalogOutputNames(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outputs []string
		want    string
		reason  string
	}{
		{"named outputs", []string{"customer_id", "customer name"}, DBCatalogCheckCurrent, "not a body or type match"},
		{"reordered outputs", []string{"customer name", "customer_id"}, DBCatalogCheckCurrent, "not a body or type match"},
		{"unmapped outputs", []string{"customer_id", "customer name", "audit"}, DBCatalogCheckResultColumnUnmapped, "audit"},
		{"unnamed and extra outputs", []string{"customer_id", "customer name", "", "audit"}, DBCatalogCheckCurrent, "not fully checked"},
		{"renamed output", []string{"customer_id", "other_name"}, DBCatalogCheckResultColumnMissing, "customer name"},
		{"unnamed output", []string{"customer_id", ""}, DBCatalogCheckCurrent, "not fully checked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := DBCatalogDeclarationCheck{DeclaredResultColumns: []string{"customer_id", "customer name"}}
			routine := DBCatalogRoutine{Kind: "function", ReturnsRowset: true, Result: "SETOF record", OutputNames: tc.outputs}
			setDBCatalogDeclarationStatus(&check, routine, realization.DBExecutionFormDatabaseFunction)
			if check.Status != tc.want || !strings.Contains(strings.Join(check.Reasons, " "), tc.reason) {
				t.Fatalf("output check = %#v, want %s / %s", check, tc.want, tc.reason)
			}
		})
	}
}

func TestCatalogCompositeResultColumns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		columns []string
		outputs []string
		want    string
		reason  string
	}{
		{"direct named composite", []string{"customer_id", "customer name"}, nil, DBCatalogCheckCurrent, "composite result columns"},
		{"reordered composite", []string{"customer name", "customer_id"}, nil, DBCatalogCheckCurrent, "composite result columns"},
		{"unmapped composite column", []string{"customer_id", "customer name", "audit"}, nil, DBCatalogCheckResultColumnUnmapped, "audit"},
		{"composite takes precedence over OUT wrapper", []string{"customer_id", "customer name"}, []string{"wrapper"}, DBCatalogCheckCurrent, "composite result columns"},
		{"renamed column", []string{"customer_id", "other_name"}, nil, DBCatalogCheckResultColumnMissing, "customer name"},
		{"case sensitive", []string{"customer_id", "Customer name"}, nil, DBCatalogCheckResultColumnMissing, "customer name"},
		{"observed empty composite", []string{}, nil, DBCatalogCheckResultColumnMissing, "customer_id"},
		{"unknown dynamic record", nil, nil, DBCatalogCheckCurrent, "was not checked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := DBCatalogDeclarationCheck{DeclaredResultColumns: []string{"customer_id", "customer name"}}
			routine := DBCatalogRoutine{
				Kind:                   "function",
				ReturnsRowset:          true,
				Result:                 "SETOF record",
				OutputNames:            tc.outputs,
				CompositeResultColumns: tc.columns,
			}
			setDBCatalogDeclarationStatus(&check, routine, realization.DBExecutionFormDatabaseFunction)
			if check.Status != tc.want || !strings.Contains(strings.Join(check.Reasons, " "), tc.reason) {
				t.Fatalf("composite output check = %#v, want %s / %s", check, tc.want, tc.reason)
			}
		})
	}
}

func TestCatalogStructuredResultRenameReportsBothDirections(t *testing.T) {
	check := DBCatalogDeclarationCheck{DeclaredResultColumns: []string{"customer_id", "name"}}
	routine := DBCatalogRoutine{Kind: "function", ReturnsRowset: true, OutputNames: []string{"customer_id", "renamed"}}
	setDBCatalogDeclarationStatus(&check, routine, realization.DBExecutionFormDatabaseFunction)
	if check.Status != DBCatalogCheckResultColumnMissing || len(check.Reasons) != 2 ||
		!strings.Contains(check.Reasons[0], "name") || !strings.Contains(check.Reasons[1], "renamed") {
		t.Fatalf("rename did not expose both directions: %#v", check)
	}
}

func TestCatalogDeclarationCheckRespectsObservationScope(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		filter string
		rows   int
		want   string
	}{
		{"qualified present", "customer_api", "customer_api", 1, DBCatalogCheckCurrent},
		{"qualified missing", "customer_api", "customer_api", 0, DBCatalogCheckObjectMissing},
		{"qualified outside", "customer_api", "other", 1, DBCatalogCheckScopeUnverified},
		{"unqualified single match", "", "customer_api", 1, DBCatalogCheckScopeUnverified},
		{"unqualified no match", "", "customer_api", 0, DBCatalogCheckScopeUnverified},
		{"unqualified observed overload", "", "customer_api", 2, DBCatalogCheckObjectAmbiguous},
		{"system schema excluded", "pg_catalog", "", 0, DBCatalogCheckScopeUnverified},
		{"information schema excluded", "information_schema", "", 0, DBCatalogCheckScopeUnverified},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := catalogCheckWorld()
			world.ContractQueryCallableRealizations = world.ContractQueryCallableRealizations[:1]
			world.ContractQueryCallableRealizations[0].Callable.Schema = tc.schema
			routine := catalogCheckRoutines()[0]
			routines := make([]DBCatalogRoutine, tc.rows)
			for i := range routines {
				routines[i] = routine
			}
			checks := CheckCallableDeclarationsInSchema(world, routines, environment.ProviderPostgres, tc.filter)
			if len(checks) != 1 || checks[0].Status != tc.want || len(checks[0].Reasons) == 0 {
				t.Fatalf("scope check = %#v, want %s", checks, tc.want)
			}
		})
	}
}

func TestCheckCallableDeclarationsReportsAmbiguousSchema(t *testing.T) {
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Name: "find_customer"},
	}}}
	routines := []DBCatalogRoutine{
		{Schema: "a", Name: "find_customer", Kind: "function", Arguments: "", Result: "TABLE(x bigint)", ReturnsRowset: true},
		{Schema: "b", Name: "find_customer", Kind: "function", Arguments: "", Result: "TABLE(x bigint)", ReturnsRowset: true},
	}
	checks := CheckCallableDeclarations(world, routines, environment.ProviderPostgres)
	if len(checks) != 1 || checks[0].Status != DBCatalogCheckObjectAmbiguous {
		t.Fatalf("an unqualified name with two matches was not reported ambiguous: %#v", checks)
	}
}

func TestCheckCallableDeclarationsIgnoresOtherProvidersAndSorts(t *testing.T) {
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{
		{Target: realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "b_query"}, Provider: environment.ProviderPostgres, Form: realization.DBExecutionFormDatabaseFunction, Callable: realization.ContractQueryCallable{Schema: "s", Name: "b"}},
		{Target: realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "a_query"}, Provider: environment.ProviderPostgres, Form: realization.DBExecutionFormDatabaseFunction, Callable: realization.ContractQueryCallable{Schema: "s", Name: "a"}},
		{Target: realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "a_query"}, Provider: environment.ProviderSQLite, Form: realization.DBExecutionFormDatabaseFunction, Callable: realization.ContractQueryCallable{Schema: "s", Name: "a"}},
	}}
	checks := CheckCallableDeclarations(world, nil, environment.ProviderPostgres)
	if len(checks) != 2 {
		t.Fatalf("checks = %d, want 2 for the selected provider: %#v", len(checks), checks)
	}
	if checks[0].Query != "a_query" || checks[1].Query != "b_query" {
		t.Fatalf("checks are not ordered: %#v", checks)
	}
	for _, check := range checks {
		if check.Status != DBCatalogCheckObjectMissing {
			t.Fatalf("an object missing from a nil catalog was not reported: %#v", check)
		}
	}
}

func TestCatalogArgumentNamesIgnoreTypeModifierCommas(t *testing.T) {
	names := catalogArgumentNames("p_amount numeric(12,3), p_note text, bigint")
	if len(names) != 2 || names[0] != "p_amount" || names[1] != "p_note" {
		t.Fatalf("argument names changed: %#v", names)
	}
	if got := catalogArgumentNames(""); got != nil {
		t.Fatalf("empty arguments produced names: %#v", got)
	}
	if got := missingDeclaredParameters([]string{"p_amount"}, "p_amount numeric(12,3)"); len(got) != 0 {
		t.Fatalf("a declared parameter inside a modified type was reported missing: %#v", got)
	}
	if got := missingDeclaredParameters([]string{"p_id"}, "p_id2 bigint"); len(got) != 1 || got[0] != "p_id" {
		t.Fatalf("a substring match was accepted: %#v", got)
	}
}

func TestCatalogDeclarationCheckReasonsNameTheGap(t *testing.T) {
	checks := CheckCallableDeclarations(catalogCheckWorld(), catalogCheckRoutines(), environment.ProviderPostgres)
	for _, check := range checks {
		if check.Status == DBCatalogCheckObjectMissing && len(check.Reasons) == 0 {
			t.Fatalf("a missing object has no reason: %#v", check)
		}
		if check.Status != DBCatalogCheckObjectMissing && !strings.Contains(strings.Join(check.Reasons, " "), "not") {
			// The current status explicitly says what it does not establish.
			t.Fatalf("a status has no boundary reason: %#v", check)
		}
	}
}

// TestCheckCallableDeclarationsReportsNotARowset covers the function form over a
// catalog routine that answers a scalar, not a rowset.
func TestCheckCallableDeclarationsReportsNotARowset(t *testing.T) {
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "scalar_total"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "amount", Parameter: "p_amount"},
		},
	}}}
	checks := CheckCallableDeclarations(world, catalogCheckRoutines(), environment.ProviderPostgres)
	if len(checks) != 1 || checks[0].Status != DBCatalogCheckNotRowset {
		t.Fatalf("a scalar function was accepted as a rowset: %#v", checks)
	}
	if len(checks[0].Reasons) == 0 {
		t.Fatalf("a not-a-rowset status has no reason: %#v", checks[0])
	}
}

func TestCatalogResultColumnNames(t *testing.T) {
	names, parseable := catalogResultColumnNames("TABLE(customer_id bigint, name text)")
	if !parseable || len(names) != 2 || names[0] != "customer_id" || names[1] != "name" {
		t.Fatalf("TABLE result names changed: %#v parseable=%v", names, parseable)
	}
	if _, parseable := catalogResultColumnNames("SETOF record"); parseable {
		t.Fatalf("SETOF record was parsed as named columns")
	}
	if _, parseable := catalogResultColumnNames("numeric"); parseable {
		t.Fatalf("a scalar result was parsed as named columns")
	}
	if missing, parseable := missingDeclaredResultColumns([]string{"missing_column"}, "TABLE(customer_id bigint)"); !parseable || len(missing) != 1 {
		t.Fatalf("a declared column missing from TABLE was not reported: %#v parseable=%v", missing, parseable)
	}
	if missing, parseable := missingDeclaredResultColumns([]string{"customer_id"}, "TABLE(customer_id bigint)"); !parseable || len(missing) != 0 {
		t.Fatalf("a present declared column was reported missing: %#v parseable=%v", missing, parseable)
	}
}

func TestCheckCallableDeclarationsReportsMissingResultColumn(t *testing.T) {
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "missing_column", Attribute: "customer.customer.name"},
		},
	}}}
	checks := CheckCallableDeclarations(world, catalogCheckRoutines(), environment.ProviderPostgres)
	if len(checks) != 1 || checks[0].Status != DBCatalogCheckResultColumnMissing {
		t.Fatalf("a declared result column missing from TABLE was not reported: %#v", checks)
	}
	if len(checks[0].DeclaredResultColumns) != 1 || checks[0].DeclaredResultColumns[0] != "missing_column" {
		t.Fatalf("declared result columns were not carried: %#v", checks[0])
	}
	if len(checks[0].Reasons) == 0 || !strings.Contains(strings.Join(checks[0].Reasons, " "), "missing_column") {
		t.Fatalf("the missing result column was not named: %#v", checks[0])
	}
}
