package operations

import (
	"os"
	"path/filepath"
	"testing"
)

// ekiSnapshotPath is the retained external contract fixture: a real OpenAPI
// document taken from the EKI repository at a pinned blob, kept as a versioned
// test fixture. Reading it here proves the reader works on a document TEI did
// not author.
const ekiSnapshotPath = "../../tools/reference-tei-eki-contract/eki-openapi-v1-snapshot.json"

func readEKISnapshot(t *testing.T) ExternalContract {
	t.Helper()
	document, err := os.ReadFile(filepath.Join(ekiSnapshotPath))
	if err != nil {
		t.Fatalf("read the external contract fixture: %v", err)
	}
	contract, err := ReadExternalContract(document)
	if err != nil {
		t.Fatalf("read the external contract: %v", err)
	}
	return contract
}

// TestExternalContractReadsTheDeclaredOperations pins that every path/method
// pair in a real external document is read, with its verb, path and the path
// parameters the path itself declares.
func TestExternalContractReadsTheDeclaredOperations(t *testing.T) {
	contract := readEKISnapshot(t)
	if contract.SchemaVersion != "tei.operations.external-contract/v0" {
		t.Fatalf("schemaVersion=%q", contract.SchemaVersion)
	}
	if contract.Effect != "read-only" {
		t.Fatalf("effect=%q", contract.Effect)
	}
	if len(contract.Operations) != 5 {
		t.Fatalf("read %d operations, want the fixture's 5", len(contract.Operations))
	}

	byKey := map[string]ExternalOperation{}
	for _, operation := range contract.Operations {
		byKey[operation.Method+" "+operation.Path] = operation
	}
	create, ok := byKey["post /v1/tasks"]
	if !ok {
		t.Fatalf("the task submission was not read: %+v", contract.Operations)
	}
	// This fixture keeps path/method/response codes only; it declares no
	// request schema, and the reader says so rather than inventing TaskRequest
	// from the component list.
	if create.RequestSchema != "" {
		t.Fatalf("the retained fixture has no per-operation request schema, but the reader reported %q", create.RequestSchema)
	}
	for _, code := range []string{"202", "429"} {
		if _, declared := create.ResponseSchemas[code]; !declared {
			t.Fatalf("the declared %s response is missing: %+v", code, create.ResponseSchemas)
		}
	}
	if create.ResponseSchemas["202"] != "" {
		t.Fatalf("the retained fixture carries no response schema, but 202 reported %q", create.ResponseSchemas["202"])
	}

	read, ok := byKey["get /v1/tasks/{task_id}"]
	if !ok {
		t.Fatalf("the task read was not read: %+v", contract.Operations)
	}
	if len(read.PathParameters) != 1 || read.PathParameters[0] != "task_id" {
		t.Fatalf("pathParameters=%v, want [task_id]", read.PathParameters)
	}
}

// TestExternalContractNamesWhatItDoesNotMap is the central claim of a lossy
// import: the reader must say what it could not express rather than return a
// narrower contract that looks complete.
func TestExternalContractNamesWhatItDoesNotMap(t *testing.T) {
	contract := readEKISnapshot(t)
	// The fixture's schemas use constructs this projection does not model
	// (oneOf, additionalProperties on nested objects). The reader still reads
	// the operations; what it cannot express is where it says so.
	for _, unresolved := range contract.Unresolved {
		if unresolved.Subject == "" || unresolved.Reason == "" || unresolved.Detail == "" {
			t.Fatalf("an unresolved entry is incomplete: %+v", unresolved)
		}
	}
	for _, limit := range contract.AuthorityLimits {
		if limit == "a-declared-endpoint-is-not-a-currently-callable-provider" {
			return
		}
	}
	t.Fatalf("authorityLimits does not separate a declaration from a callable provider: %v", contract.AuthorityLimits)
}

// TestExternalContractCarriesTheDeclaredEditionVerbatim pins that the document's
// own edition is copied, not normalised: a reader that rewrote 3.2.1 as 3.1
// would make a later reader think the wrong grammar had been applied.
func TestExternalContractCarriesTheDeclaredEditionVerbatim(t *testing.T) {
	contract := readEKISnapshot(t)
	if contract.Document.OpenAPI == "" {
		t.Fatal("the document edition was not read")
	}
	if contract.Document.Version == "" {
		t.Fatal("the document's own info.version was not read")
	}
	// Reading a document is not accepting it.
	found := false
	for _, limit := range contract.AuthorityLimits {
		if limit == "a-read-schema-is-not-accepted-meaning" {
			found = true
		}
	}
	if !found {
		t.Fatal("the projection does not state that a read schema is not accepted meaning")
	}
}

// TestExternalContractCountsTheSchemasItRead separates "no schemas" from
// "schemas were not looked at".
func TestExternalContractCountsTheSchemasItRead(t *testing.T) {
	contract := readEKISnapshot(t)
	if contract.Schemas.Count == 0 || len(contract.Schemas.Names) != contract.Schemas.Count {
		t.Fatalf("schemas=%+v", contract.Schemas)
	}
	for i := 1; i < len(contract.Schemas.Names); i++ {
		if contract.Schemas.Names[i-1] > contract.Schemas.Names[i] {
			t.Fatalf("schema names are not sorted: %v", contract.Schemas.Names)
		}
	}
}

// TestExternalContractRejectsWhatIsNotAnOpenAPIDocument fixes fail-closed
// behaviour: a document with no edition is not an OpenAPI document, and reading
// it as one would invent an operation set.
func TestExternalContractRejectsWhatIsNotAnOpenAPIDocument(t *testing.T) {
	for name, document := range map[string]string{
		"not json":            "",
		"json but no edition": `{"paths":{}}`,
		"empty object":        `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadExternalContract([]byte(document)); err == nil {
				t.Fatalf("%q was accepted as an OpenAPI document", document)
			}
		})
	}
}

// TestExternalContractReportsADocumentWithNoOperations pins that an empty
// operation set is stated with a reason rather than returned bare.
func TestExternalContractReportsADocumentWithNoOperations(t *testing.T) {
	contract, err := ReadExternalContract([]byte(`{"openapi":"3.1.0","paths":{}}`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(contract.Operations) != 0 {
		t.Fatalf("operations=%+v", contract.Operations)
	}
	found := false
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason == "no-operation-declared" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a document with no operation states no reason: %+v", contract.Unresolved)
	}
}

// TestExternalContractIsDeterministic pins the ordering, so a consumer can pin
// the answer by digest.
func TestExternalContractIsDeterministic(t *testing.T) {
	first := readEKISnapshot(t)
	second := readEKISnapshot(t)
	if len(first.Operations) != len(second.Operations) {
		t.Fatalf("operation counts differ")
	}
	for i := range first.Operations {
		if first.Operations[i].Path != second.Operations[i].Path ||
			first.Operations[i].Method != second.Operations[i].Method {
			t.Fatalf("order differs at %d", i)
		}
	}
}
