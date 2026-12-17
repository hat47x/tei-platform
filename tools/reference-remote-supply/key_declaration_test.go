package remotesupply

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/externalcall"
	"tei/internal/operations"
)

// The same-key resend rests on the receiver honouring the caller's idempotency
// header. The shipped example's published document is derived from the TEI
// operation, and it declares no header parameters at all: the server does read
// Idempotency-Key, but the disclosure does not say so. This test pins that gap
// from the document itself, so no one reads the caller's Binding as the
// counterparty's statement.

func publishedContract(t *testing.T) operations.ExternalContract {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply", "published", "supply-answers.openapi.json"))
	if err != nil {
		t.Fatalf("resolve the published document: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the published document: %v", err)
	}
	contract, err := operations.ReadExternalContract(body)
	if err != nil {
		t.Fatalf("import the published document: %v", err)
	}
	return contract
}

// TestThePublishedExampleDoesNotDeclareTheKeyHeader pins the disclosure gap:
// the document declares no idempotency header, so the key the Binding uses is
// the caller's assertion. A call reports that basis instead of pretending the
// contract backs it.
func TestThePublishedExampleDoesNotDeclareTheKeyHeader(t *testing.T) {
	declaration, err := externalcall.KeyDeclarationFor(
		publishedContract(t), "remote_supply.create.supply.inquiry", "Idempotency-Key")
	if err != nil {
		t.Fatalf("declaration: %v", err)
	}
	if declaration.Basis != externalcall.KeyBasisCallerAsserted {
		t.Fatalf("basis = %q, want %q: the example's disclosure is silent about the key",
			declaration.Basis, externalcall.KeyBasisCallerAsserted)
	}
	if declaration.Header != "Idempotency-Key" {
		t.Fatalf("header = %q", declaration.Header)
	}
	if len(declaration.DeclaredHeaders) != 0 {
		t.Fatalf("the example declares header parameters %v; if that changes, the basis changes with it",
			declaration.DeclaredHeaders)
	}
}

// TestThePublishedExampleBacksTheLookupRoute pins the half the document does
// carry: the result inquiry route is the caller's Binding (the document
// declares no separate lookup operation), so the inquiry's own not-found answer
// is an observation of the receiver, not a contract statement about the key.
func TestThePublishedExampleDeclaresNoLookupRoute(t *testing.T) {
	contract := publishedContract(t)
	sawLookup := false
	for _, operation := range contract.Operations {
		if operation.Method == "GET" && operation.Path != "" {
			sawLookup = true
		}
	}
	// The shipped document derives one create operation; the result inquiry is
	// the Binding's GET path, which the disclosure does not declare as an
	// operation of its own.
	if sawLookup {
		t.Fatalf("the example now declares a GET operation; re-check whether the lookup route belongs to the contract: %+v",
			contract.Operations)
	}
	if len(contract.Operations) != 1 {
		t.Fatalf("the example declares %d operations, want the single create operation", len(contract.Operations))
	}
}
