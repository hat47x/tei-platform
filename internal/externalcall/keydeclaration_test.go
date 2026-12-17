package externalcall

import (
	"testing"

	"tei/internal/operations"
)

// The contract's own words decide the basis: these tests read real documents
// (parsed the way the importer parses them) and fix what each one says about
// the caller's idempotency header. Independent expected: only the document that
// declares the header makes the resend identity "declared-by-contract".

func contractFromDocument(t *testing.T, document string) operations.ExternalContract {
	t.Helper()
	contract, err := operations.ReadExternalContract([]byte(document))
	if err != nil {
		t.Fatalf("read the document: %v", err)
	}
	return contract
}

func TestKeyDeclarationReadsTheContractsOwnWords(t *testing.T) {
	const declared = `{
  "openapi": "3.1.0",
  "info": {"title": "orders", "version": "1"},
  "paths": {"/orders": {"post": {
    "operationId": "createOrder",
    "parameters": [{"name": "Idempotency-Key", "in": "header"}],
    "responses": {"201": {"description": "created"}}
  }}}
}`
	const silent = `{
  "openapi": "3.1.0",
  "info": {"title": "orders", "version": "1"},
  "paths": {"/orders": {"post": {
    "operationId": "createOrder",
    "parameters": [{"name": "X-Correlation-Id", "in": "header"}],
    "responses": {"201": {"description": "created"}}
  }}}
}`
	const otherKey = `{
  "openapi": "3.1.0",
  "info": {"title": "orders", "version": "1"},
  "paths": {"/orders": {"post": {
    "operationId": "createOrder",
    "parameters": [{"name": "X-Idempotency-Key", "in": "header"}],
    "responses": {"201": {"description": "created"}}
  }}}
}`
	const noHeaders = `{
  "openapi": "3.1.0",
  "info": {"title": "orders", "version": "1"},
  "paths": {"/orders": {"post": {
    "operationId": "createOrder",
    "responses": {"201": {"description": "created"}}
  }}}
}`

	cases := []struct {
		name        string
		document    string
		header      string
		wantBasis   string
		wantHeaders []string
	}{
		{"the document declares the caller's header", declared, "Idempotency-Key", KeyBasisDeclared, []string{"Idempotency-Key"}},
		{"the match is case-insensitive", declared, "idempotency-key", KeyBasisDeclared, []string{"Idempotency-Key"}},
		{"the document declares another header but no key", silent, "Idempotency-Key", KeyBasisCallerAsserted, []string{"X-Correlation-Id"}},
		{"the document declares no header parameters", noHeaders, "Idempotency-Key", KeyBasisCallerAsserted, nil},
		{"the document names a different idempotency header", otherKey, "Idempotency-Key", KeyBasisContractNamesOther, []string{"X-Idempotency-Key"}},
		{"the caller's binding names no key", declared, "", KeyBasisNoCallerKey, []string{"Idempotency-Key"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			declaration, err := KeyDeclarationFor(contractFromDocument(t, testCase.document), "createOrder", testCase.header)
			if err != nil {
				t.Fatalf("declaration: %v", err)
			}
			if declaration.Basis != testCase.wantBasis {
				t.Fatalf("basis = %q, want %q", declaration.Basis, testCase.wantBasis)
			}
			if declaration.Header != testCase.header {
				t.Fatalf("header = %q", declaration.Header)
			}
			if declaration.Operation != "createOrder" {
				t.Fatalf("operation = %q", declaration.Operation)
			}
			if len(declaration.DeclaredHeaders) != len(testCase.wantHeaders) {
				t.Fatalf("declared headers = %v, want %v", declaration.DeclaredHeaders, testCase.wantHeaders)
			}
			for i, want := range testCase.wantHeaders {
				if declaration.DeclaredHeaders[i] != want {
					t.Fatalf("declared headers = %v, want %v", declaration.DeclaredHeaders, testCase.wantHeaders)
				}
			}
			// The detail names the basis's evidence: the reader does not have to
			// trust the enum alone.
			if declaration.Detail == "" {
				t.Fatal("the declaration carries no detail")
			}
		})
	}
}

// TestKeyDeclarationRefusesAnUnreadSelector pins that a selector the document
// does not declare is an error, not "caller-asserted": "we did not find the
// operation" is not "the document is silent".
func TestKeyDeclarationRefusesAnUnreadSelector(t *testing.T) {
	contract := contractFromDocument(t, `{
  "openapi": "3.1.0",
  "info": {"title": "orders", "version": "1"},
  "paths": {"/orders": {"post": {"operationId": "createOrder", "responses": {"201": {"description": "created"}}}}}
}`)
	if _, err := KeyDeclarationFor(contract, "deleteOrder", "Idempotency-Key"); err == nil {
		t.Fatal("an unknown selector was answered")
	}
}
