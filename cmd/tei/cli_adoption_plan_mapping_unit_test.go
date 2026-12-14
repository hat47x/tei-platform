package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/adoption"
)

// The four tests here are the CLI-level independent expectations of #6964's
// judgment-unit changes (C1/C2/C3). Each writes its own Workspace and its own
// observed snapshot, so the expectation is written from the fixture description
// and not from what the plan happens to return.

// writeMappingUnitWorkspace writes a Workspace with one accepted Data and the
// given persistence mapping files. The Data declares a candidate key, so a
// fully covered table has nothing left to do and its state is unambiguous.
func writeMappingUnitWorkspace(t *testing.T, mappings map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: mapping_unit\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/orders.tei", `namespace sales

data Orders {
    candidate-key OrderKey {
        field sales.orders.order_id
    }
    attribute orderId type std.integer
    attribute carrier type std.text
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	for name, body := range mappings {
		writeWorkspaceFile(t, root, "databases/sales-core/persistence/"+name, body)
	}
	return root
}

// observedOrdersTable is the catalog both mappings describe: two columns.
const observedOrdersTable = `{
  "database": "sales_core",
  "tables": [
    {"schema": "public", "name": "orders", "kind": "table",
     "columns": [
       {"name": "order_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "carrier", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["order_id"]}
  ]
}`

// TestTwoMappingsPartitioningOneTableAreModelled is #6964 acceptance 1: two
// Mappings whose columns do not overlap, together covering every observed
// column, describe one table as a partition — not as an ambiguity. The table is
// modelled, and the row names both Mappings instead of picking one.
func TestTwoMappingsPartitioningOneTableAreModelled(t *testing.T) {
	root := writeMappingUnitWorkspace(t, map[string]string{
		"orders-id.tei": `persist sales_core.orders_id {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required

    primary-key sales.orders.order_id
}
`,
		"orders-carrier.tei": `persist sales_core.orders_carrier {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.carrier -> carrier storage varchar required
}
`,
	})
	observed := writeObservedSnapshot(t, observedOrdersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if len(envelope.Result.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(envelope.Result.Tables))
	}
	row := envelope.Result.Tables[0]
	if row.State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled (reasons=%v)", row.State, row.Reasons)
	}
	if row.MappingCount != 2 {
		t.Fatalf("mappingCount=%d, want 2", row.MappingCount)
	}
	if len(row.Mappings) != 2 ||
		row.Mappings[0] != "sales_core.orders_carrier" || row.Mappings[1] != "sales_core.orders_id" {
		t.Fatalf("mappings=%v, want both, sorted", row.Mappings)
	}
	if len(row.UnmappedInMapping) != 0 {
		t.Fatalf("unmappedInMapping=%v, want empty (the two cover both columns)", row.UnmappedInMapping)
	}
	if len(row.MissingInCatalog) != 0 {
		t.Fatalf("missingInCatalog=%v, want empty", row.MissingInCatalog)
	}
	if row.NextStep != adoption.StepNone {
		t.Fatalf("nextStep=%q, want none (the key is declared)", row.NextStep)
	}
}

// TestTwoMappingsClaimingTheSameColumnAreRefused is #6964 acceptance 2: the same
// column claimed by two Mappings of one table is a duplicate declaration, so
// validation reports DUPLICATE_PERSISTENCE_COLUMN and adoption-plan fails with
// that diagnostic instead of choosing one claim.
func TestTwoMappingsClaimingTheSameColumnAreRefused(t *testing.T) {
	root := writeMappingUnitWorkspace(t, map[string]string{
		"orders-a.tei": `persist sales_core.orders_a {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required

    primary-key sales.orders.order_id
}
`,
		"orders-b.tei": `persist sales_core.orders_b {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.carrier -> carrier storage varchar required
    column sales.orders.order_id -> order_id storage int64 required
}
`,
	})
	observed := writeObservedSnapshot(t, observedOrdersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 1 {
		t.Fatalf("code=%d, want 1 (validation failure): %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil {
		t.Fatalf("envelope=%+v, want a failure", envelope)
	}
	if envelope.Error.Code != resultCodeValidationFailed {
		t.Fatalf("error code=%q, want %q", envelope.Error.Code, resultCodeValidationFailed)
	}
	if !strings.Contains(envelope.Error.Message, "DUPLICATE_PERSISTENCE_COLUMN") {
		t.Fatalf("the failure does not name DUPLICATE_PERSISTENCE_COLUMN: %q", envelope.Error.Message)
	}
}

// TestAnObservedColumnTheMappingOmitsIsNotDrift is #6964 acceptance 3: the
// catalog has a column the Mapping does not declare. That is a fact about the
// table, named in unmappedInMapping, and it does not make the table drift. Drift
// is reserved for the other direction.
func TestAnObservedColumnTheMappingOmitsIsNotDrift(t *testing.T) {
	root := writeMappingUnitWorkspace(t, map[string]string{
		"orders-id.tei": `persist sales_core.orders_id {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required

    primary-key sales.orders.order_id
}
`,
	})
	observed := writeObservedSnapshot(t, observedOrdersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	row := envelope.Result.Tables[0]
	if row.State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled; an undelcared observed column is a fact, not drift (reasons=%v)",
			row.State, row.Reasons)
	}
	if len(row.UnmappedInMapping) != 1 || row.UnmappedInMapping[0] != "carrier" {
		t.Fatalf("unmappedInMapping=%v, want [carrier]", row.UnmappedInMapping)
	}
	if len(row.MissingInCatalog) != 0 {
		t.Fatalf("missingInCatalog=%v, want empty", row.MissingInCatalog)
	}
}

// TestAMappingToUndeclaredDataIsRefusedByValidation is #6964 acceptance 4: a
// Mapping that points at Data the World never declared is a declaration error,
// so adoption-plan fails with UNKNOWN_PERSISTENCE_SEMANTIC_DATA rather than
// reporting the table as an unexplained coverage state.
func TestAMappingToUndeclaredDataIsRefusedByValidation(t *testing.T) {
	root := writeMappingUnitWorkspace(t, map[string]string{
		"orders-ghost.tei": `persist sales_core.orders_ghost {
    database sales_core
    semantic sales.ghost_orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required

    primary-key sales.orders.order_id
}
`,
	})
	observed := writeObservedSnapshot(t, observedOrdersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 1 {
		t.Fatalf("code=%d, want 1 (validation failure): %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeValidationFailed {
		t.Fatalf("envelope=%+v, want %q", envelope, resultCodeValidationFailed)
	}
	if !strings.Contains(envelope.Error.Message, "UNKNOWN_PERSISTENCE_SEMANTIC_DATA") {
		t.Fatalf("the failure does not name UNKNOWN_PERSISTENCE_SEMANTIC_DATA: %q", envelope.Error.Message)
	}
}
