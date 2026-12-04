package operations

import "testing"

// rawOpenAPI is a small but complete OpenAPI document written here, so the
// operation-object path (parameters, request body, response schemas, security)
// is exercised independently of the retained fixture. The retained fixture in
// tools/ keeps only path/method/response codes, so without this document the
// richer half of the reader would be untested.
const rawOpenAPI = `{
  "openapi": "3.1.0",
  "info": {"title": "Orders", "version": "2.1.0"},
  "servers": [{"url": "https://api.example.test"}],
  "paths": {
    "/orders": {
      "post": {
        "operationId": "createOrder",
        "parameters": [
          {"name": "X-Tenant", "in": "header"},
          {"name": "dryRun", "in": "query"}
        ],
        "requestBody": {
          "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Order"}}}
        },
        "responses": {
          "201": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Order"}}}},
          "400": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Problem"}}}},
          "429": {}
        },
        "security": [{"bearer": []}]
      }
    },
    "/orders/{order_id}": {
      "get": {
        "operationId": "getOrder",
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Order"}}}}}
      }
    },
    "/debug": {
      "options": {"operationId": "debugOptions"}
    }
  },
  "components": {
    "schemas": {
      "Order": {"type": "object"},
      "Problem": {"type": "object"}
    }
  }
}`

func readRawOpenAPI(t *testing.T) ExternalContract {
	t.Helper()
	contract, err := ReadExternalContract([]byte(rawOpenAPI))
	if err != nil {
		t.Fatalf("read the raw document: %v", err)
	}
	return contract
}

// TestExternalContractReadsFullOperationObjects pins the richer half of the
// reader: parameters split by location, request and response schemas by status
// code, and the declared security schemes.
func TestExternalContractReadsFullOperationObjects(t *testing.T) {
	contract := readRawOpenAPI(t)
	if contract.Document.Title != "Orders" || contract.Document.Version != "2.1.0" {
		t.Fatalf("document identity=%+v", contract.Document)
	}
	if len(contract.Document.Servers) != 1 || contract.Document.Servers[0] != "https://api.example.test" {
		t.Fatalf("servers=%v", contract.Document.Servers)
	}
	if contract.Schemas.Count != 2 {
		t.Fatalf("schemas=%+v", contract.Schemas)
	}
	if len(contract.Operations) != 3 {
		t.Fatalf("operations=%d, want 3: %+v", len(contract.Operations), contract.Operations)
	}

	byID := map[string]ExternalOperation{}
	for _, operation := range contract.Operations {
		byID[operation.OperationID] = operation
	}
	create, ok := byID["createOrder"]
	if !ok {
		t.Fatalf("createOrder was not read: %+v", contract.Operations)
	}
	if create.Method != "post" || create.Path != "/orders" {
		t.Fatalf("createOrder is %s %s", create.Method, create.Path)
	}
	if len(create.HeaderParameters) != 1 || create.HeaderParameters[0] != "X-Tenant" {
		t.Fatalf("headerParameters=%v", create.HeaderParameters)
	}
	if len(create.QueryParameters) != 1 || create.QueryParameters[0] != "dryRun" {
		t.Fatalf("queryParameters=%v", create.QueryParameters)
	}
	if create.RequestSchema != "Order" {
		t.Fatalf("requestSchema=%q, want Order", create.RequestSchema)
	}
	if create.ResponseSchemas["201"] != "Order" || create.ResponseSchemas["400"] != "Problem" {
		t.Fatalf("responseSchemas=%+v", create.ResponseSchemas)
	}
	// A declared code with an empty response object keeps its place with an
	// empty schema, which reads "declared, no schema".
	if schema, declared := create.ResponseSchemas["429"]; !declared || schema != "" {
		t.Fatalf("the empty 429 response is not kept: %+v", create.ResponseSchemas)
	}
	if len(create.Security) != 1 || create.Security[0] != "bearer" {
		t.Fatalf("security=%v", create.Security)
	}

	get, ok := byID["getOrder"]
	if !ok {
		t.Fatalf("getOrder was not read")
	}
	if len(get.PathParameters) != 1 || get.PathParameters[0] != "order_id" {
		t.Fatalf("pathParameters=%v", get.PathParameters)
	}
	if get.RequestSchema != "" {
		t.Fatalf("a GET declared no request body, but the reader reported %q", get.RequestSchema)
	}

	options, ok := byID["debugOptions"]
	if !ok {
		t.Fatalf("the options operation was not read")
	}
	if options.Method != "options" {
		t.Fatalf("method=%q", options.Method)
	}
}

// TestExternalContractDoesNotEquateNoSecurityWithNoAuthentication is the claim a
// security field invites. A document that declares no security scheme says
// nothing about whether the endpoint is protected, so the reader states that.
func TestExternalContractDoesNotEquateNoSecurityWithNoAuthentication(t *testing.T) {
	contract := readRawOpenAPI(t)
	for _, operation := range contract.Operations {
		if operation.OperationID == "createOrder" {
			continue
		}
		if len(operation.Security) != 0 {
			t.Fatalf("%s declares security schemes it did not: %v", operation.OperationID, operation.Security)
		}
	}
	found := false
	for _, limit := range contract.AuthorityLimits {
		if limit == "no-authentication-or-network-authority-is-granted" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the projection does not disclaim authentication authority: %v", contract.AuthorityLimits)
	}
}

// TestExternalContractReportsUnmappedPathItemKeys pins that a key the reader
// does not map is named. `callbacks` is a real OpenAPI key with no TEI
// counterpart, so silently ignoring it would hide a declared interaction.
func TestExternalContractReportsUnmappedPathItemKeys(t *testing.T) {
	document := `{
      "openapi": "3.1.0",
      "paths": {
        "/subscribe": {
          "post": {"operationId": "subscribe"},
          "callbacks": {"onEvent": {}}
        }
      }
    }`
	contract, err := ReadExternalContract([]byte(document))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	found := false
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason == "unmapped-path-item-key" {
			found = true
			if unresolved.Detail == "" {
				t.Fatalf("the unmapped key is not named: %+v", unresolved)
			}
		}
	}
	if !found {
		t.Fatalf("the declared callbacks key was silently ignored: %+v", contract.Unresolved)
	}
}

// TestExternalContractMarksARetainedDeclarationAsIncomplete pins that reading a
// reduced fixture does not let it pass for a full document: the fixture keeps
// no per-operation schema, and that is stated.
func TestExternalContractMarksARetainedDeclarationAsIncomplete(t *testing.T) {
	contract := readEKISnapshot(t)
	found := false
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason == "retained-declaration-has-no-schema" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a retained fixture was read as if it declared schemas: %+v", contract.Unresolved)
	}
	if contract.Document.Retention == nil {
		t.Fatal("the retained fixture's provenance was dropped")
	}
	if contract.Document.Retention.Repository == "" || contract.Document.Retention.BlobSHA == "" {
		t.Fatalf("retention=%+v", contract.Document.Retention)
	}
}
