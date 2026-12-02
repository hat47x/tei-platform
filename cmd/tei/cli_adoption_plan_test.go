package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/adoption"
)

// writeAdoptionWorkspace writes a minimal Workspace declaring sales_core plus an
// accepted Data and one complete mapping, and returns the workspace root.
func writeAdoptionWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: adoption_plan_cli\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/customers.tei", `namespace sales

type CustomerId from std.identifier

data Customers {
    candidate-key CustomerKey {
        field sales.customers.customer_id
    }
    attribute customerId type sales.customer_id
    attribute customerName type std.text
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/customers.tei", `persist sales_core.customers {
    database sales_core
    semantic sales.customers
    table public.customers

    column sales.customers.customer_id -> customer_id storage int64 required
    column sales.customers.customer_name -> customer_name storage varchar required

    primary-key sales.customers.customer_id
}
`)
	return root
}

// writeObservedSnapshot writes a schema snapshot JSON and returns its path.
func writeObservedSnapshot(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "observed.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// observedCustomersTable is the observed catalog matching the Workspace mapping
// above, so the plan must report the table as modelled.
const observedCustomersTable = `{
  "database": "sales_core",
  "fingerprint": "observed-fp",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["customer_id"]}
  ]
}`

// TestAdoptionPlanSchemaVersionIsAsserted pins the envelope schema version and
// the plan's own schema version, which are deliberately different: the envelope
// versions the CLI response, the plan versions the report a consumer may store.
func TestAdoptionPlanSchemaVersionIsAsserted(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, observed, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		SchemaVersion string        `json:"schemaVersion"`
		OK            bool          `json:"ok"`
		Result        adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.SchemaVersion != "tei.cli.adoption-plan/v0" {
		t.Fatalf("envelope schemaVersion=%q", envelope.SchemaVersion)
	}
	if !envelope.OK {
		t.Fatalf("ok=false")
	}
	if envelope.Result.SchemaVersion != adoption.PlanSchemaVersion {
		t.Fatalf("result schemaVersion=%q, want %q", envelope.Result.SchemaVersion, adoption.PlanSchemaVersion)
	}
	// The accepted mapping covers both observed columns and the Data declares a
	// business key, so this table is modelled and there is nothing left to ask.
	if len(envelope.Result.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(envelope.Result.Tables))
	}
	if envelope.Result.Tables[0].State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled (reasons=%v)",
			envelope.Result.Tables[0].State, envelope.Result.Tables[0].Reasons)
	}
	if envelope.Result.Totals.Modelled != 1 {
		t.Fatalf("totals=%+v", envelope.Result.Totals)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty through the CLI")
	}
}

// TestAdoptionPlanRefusesAnUnknownDatabase separates "this database has no
// adopted tables" from "the Workspace does not know this database": reporting
// every table as unadopted for a database the Workspace never declared would be
// a false answer, so the command refuses instead.
func TestAdoptionPlanRefusesAnUnknownDatabase(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, `{"database": "other_db", "tables": []}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, observed, 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
}

// TestAdoptionPlanRequiresBothFlags keeps the argument errors the same shape as
// every other result-envelope command.
func TestAdoptionPlanRequiresBothFlags(t *testing.T) {
	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, "", "observed.json", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2", code)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v", envelope)
	}
}

// TestAdoptionPlanReportsAnUnadoptedTableFromTheCLI keeps the candidate-only
// state reachable through the real command: an observed table no mapping claims
// must come back as a candidate, not as modelled and not as an error.
func TestAdoptionPlanReportsAnUnadoptedTableFromTheCLI(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, `{
  "database": "sales_core",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "stale_notes", "kind": "table",
     "columns": [{"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["id"]}
  ]
}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, observed, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	rows := map[string]adoption.TableAdoption{}
	for _, row := range envelope.Result.Tables {
		rows[row.Table] = row
	}
	if got := rows["public.customers"].State; got != adoption.CoverageModelled {
		t.Fatalf("public.customers state=%q, want modelled", got)
	}
	stale, ok := rows["public.stale_notes"]
	if !ok {
		t.Fatal("public.stale_notes missing from the plan")
	}
	if stale.State != adoption.CoverageCandidateOnly {
		t.Fatalf("public.stale_notes state=%q, want candidate-only (reasons=%v)", stale.State, stale.Reasons)
	}
	if stale.NextStep != adoption.StepModelTable {
		t.Fatalf("public.stale_notes nextStep=%q, want model-table", stale.NextStep)
	}
	if envelope.Result.Totals.Modelled != 1 || envelope.Result.Totals.CandidateOnly != 1 {
		t.Fatalf("totals=%+v, want modelled=1 candidateOnly=1", envelope.Result.Totals)
	}
}
