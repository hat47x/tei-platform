package operations

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplicationAPICoversEveryDerivedOperation pins the rule that the document
// and the surface cannot disagree about which operations exist: the surface
// derives them and the document lists exactly those, in the same order.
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
	if len(surface.Operations) != len(doc.Operations) {
		t.Fatalf("surface has %d operations, document lists %d", len(surface.Operations), len(doc.Operations))
	}
	for i := range surface.Operations {
		if surface.Operations[i].ID != doc.Operations[i].Operation {
			t.Fatalf("operation %d: surface lists %q, document lists %q",
				i, surface.Operations[i].ID, doc.Operations[i].Operation)
		}
	}
	if len(doc.Operations) == 0 {
		t.Fatal("the reference application derived no operation, so this test proves nothing")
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
		case "http-path-and-method-are-not-derived":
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
