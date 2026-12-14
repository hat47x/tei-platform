package realization

import (
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/query"
)

func contractQueryCallableFixture() (ContractQueryCallableRealization, database.QueryContract) {
	callableRealization := ContractQueryCallableRealization{
		Target: ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
		Provider: environment.ProviderOracle,
		Form:     DBExecutionFormStoredProcedure,
		Callable: ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs: []ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			{Column: "NAME", Attribute: "customer.customer.name"},
		},
	}
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	return callableRealization, contract
}

func TestContractQueryCallableRealizationKeepsObjectAndMappingsExplicit(t *testing.T) {
	r, contract := contractQueryCallableFixture()
	if err := r.ValidateContract(contract); err != nil {
		t.Fatalf("explicit callable realization must validate: %v", err)
	}
	if r.Identity() != "master_data/master_data.customer/find_by_id/stored-procedure/oracle" {
		t.Fatalf("callable identity changed: %s", r.Identity())
	}
	if r.Callable.Identity() != "customer_api.find_customer" {
		t.Fatalf("callable object identity changed: %s", r.Callable.Identity())
	}
}

func TestContractQueryCallableRealizationRefusesNonCallableForm(t *testing.T) {
	r, contract := contractQueryCallableFixture()
	r.Form = DBExecutionFormNativeSQL

	err := r.ValidateContract(contract)
	if err == nil || !strings.Contains(err.Error(), "実行形") {
		t.Fatalf("a native SQL form was accepted as a callable realization: %v", err)
	}
}

func TestContractQueryCallableRealizationRefusesNamelessObject(t *testing.T) {
	r, contract := contractQueryCallableFixture()
	r.Callable = ContractQueryCallable{Name: " "}

	err := r.ValidateContract(contract)
	if err == nil || !strings.Contains(err.Error(), "名前がありません") {
		t.Fatalf("a callable realization with no usable object name was accepted: %v", err)
	}
}

func TestContractQueryCallableRealizationUsesTheSharedInputMappingRule(t *testing.T) {
	r, contract := contractQueryCallableFixture()
	r.Inputs = nil

	err := r.ValidateContract(contract)
	if err == nil || !strings.Contains(err.Error(), "input idのparameter mappingがありません") {
		t.Fatalf("a missing input mapping was accepted: %v", err)
	}
}

func TestContractQueryCallableRealizationUsesTheSharedResultMappingRule(t *testing.T) {
	r, contract := contractQueryCallableFixture()
	r.ResultColumns = nil

	err := r.ValidateContract(contract)
	if err == nil || !strings.Contains(err.Error(), "result column mappingがありません") {
		t.Fatalf("a missing result mapping was accepted: %v", err)
	}
}

func TestContractQueryCallableRealizationDistinguishesMissingFromNull(t *testing.T) {
	r, _ := contractQueryCallableFixture()
	_, err := r.MapRuntimeParameters(map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "input idのruntime値がありません") {
		t.Fatalf("missing input was not refused: %v", err)
	}

	_, err = r.MapRuntimeParameters(map[string]any{"id": nil})
	if err == nil || !strings.Contains(err.Error(), "NULL を受け付けません") {
		t.Fatalf("a forbidden NULL was accepted: %v", err)
	}

	r.Inputs[0].Nullable = true
	mapped, err := r.MapRuntimeParameters(map[string]any{"id": nil})
	if err != nil {
		t.Fatalf("an allowed NULL was refused: %v", err)
	}
	if mapped["customer_id"] != nil {
		t.Fatalf("the allowed NULL value changed: %#v", mapped)
	}
}

func TestParseContractQueryCallableKeepsSchemaAndNameSeparate(t *testing.T) {
	for _, test := range []struct {
		text   string
		schema string
		name   string
	}{
		{text: "customer_api.find_customer", schema: "customer_api", name: "find_customer"},
		{text: "find_customer", schema: "", name: "find_customer"},
	} {
		got, err := ParseContractQueryCallable(test.text)
		if err != nil {
			t.Fatalf("bare object name %q was refused: %v", test.text, err)
		}
		if got.Schema != test.schema || got.Name != test.name {
			t.Fatalf("object identity for %q changed: %#v", test.text, got)
		}
	}
}

func TestParseContractQueryCallableRefusesCallExpression(t *testing.T) {
	for _, text := range []string{"find_customer(:customer_id)", "customer_api.fn()", "find customer", "a.b.c"} {
		if _, err := ParseContractQueryCallable(text); err == nil {
			t.Fatalf("a call expression or ambiguous name was accepted: %q", text)
		}
	}
}

func TestContractSignatureIgnoresPhysicalNamesAndInputOrder(t *testing.T) {
	_, contract := contractQueryCallableFixture()
	base := ContractSignature(contract)

	reordered := contract
	reordered.Inputs = []database.QueryInput{{Name: "other", Type: "customer.customer_id"}}
	if ContractSignature(reordered) == base {
		t.Fatalf("an input rename did not change the contract signature")
	}

	withSecondInput := contract
	withSecondInput.Inputs = append(withSecondInput.Inputs, database.QueryInput{Name: "tenant", Type: "customer.tenant_id"})
	withSecondInput.Inputs[0], withSecondInput.Inputs[1] = withSecondInput.Inputs[1], withSecondInput.Inputs[0]
	reorderedInputs := withSecondInput
	reorderedInputs.Inputs = []database.QueryInput{withSecondInput.Inputs[1], withSecondInput.Inputs[0]}
	if ContractSignature(withSecondInput) != ContractSignature(reorderedInputs) {
		t.Fatalf("input order changed the contract signature")
	}

	changedCardinality := contract
	changedCardinality.ResultCardinality = database.QueryResultMany
	if ContractSignature(changedCardinality) == base {
		t.Fatalf("the result cardinality change did not change the signature")
	}

	changedNullable := contract
	changedNullable.Inputs = []database.QueryInput{{Name: "id", Type: "customer.customer_id", Nullable: true}}
	if ContractSignature(changedNullable) == base {
		t.Fatalf("the nullability change did not change the signature")
	}
}

func TestContractDriftIsUnboundNotCurrent(t *testing.T) {
	_, contract := contractQueryCallableFixture()
	if got := ContractDrift("", contract); got != ContractDriftUnbound {
		t.Fatalf("an empty revision was not unbound: %s", got)
	}
	if got := ContractDrift(ContractSignature(contract), contract); got != ContractDriftCurrent {
		t.Fatalf("the current revision was not current: %s", got)
	}
	if got := ContractDrift("sha256:deadbeef", contract); got != ContractDriftStale {
		t.Fatalf("a different revision was not stale: %s", got)
	}
}

func TestDBExecutionFormSeparatesSourceFromCallable(t *testing.T) {
	if !DBExecutionFormNativeSQL.AllowsAuthoredSource() {
		t.Fatal("native SQL must carry its own source")
	}
	if DBExecutionFormStoredProcedure.AllowsAuthoredSource() || DBExecutionFormDatabaseFunction.AllowsAuthoredSource() {
		t.Fatal("a callable form must not carry an authored source")
	}
	if DBExecutionFormNativeSQL.Callable() {
		t.Fatal("native SQL is not callable")
	}
	if !DBExecutionFormStoredProcedure.Callable() || !DBExecutionFormDatabaseFunction.Callable() {
		t.Fatal("procedure and function forms are callable")
	}
	if DBExecutionForm("").Known() {
		t.Fatal("the zero form must not be accepted")
	}
}
