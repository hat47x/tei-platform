package operations

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplicationAPICoversEveryDerivedOperation pins the rule that the document
// and the surface cannot disagree about which operations exist: every operation
// the surface lists is either published with its schema pair, in the same
// order, or named in the document's unresolved list with the reason it has no
// schema. A declaration that cannot become a contract (for example a command
// whose capability declares no effect) is therefore visible, not silently
// dropped.
func TestApplicationAPICoversEveryDerivedOperation(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	doc, err := ApplicationAPIWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("derive the application document: %v", err)
	}
	surface, err := SurfaceWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("derive the surface: %v", err)
	}
	unresolved := map[string]string{}
	for _, entry := range doc.Unresolved {
		if entry.Reason != "contract-unavailable" {
			continue
		}
		unresolved[entry.Subject] = entry.Detail
	}
	var published []string
	for _, operation := range surface.Operations {
		if _, ok := unresolved[operation.ID]; ok {
			if operation.Origin != "declared" {
				t.Fatalf("only a declaration without a derivable contract may be unresolved: %+v", operation)
			}
			continue
		}
		published = append(published, operation.ID)
	}
	if len(published) != len(doc.Operations) {
		t.Fatalf("surface publishes %d operations, document lists %d", len(published), len(doc.Operations))
	}
	for i := range published {
		if published[i] != doc.Operations[i].Operation {
			t.Fatalf("operation %d: surface publishes %q, document lists %q",
				i, published[i], doc.Operations[i].Operation)
		}
	}
	if len(doc.Operations) == 0 {
		t.Fatal("the reference application derived no operation, so this test proves nothing")
	}
	// The surface operations that have no contract must be exactly the ones the
	// document reports as unavailable; an extra entry would be a document that
	// invented a refusal.
	if len(unresolved) != len(surface.Operations)-len(doc.Operations) {
		t.Fatalf("unresolved contract entries (%d) do not match the surface/document difference (%d)",
			len(unresolved), len(surface.Operations)-len(doc.Operations))
	}
}

// TestApplicationAPIPublishesOneSchemaPairPerOperation pins the component naming,
// so an entry's requestSchema/responseSchema actually resolve in components.
func TestApplicationAPIPublishesOneSchemaPairPerOperation(t *testing.T) {
	doc, err := ApplicationAPIWorkspace(filepath.Join("..", "..", "reference", "workspace"), "order_entry")
	if err != nil {
		t.Fatalf("derive the application document: %v", err)
	}
	if len(doc.Components.Schemas) != 2*len(doc.Operations) {
		t.Fatalf("%d schemas for %d operations; want one request and one response each",
			len(doc.Components.Schemas), len(doc.Operations))
	}
	for _, entry := range doc.Operations {
		request := strings.TrimPrefix(entry.RequestSchema, "#/components/schemas/")
		response := strings.TrimPrefix(entry.ResponseSchema, "#/components/schemas/")
		if request == entry.RequestSchema || response == entry.ResponseSchema {
			t.Fatalf("%s does not name components with the #/components/schemas/ prefix: %+v", entry.Operation, entry)
		}
		if _, ok := doc.Components.Schemas[request]; !ok {
			t.Fatalf("%s names request schema %q, which the document does not publish", entry.Operation, request)
		}
		if _, ok := doc.Components.Schemas[response]; !ok {
			t.Fatalf("%s names response schema %q, which the document does not publish", entry.Operation, response)
		}
	}
}

