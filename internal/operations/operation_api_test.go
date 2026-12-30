package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/core"
)

// apiExpectedPath is the independent Expected for the update projection. It is
// written by hand from the reference Workspace declarations, not generated from
// the implementation: a fixture produced by the code under test can only agree
// with it.
const apiExpectedPath = "testdata/operation_api_reference_update.json"

// TestOperationAPIMatchesTheIndependentExpected compares the whole projection
// with the hand-written document. Comparing the encoded bytes of the decoded
// Expected against the encoded projection means a field added to the projection
// without a corresponding Expected fails here, instead of passing because the
// comparison only looked at a subset.
func TestOperationAPIMatchesTheIndependentExpected(t *testing.T) {
	want, err := os.ReadFile(apiExpectedPath)
	if err != nil {
		t.Fatalf("read the independent Expected: %v", err)
	}
	got, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.update.sales.order",
	)
	if err != nil {
		t.Fatalf("derive the update projection: %v", err)
	}

	var wantDoc, gotDoc any
	if err := json.Unmarshal(want, &wantDoc); err != nil {
		t.Fatalf("the Expected is not JSON: %v", err)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encode the projection: %v", err)
	}
	if err := json.Unmarshal(encoded, &gotDoc); err != nil {
		t.Fatalf("the projection is not JSON: %v", err)
	}
	if !jsonEqual(wantDoc, gotDoc) {
		pretty, _ := json.MarshalIndent(gotDoc, "", "  ")
		t.Fatalf("the projection differs from the independent Expected\nwant: %s\ngot:\n%s", want, pretty)
	}
}

// TestOperationAPINamesNoHTTPRoute pins the decision that a route is not derived.
// The danger is not that a path is missing: it is that a plausible one appears
// and is read as a deployed endpoint and as permission to call it.
func TestOperationAPINamesNoHTTPRoute(t *testing.T) {
	doc, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.update.sales.order",
	)
	if err != nil {
		t.Fatalf("derive the update projection: %v", err)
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
		t.Fatalf("the projection invented %d route(s): %#v", len(paths), paths)
	}
	transport, ok := body["x-tei-transport"].(map[string]any)
	if !ok {
		t.Fatal("the projection states no x-tei-transport")
	}
	if transport["binding"] != OperationAPITransportBindingNotDerived {
		t.Fatalf("x-tei-transport.binding=%v, want %q", transport["binding"], OperationAPITransportBindingNotDerived)
	}
	if transport["security"] != OperationAPITransportBindingNotDerived {
		t.Fatalf("x-tei-transport.security=%v; an empty or invented security claim is not allowed", transport["security"])
	}
	if reason, _ := transport["reason"].(string); reason == "" {
		t.Fatal("x-tei-transport carries no reason, so the gap is not stated")
	}
	for _, limit := range doc.AuthorityLimits {
		if limit == "http-path-and-method-come-only-from-a-declared-http-api-binding" {
			return
		}
	}
	t.Fatalf("authorityLimits does not state that the route is not derived: %v", doc.AuthorityLimits)
}

// TestOperationAPISchemaFollowsTheSemanticType pins the type mapping, including
// the rule that a decimal is a string. A JSON number would let a producer round a
// value the contract never said could be rounded.
//
// The integer case is read from the order-line projection because sales.order_id
// is an alias of std.identifier, which is a string: asserting "integer" for the
// order key would have encoded a wrong expectation about the reference model.
func TestOperationAPISchemaFollowsTheSemanticType(t *testing.T) {
	doc, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.update.sales.order",
	)
	if err != nil {
		t.Fatalf("derive the update projection: %v", err)
	}
	properties := schemaProperties(t, doc, "order_entry.update.sales.orderOutput")
	if got := jsonTypeOf(properties["total"]); got != "string" {
		t.Fatalf("std.money total has JSON type %q, want string", got)
	}
	if pattern := patternOf(properties["total"]); pattern == "" {
		t.Fatal("std.money total carries no decimal pattern, so any string would validate")
	}
	if got := jsonTypeOf(properties["ordered_at"]); got != "string" {
		t.Fatalf("std.datetime ordered_at has JSON type %q, want string", got)
	}
	if format := formatOf(properties["ordered_at"]); format != "date-time" {
		t.Fatalf("std.datetime ordered_at has format %q, want date-time", format)
	}
	if format := formatOf(properties["ordered_on"]); format != "date" {
		t.Fatalf("std.date ordered_on has format %q, want date", format)
	}
	// sales.order_id is an alias of std.identifier, so it is a string and the
	// alias name travels alongside it.
	if got := jsonTypeOf(properties["order_id"]); got != "string" {
		t.Fatalf("sales.order_id (alias of std.identifier) has JSON type %q, want string", got)
	}
	if alias := stringField(properties["order_id"], "x-tei-type"); alias != "sales.order_id" {
		t.Fatalf("order_id carries x-tei-type %q, want the alias name", alias)
	}
	// The physical column and the semantic attribute travel with the schema, so
	// a client generator can see where the value comes from without a lookup.
	if column := stringField(properties["total"], "x-tei-column"); column != "total_amount" {
		t.Fatalf("total carries x-tei-column %q, want total_amount", column)
	}
	if attribute := stringField(properties["total"], "x-tei-attribute"); attribute != "sales.order.total" {
		t.Fatalf("total carries x-tei-attribute %q", attribute)
	}

	// A primitive integer keeps its JSON integer type on the order-line side.
	line, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.update.sales.order_line",
	)
	if err != nil {
		t.Fatalf("derive the order-line update projection: %v", err)
	}
	lineProperties := schemaProperties(t, line, "order_entry.update.sales.order_lineOutput")
	if got := jsonTypeOf(lineProperties["line_number"]); got != "integer" {
		t.Fatalf("std.integer line_number has JSON type %q, want integer", got)
	}
	if got := jsonTypeOf(lineProperties["quantity"]); got != "string" {
		t.Fatalf("std.decimal quantity has JSON type %q, want string", got)
	}
}

