package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// persistenceEnvelope is the shape of `three-element persistence`.
type persistenceEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		Mapped       bool     `json:"mapped"`
		EmptyMeans   string   `json:"emptyMeans"`
		UnmappedData []string `json:"unmappedData"`
		Tables       []struct {
			DataID  string `json:"dataId"`
			Table   string `json:"table"`
			Columns []struct {
				Attribute string `json:"attribute"`
				Column    string `json:"column"`
				Source    string `json:"source"`
				Key       bool   `json:"key"`
			} `json:"columns"`
			KeyColumns []string `json:"keyColumns"`
		} `json:"tables"`
		Unmatched []struct {
			DataID string `json:"dataId"`
			Table  string `json:"table"`
			Reason string `json:"reason"`
		} `json:"unmatched"`
		KeyDisagreements []struct {
			DataID    string   `json:"dataId"`
			ModelSays []string `json:"modelSays"`
			TEISays   []string `json:"teiSays"`
		} `json:"keyDisagreements"`
		UnresolvedRefs []struct {
			DataID            string   `json:"dataId"`
			Attributes        []string `json:"attributes"`
			ReferencedMapping string   `json:"referencedMapping"`
			Reason            string   `json:"reason"`
		} `json:"unresolvedRefs"`
		ColumnSources []string `json:"columnSources"`
		ProblemKinds  []string `json:"problemKinds"`
		Described     []string `json:"described"`
	} `json:"result"`
}

func runPersistence(t *testing.T, args ...string) (persistenceEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"persistence"}, args...), &out)
	if err != nil {
		t.Fatalf("persistence %v: %v", args, err)
	}
	var envelope persistenceEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("persistence %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// teiPersistDeclaration is TEI's own persistence declaration for the X-TEA order table,
// copied from the workspace TEI's store path applies. The point of the command is that the
// mapping comes from TEI's declaration, not from a second statement of the same facts.
const teiPersistDeclaration = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.xtea_orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.status -> status storage varchar required
    column sales.order.order_date -> order_date storage date required

    primary-key sales.order.order_id
}
`

func writeSalesModel(t *testing.T) string {
	t.Helper()
	// A model of the same semantic data. Only the identities line up; the table, columns,
	// nullability and key come from the declaration.
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "sales-core",
  "name": "Sales core",
  "dataElements": [
    {"id": "sales.order", "name": "Order", "attributes": [
      {"id": "sales.order.order_id", "name": "Order ID", "type": "text"},
      {"id": "sales.order.status", "name": "Status", "type": "text"},
      {"id": "sales.order.order_date", "name": "Order date", "type": "date"}
    ]},
    {"id": "sales.audit", "name": "Audit", "attributes": [
      {"id": "sales.audit.note", "name": "Note", "type": "text"}
    ]}
  ]
}`
	path := t.TempDir() + "/sales-core.json"
	if err := os.WriteFile(path, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}
	return path
}

func writePersist(t *testing.T, text string) string {
	t.Helper()
	path := t.TempDir() + "/order.tei"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write declaration: %v", err)
	}
	return path
}

