package syntax

import (
	"strings"
	"testing"

	"tei/internal/realization"
)

func TestParseStoredProcedureRealizationKeepsObjectAndMappingsExplicit(t *testing.T) {
	src := `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result {
        column CUSTOMER_ID -> customer.customer.customer_id
        column NAME -> customer.customer.name
    }
    asset-revision "sha256:asset-one"
    contract-revision "sha256:contract-one"
}`

	authoring, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
	if err != nil {
		t.Fatalf("stored procedure realizationを読み込めません: %v", err)
	}
	value := authoring.Value
	if value.Form != realization.DBExecutionFormStoredProcedure {
		t.Fatalf("実行形がprocedureではありません: %s", value.Form)
	}
	if value.Target.Identity() != "master_data/master_data.customer/find_by_id" {
		t.Fatalf("target identityが変わっています: %#v", value.Target)
	}
	if value.Provider != "oracle" || value.Callable.Schema != "customer_api" || value.Callable.Name != "find_customer" {
		t.Fatalf("providerまたはobject identityが変わっています: %#v", value)
	}
	if len(value.Inputs) != 1 || value.Inputs[0].Input != "id" || value.Inputs[0].Parameter != "customer_id" {
		t.Fatalf("input mappingが変わっています: %#v", value.Inputs)
	}
	if len(value.ResultColumns) != 2 || value.ResultColumns[0].Column != "CUSTOMER_ID" {
		t.Fatalf("result mappingが変わっています: %#v", value.ResultColumns)
	}
	if value.AssetRevision != "sha256:asset-one" || value.ContractRevision != "sha256:contract-one" {
		t.Fatalf("revisionの宣言が変わっています: %#v", value)
	}
}

func TestParseDatabaseFunctionRealizationUsesFunctionKeyword(t *testing.T) {
	src := `contract-query-database-function-realization {
    database sales_core
    contract sales_core.order_line
    query find_by_order
    function postgres "public.order_lines_for_order"
    input order_id -> p_order_id
    result {
        column order_line_id -> sales.order_line.order_line_id
    }
}`

	authoring, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
	if err != nil {
		t.Fatalf("database function realizationを読み込めません: %v", err)
	}
	if authoring.Value.Form != realization.DBExecutionFormDatabaseFunction {
		t.Fatalf("実行形がfunctionではありません: %s", authoring.Value.Form)
	}
	if authoring.Value.Callable.Identity() != "public.order_lines_for_order" {
		t.Fatalf("object identityが変わっています: %s", authoring.Value.Callable.Identity())
	}
}

func TestParseCallableRealizationRefusesKeywordFromTheOtherForm(t *testing.T) {
	src := `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function oracle "customer_api.find_customer"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`

	_, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
	if err == nil || !strings.Contains(err.Error(), "expected database, contract, query, procedure") {
		t.Fatalf("a stored-procedure block accepted a function field: %v", err)
	}
}

func TestParseCallableRealizationRefusesDuplicateMapping(t *testing.T) {
	src := `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    input id -> alternate_customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`

	_, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
	if err == nil || !strings.Contains(err.Error(), "input id has a duplicate parameter mapping") {
		t.Fatalf("a duplicate input mapping was accepted: %v", err)
	}
}

func TestParseCallableRealizationRequiresObjectAndResult(t *testing.T) {
	for name, src := range map[string]string{
		"missing object": `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`,
		"missing result": `contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function oracle "customer_api.find_customer"
    input id -> customer_id
}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
			if err == nil {
				t.Fatalf("an incomplete callable realization was accepted")
			}
		})
	}
}

func TestParseCallableRealizationRefusesCallExpressionObject(t *testing.T) {
	src := `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer(:id)"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`

	_, err := NewParser(src).ParseContractQueryCallableRealizationAuthoring()
	if err == nil || !strings.Contains(err.Error(), "call expression") {
		t.Fatalf("a call expression was accepted as an object name: %v", err)
	}
}

func TestParseContractQueryRealizationDispatchesOnTheKeyword(t *testing.T) {
	cases := map[string]struct {
		src      string
		callable bool
	}{
		"sql": {src: `contract-query-sql-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    sql oracle { select CUSTOMER_ID from CUSTOMER_MASTER }
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`},
		"procedure": {src: `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`, callable: true},
		"function": {src: `contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function oracle "customer_api.find_customer"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}`, callable: true},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			authoring, err := NewParser(test.src).ParseContractQueryRealizationAuthoring()
			if err != nil {
				t.Fatalf("realization authoringを読み込めません: %v", err)
			}
			if (authoring.Callable != nil) != test.callable {
				t.Fatalf("keywordから実行形を決めていません: sql=%v callable=%v", authoring.SQL != nil, authoring.Callable != nil)
			}
			if authoring.SQL != nil && authoring.Callable != nil {
				t.Fatalf("one document produced two forms")
			}
		})
	}
}

func TestParseContractQueryRealizationRefusesUnknownKeyword(t *testing.T) {
	_, err := NewParser("contract-query-unknown-realization { }\n").ParseContractQueryRealizationAuthoring()
	if err == nil || !strings.Contains(err.Error(), "expected contract-query-sql-realization") {
		t.Fatalf("an unknown keyword was accepted: %v", err)
	}
}