// TestOperationAPIUnknownOperationIsAnError fixes fail-closed behaviour: an
// operation the surface does not derive gets no document, because an empty one
// would read like "this operation takes nothing".
func TestOperationAPIUnknownOperationIsAnError(t *testing.T) {
	if _, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.retire.sales.order",
	); err == nil {
		t.Fatal("an underived operation received a document")
	}
}

// TestOperationAPICarriesTheDerivedUpdateScope pins that the writable attribute
// set the contract derived reaches the request schema, and that the identifying
// key stays a key rather than becoming an optional edit field.
func TestOperationAPICarriesTheDerivedUpdateScope(t *testing.T) {
	doc, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.update.sales.order",
	)
	if err != nil {
		t.Fatalf("derive the update projection: %v", err)
	}
	if doc.XTeiOperation.UpdateScope == nil || !doc.XTeiOperation.UpdateScope.Derived {
		t.Fatalf("the derived update scope did not reach the projection: %+v", doc.XTeiOperation.UpdateScope)
	}
	properties := schemaProperties(t, doc, "order_entry.update.sales.orderInput")
	if _, ok := properties["status"]; !ok {
		t.Fatalf("the derived writable attribute status is not in the request schema: %#v", properties)
	}
	required, _ := schemaObject(t, doc, "order_entry.update.sales.orderInput")["required"].([]string)
	if len(required) != 2 || required[0] != "expected" || required[1] != "order_id" {
		t.Fatalf("request required=%v, want the read-value precondition and the business key", required)
	}
}

// TestOperationAPIStatesTheGapsItCannotExpress pins that an operation with no
// bound capability says so instead of publishing an empty outcome list.
func TestOperationAPIStatesTheGapsItCannotExpress(t *testing.T) {
	doc, err := OperationAPIWorkspace(
		filepath.Join("..", "..", "reference", "workspace"),
		"order_entry",
		"order_entry.list.sales.order",
	)
	if err != nil {
		t.Fatalf("derive the list projection: %v", err)
	}
	found := false
	for _, gap := range doc.Unresolved {
		if gap.Subject == "outcomes" && gap.Reason == "not-derived" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a list operation with no declared outcomes states no gap: %+v", doc.Unresolved)
	}
}

// TestOperationAPISchemaVersionLiteralIsFixed stops a silent renumbering: a
// consumer that pinned the version must see the change in review.
func TestOperationAPISchemaVersionLiteralIsFixed(t *testing.T) {
	if OperationAPISchemaVersion != "tei.operations.operation-api/v0" {
		t.Fatalf("schema version literal changed: %q", OperationAPISchemaVersion)
	}
	if OperationAPIOpenAPIVersion != "3.1.0" {
		t.Fatalf("openapi edition changed: %q", OperationAPIOpenAPIVersion)
	}
	doc, err := BuildOperationAPI(contractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update projection: %v", err)
	}
	if doc.SchemaVersion != OperationAPISchemaVersion {
		t.Fatalf("schemaVersion=%q", doc.SchemaVersion)
	}
	if doc.Effect != "read-only" {
		t.Fatalf("effect=%q; the document must not claim execution authority", doc.Effect)
	}
	if doc.Operation != "app.update.sales.customer" {
		t.Fatalf("operation=%q", doc.Operation)
	}
	if doc.XTeiOperation.Kind != "update" || doc.XTeiOperation.Target != core.CanonicalID("sales.customer") {
		t.Fatalf("x-tei-operation=%+v", doc.XTeiOperation)
	}
}

func schemaNames(doc OperationAPI) []string {
	out := make([]string, 0, len(doc.Components.Schemas))
	for name := range doc.Components.Schemas {
		out = append(out, name)
	}
	return out
}

// schemaObject reads one component schema as a generic JSON object. The
// projection keeps the schemas as `any` so each keyword set stays explicit; the
// test reads them the way a JSON consumer would.
func schemaObject(t *testing.T, doc OperationAPI, name string) map[string]any {
	t.Helper()
	entry, ok := doc.Components.Schemas[name]
	if !ok {
		t.Fatalf("no schema %q among %v", name, schemaNames(doc))
	}
	object, ok := entry.(map[string]any)
	if !ok {
		t.Fatalf("schema %q is not an object: %#v", name, entry)
	}
	return object
}

// schemaProperties reads the properties object of one component schema.
func schemaProperties(t *testing.T, doc OperationAPI, name string) map[string]any {
	t.Helper()
	object := schemaObject(t, doc, name)
	properties, ok := object["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema %q has no properties object: %#v", name, object)
	}
	return properties
}

func jsonTypeOf(schema any) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}
	value, _ := object["type"].(string)
	return value
}

func formatOf(schema any) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}
	value, _ := object["format"].(string)
	return value
}

func patternOf(schema any) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}
	value, _ := object["pattern"].(string)
	return value
}

func stringField(schema any, key string) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}
	value, _ := object[key].(string)
	return value
}

// jsonEqual compares two decoded JSON values structurally. It exists so the
// Expected comparison does not depend on key order, which JSON does not define.
func jsonEqual(a, b any) bool {
	switch left := a.(type) {
	case map[string]any:
		right, ok := b.(map[string]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for key, value := range left {
			other, exists := right[key]
			if !exists || !jsonEqual(value, other) {
				return false
			}
		}
		return true
	case []any:
		right, ok := b.([]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for i := range left {
			if !jsonEqual(left[i], right[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}