// The command copies the table, columns, nullability and primary key from TEI's own
// declaration, so a developer does not state them twice and the mapping cannot drift from
// what TEI actually applies.
func TestPersistenceCopiesTEIsDeclaration(t *testing.T) {
	envelope, code := runPersistence(t,
		"-model", writeSalesModel(t),
		"-persist", writePersist(t, teiPersistDeclaration))
	if code != 0 {
		t.Fatalf("exited %d", code)
	}
	if !envelope.OK {
		t.Fatalf("the projection failed: %+v", envelope.Error)
	}
	if !envelope.Result.Mapped {
		t.Fatalf("the declaration's table was not applied")
	}
	if len(envelope.Result.Tables) != 1 {
		t.Fatalf("tables = %d, want 1", len(envelope.Result.Tables))
	}
	table := envelope.Result.Tables[0]
	if table.Table != "public.xtea_orders" {
		t.Fatalf("table = %q", table.Table)
	}
	want := map[string]string{
		"sales.order.order_id":   "order_id",
		"sales.order.status":     "status",
		"sales.order.order_date": "order_date",
	}
	for _, column := range table.Columns {
		if want[column.Attribute] != column.Column {
			t.Fatalf("column %q = %q, want %q", column.Attribute, column.Column, want[column.Attribute])
		}
		// Every column comes from the declaration, not from an identity fallback.
		if column.Source != "declared" {
			t.Fatalf("column %q source = %q, want declared", column.Attribute, column.Source)
		}
	}
	// The declared primary key is the model's key.
	if len(table.KeyColumns) != 1 || table.KeyColumns[0] != "order_id" {
		t.Fatalf("keyColumns = %v, want [order_id]", table.KeyColumns)
	}

	// The element neither document names stays unmapped.
	if len(envelope.Result.UnmappedData) != 1 || envelope.Result.UnmappedData[0] != "sales.audit" {
		t.Fatalf("unmappedData = %v", envelope.Result.UnmappedData)
	}
	// And the described lines name it, so a caller printing the output sees it.
	named := false
	for _, line := range envelope.Result.Described {
		if strings.Contains(line, "unmapped sales.audit") {
			named = true
		}
	}
	if !named {
		t.Fatalf("the described lines do not name the unmapped element: %v",
			envelope.Result.Described)
	}
}

// A declaration naming a Data the model does not declare is a disagreement between TEI's
// declaration and this model, so it is reported rather than dropped.
func TestPersistenceReportsADeclarationTheModelDoesNotDeclare(t *testing.T) {
	ghost := `persist sales_core.ghost {
    database sales_core
    semantic sales.ghost
    table public.ghost

    column sales.ghost.id -> id storage int64 required

    primary-key sales.ghost.id
}
`
	envelope, code := runPersistence(t,
		"-model", writeSalesModel(t), "-persist", writePersist(t, ghost))
	if code != 0 {
		t.Fatalf("exited %d", code)
	}
	if len(envelope.Result.Unmatched) != 1 {
		t.Fatalf("unmatched = %+v, want one", envelope.Result.Unmatched)
	}
	if envelope.Result.Unmatched[0].DataID != "sales.ghost" {
		t.Fatalf("dataId = %q", envelope.Result.Unmatched[0].DataID)
	}
	if envelope.Result.Unmatched[0].Reason == "" {
		t.Fatalf("the disagreement states no reason")
	}
}

// A declaration that does not parse is refused with its own code, so a caller can tell a
// broken declaration from a broken model.
func TestPersistenceRefusesADeclarationThatDoesNotParse(t *testing.T) {
	envelope, code := runPersistence(t,
		"-model", writeSalesModel(t), "-persist", writePersist(t, "persist {"))
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "PERSIST_DECLARATION_FAILED" {
		t.Fatalf("error = %+v, want PERSIST_DECLARATION_FAILED", envelope.Error)
	}
}

// Without -persist the command keeps its old behaviour: it reports what the model
// itself declares. The two forms must not be confused.
func TestPersistenceWithoutADeclarationReportsTheModelsOwnMapping(t *testing.T) {
	// The model declares nothing, so the answer says so.
	envelope, code := runPersistence(t, "-model", writeSalesModel(t))
	if code != 0 {
		t.Fatalf("exited %d", code)
	}
	if envelope.Result.Mapped {
		t.Fatalf("a model declaring no table is reported as mapped")
	}
	if envelope.Result.EmptyMeans == "" {
		t.Fatalf("an empty tables list states no emptyMeans")
	}
}

// The closed vocabularies are published so a consumer can read against them.
func TestPersistencePublishesTheClosedVocabularies(t *testing.T) {
	envelope, _ := runPersistence(t, "-model", writeSalesModel(t))
	if len(envelope.Result.ColumnSources) != 2 {
		t.Fatalf("columnSources = %v", envelope.Result.ColumnSources)
	}
	if len(envelope.Result.ProblemKinds) != 2 {
		t.Fatalf("problemKinds = %v", envelope.Result.ProblemKinds)
	}
	// Named here so a rename of either value is visible in this test.
	for _, source := range envelope.Result.ColumnSources {
		if source != "declared" && source != "attribute-identity" {
			t.Fatalf("columnSources names %q", source)
		}
	}
	for _, kind := range envelope.Result.ProblemKinds {
		if kind != "two-data-elements-claim-one-table" &&
			kind != "two-attributes-claim-one-column" {
			t.Fatalf("problemKinds names %q", kind)
		}
	}
}

