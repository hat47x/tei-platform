package dbcallexpr

import (
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

// The expected text is written from the rendering contract: a SELECT over the
// declared function, quoted identifiers, named-argument notation, and one named
// placeholder per declared input in declaration order.
func renderFixture() realization.ContractQueryCallableRealization {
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

func TestRenderPostgresFunctionSelectKeepsDeclarationOrder(t *testing.T) {
	invocation, err := Render(environment.ProviderPostgres, renderFixture())
	if err != nil {
		t.Fatalf("a valid function realization was refused: %v", err)
	}
	if invocation.CallText != `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id, "tenant_code" => :tenant_code)` {
		t.Fatalf("call text changed: %s", invocation.CallText)
	}
	if len(invocation.ArgumentOrder) != 2 || invocation.ArgumentOrder[0] != "customer_id" || invocation.ArgumentOrder[1] != "tenant_code" {
		t.Fatalf("argument order changed: %#v", invocation.ArgumentOrder)
	}
	if invocation.SchemaVersion != SchemaVersion || invocation.Effect != Effect {
		t.Fatalf("invocation envelope changed: %#v", invocation)
	}
	if len(invocation.Limits) == 0 {
		t.Fatalf("the rendering states no limits")
	}
}

func TestRenderSupportsAnUnqualifiedFunction(t *testing.T) {
	realizationDef := renderFixture()
	realizationDef.Callable.Schema = ""
	invocation, err := Render(environment.ProviderPostgres, realizationDef)
	if err != nil {
		t.Fatalf("an unqualified function name was refused: %v", err)
	}
	if invocation.Object != "find_customer" {
		t.Fatalf("object identity changed: %s", invocation.Object)
	}
	if invocation.CallText != `SELECT * FROM "find_customer"("customer_id" => :customer_id, "tenant_code" => :tenant_code)` {
		t.Fatalf("unqualified call text changed: %s", invocation.CallText)
	}
}

func TestRenderRefusesUnsupportedProviderAndForm(t *testing.T) {
	realizationDef := renderFixture()
	if _, err := Render(environment.ProviderOracle, realizationDef); err == nil || !strings.Contains(err.Error(), "未実装") {
		t.Fatalf("an unsupported provider was rendered: %v", err)
	}
	realizationDef.Form = realization.DBExecutionFormStoredProcedure
	if _, err := Render(environment.ProviderPostgres, realizationDef); err == nil || !strings.Contains(err.Error(), "database-function realizationだけ") {
		t.Fatalf("a procedure was rendered as a function SELECT: %v", err)
	}
}

func TestRenderRefusesCallTextInjection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*realization.ContractQueryCallableRealization)
	}{
		{"schema with a quote", func(r *realization.ContractQueryCallableRealization) { r.Callable.Schema = `x"; DROP` }},
		{"schema with uppercase", func(r *realization.ContractQueryCallableRealization) { r.Callable.Schema = "CustomerApi" }},
		{"name with a parenthesis", func(r *realization.ContractQueryCallableRealization) { r.Callable.Name = "find_customer()" }},
		{"parameter with a statement", func(r *realization.ContractQueryCallableRealization) { r.Inputs[0].Parameter = "customer_id;SELECT 1" }},
		{"parameter with uppercase", func(r *realization.ContractQueryCallableRealization) { r.Inputs[0].Parameter = "CustomerID" }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			realizationDef := renderFixture()
			testCase.mutate(&realizationDef)
			if _, err := Render(environment.ProviderPostgres, realizationDef); err == nil {
				t.Fatalf("unusual identifier was accepted into call text: %#v", realizationDef)
			}
		})
	}
}

func TestRenderPutsNoValuesIntoText(t *testing.T) {
	invocation, err := Render(environment.ProviderPostgres, renderFixture())
	if err != nil {
		t.Fatalf("rendering failed: %v", err)
	}
	if strings.Contains(invocation.CallText, "42") || strings.Contains(invocation.CallText, "Ada") {
		t.Fatalf("a value leaked into the call text: %s", invocation.CallText)
	}
}