// TestApplicationAPINamesNoHTTPRoute is the application-level half of the same
// rule: no route is invented anywhere, and every entry says so itself.
func TestApplicationAPINamesNoHTTPRoute(t *testing.T) {
	doc, err := ApplicationAPIWorkspace(filepath.Join("..", "..", "reference", "workspace"), "order_entry")
	if err != nil {
		t.Fatalf("derive the application document: %v", err)
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(encoded, &body); err != nil {
		t.Fatal(err)
	}
	paths, ok := body["paths"].(map[string]any)
	if !ok {
		t.Fatalf("paths is not an object: %#v", body["paths"])
	}
	if len(paths) != 0 {
		t.Fatalf("the document invented %d route(s): %#v", len(paths), paths)
	}
	for _, entry := range doc.Operations {
		if entry.Transport.Binding != OperationAPITransportBindingNotDerived {
			t.Fatalf("%s states transport %q, want %q", entry.Operation, entry.Transport.Binding, OperationAPITransportBindingNotDerived)
		}
		if entry.Transport.Security != OperationAPITransportBindingNotDerived {
			t.Fatalf("%s states security %q; an invented or empty security claim is not allowed", entry.Operation, entry.Transport.Security)
		}
	}
	found := false
	for _, limit := range doc.AuthorityLimits {
		switch limit {
		case "http-path-and-method-come-only-from-a-declared-http-api-binding":
			found = true
		case "business-outcomes-are-not-http-status-codes":
			// A consumer that mapped `conflict` to 409 would have invented a
			// transport contract; the limit says so.
		}
	}
	if !found {
		t.Fatalf("authorityLimits does not state that the route is not derived: %v", doc.AuthorityLimits)
	}
}

// TestApplicationAPIUnknownApplicationIsAnError fixes fail-closed behaviour. An
// empty document would read like "this application exposes nothing", when the
// truth is that the application was not found or derives nothing.
func TestApplicationAPIUnknownApplicationIsAnError(t *testing.T) {
	if _, err := ApplicationAPIWorkspace(filepath.Join("..", "..", "reference", "workspace"), "no_such_application"); err == nil {
		t.Fatal("an undeclared application received a document")
	}
}

// TestApplicationAPISchemaVersionLiteralIsFixed stops a silent renumbering.
func TestApplicationAPISchemaVersionLiteralIsFixed(t *testing.T) {
	if ApplicationAPISchemaVersion != "tei.operations.application-api/v0" {
		t.Fatalf("schema version literal changed: %q", ApplicationAPISchemaVersion)
	}
	doc, err := ApplicationAPIWorkspace(filepath.Join("..", "..", "reference", "workspace"), "order_entry")
	if err != nil {
		t.Fatalf("derive the application document: %v", err)
	}
	if doc.SchemaVersion != ApplicationAPISchemaVersion {
		t.Fatalf("schemaVersion=%q", doc.SchemaVersion)
	}
	if doc.Effect != "read-only" {
		t.Fatalf("effect=%q; the document must not claim execution authority", doc.Effect)
	}
	if doc.Application != "order_entry" {
		t.Fatalf("application=%q", doc.Application)
	}
	if doc.OpenAPI != OperationAPIOpenAPIVersion {
		t.Fatalf("openapi=%q, want %q", doc.OpenAPI, OperationAPIOpenAPIVersion)
	}
}

// TestApplicationAPIDocumentIsDeterministic pins that two reads of the same
// Workspace produce the same bytes, so a consumer can pin the document by digest.
func TestApplicationAPIDocumentIsDeterministic(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	first, err := ApplicationAPIWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	second, err := ApplicationAPIWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	firstBytes, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatal("two reads of the same Workspace produced different documents")
	}
}

// TestApplicationAPICarriesTheDeclarationConflicts fixes that the application
// document does not drop the surface's declaration conflicts: a conflicted
// operation is not a decision, so a document that omitted it would read as a
// complete interface while two declarations still compete.
func TestApplicationAPICarriesTheDeclarationConflicts(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	doc, err := ApplicationAPIWorkspace(root, "order_entry")
	if err != nil {
		t.Fatalf("derive the application document: %v", err)
	}
	if len(doc.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v, want the two header-detail conflicts", doc.Conflicts)
	}
	for _, conflict := range doc.Conflicts {
		if conflict.Application != "order_entry" || conflict.Target != "sales.order_line" ||
			(conflict.Kind != "list" && conflict.Kind != "read") {
			t.Fatalf("conflict lost its application, target or kind: %+v", conflict)
		}
	}
}