// A declaration can reference another mapping (`references sales_core.customer`), and that
// mapping is usually in its own file. Reading only one file left such a reference
// unresolvable, so the flag accepts a directory: every declaration in it is applied, and
// the reference resolves.
func TestPersistenceResolvesAReferenceAcrossADirectory(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("customer.tei", `persist sales_core.customer {
    database sales_core
    semantic sales.customer
    table public.customers

    column sales.customer.customer_id -> customer_id storage varchar required

    primary-key sales.customer.customer_id
}
`)
	write("order.tei", `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders

    column sales.order.order_id -> order_id storage varchar required
    column sales.order.customer_id -> customer_id storage varchar required

    primary-key sales.order.order_id

    foreign-key order_customer {
        source sales.order.customer_id
        references sales_core.customer
        target sales.customer.customer_id
    }
}
`)
	// A workspace's persistence directory also holds capability files; they are not
	// declarations and must be ignored rather than reported as broken.
	write("capability.tei", "namespace sales\ncapability update_order_status {\n}\n")

	model := writeSalesModelWithCustomer(t)

	envelope, code := runPersistence(t, "-model", model, "-persist", dir)
	if code != 0 {
		t.Fatalf("exited %d", code)
	}
	if !envelope.OK {
		t.Fatalf("the projection failed: %+v", envelope.Error)
	}
	if len(envelope.Result.Tables) != 2 {
		t.Fatalf("tables = %d, want 2 (both declarations applied)", len(envelope.Result.Tables))
	}
	// Neither declaration identifies a Data the model does not declare.
	if len(envelope.Result.Unmatched) != 0 {
		t.Fatalf("unmatched = %+v", envelope.Result.Unmatched)
	}
	// And the reference resolved, so nothing is reported as unresolved.
	if len(envelope.Result.UnresolvedRefs) != 0 {
		t.Fatalf("unresolvedRefs = %+v, want none (the directory form has the target)",
			envelope.Result.UnresolvedRefs)
	}
}

// A file that begins with `persist` and does not parse is a broken declaration, so it is
// refused rather than skipped: skipping would silently drop a declaration the caller meant
// to be read.
func TestPersistenceRefusesABrokenDeclarationInADirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ok.tei"), []byte(teiPersistDeclaration), 0o600); err != nil {
		t.Fatalf("write ok: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.tei"), []byte("persist {"), 0o600); err != nil {
		t.Fatalf("write bad: %v", err)
	}
	envelope, code := runPersistence(t, "-model", writeSalesModel(t), "-persist", dir)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "PERSIST_DECLARATION_FAILED" {
		t.Fatalf("error = %+v, want PERSIST_DECLARATION_FAILED", envelope.Error)
	}
}

// A directory holding no declaration at all is refused, because the caller asked for a
// mapping and got none.
func TestPersistenceRefusesADirectoryWithNoDeclaration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "capability.tei"), []byte("namespace sales\n"), 0o600); err != nil {
		t.Fatalf("write capability: %v", err)
	}
	envelope, code := runPersistence(t, "-model", writeSalesModel(t), "-persist", dir)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "PERSIST_DECLARATION_FAILED" {
		t.Fatalf("error = %+v, want PERSIST_DECLARATION_FAILED", envelope.Error)
	}
}

// writeSalesModelWithCustomer is a model declaring the two elements the declarations name.
func writeSalesModelWithCustomer(t *testing.T) string {
	t.Helper()
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "sales-core",
  "name": "Sales core",
  "dataElements": [
    {"id": "sales.customer", "name": "Customer", "attributes": [
      {"id": "sales.customer.customer_id", "name": "Customer ID", "type": "text"}
    ]},
    {"id": "sales.order", "name": "Order", "attributes": [
      {"id": "sales.order.order_id", "name": "Order ID", "type": "text"},
      {"id": "sales.order.customer_id", "name": "Customer ID", "type": "text"}
    ]}
  ]
}`
	path := t.TempDir() + "/sales-both.json"
	if err := os.WriteFile(path, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}
	return path
}
