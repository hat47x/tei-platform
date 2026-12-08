package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
    uses semantic sales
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
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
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
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "", "", 0)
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
	code, err := adoptionPlanJSON(&out, "", pathList{"observed.json"}, "", "", "", 0)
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

// TestAdoptionPlanAspectSelectsTablesOrRelations pins that the two halves are
// separate answers: the default reports tables, -aspect relations reports
// foreign keys, and each result carries its own schemaVersion. Merging them
// into one payload would let a caller read a modelled table as a modelled
// relation.
func TestAdoptionPlanAspectSelectsTablesOrRelations(t *testing.T) {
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
    {"schema": "public", "name": "orders", "kind": "table",
     "columns": [
       {"name": "order_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["order_id"],
     "foreignKeys": [
       {"name": "orders_customer_fk", "columns": ["customer_id"],
        "referencedSchema": "public", "referencedTable": "customers",
        "referencedColumns": ["customer_id"]}
     ]}
  ]
}`)

	var tables bytes.Buffer
	code, err := adoptionPlanJSON(&tables, root, pathList{observed}, "", "", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("tables: code=%d err=%v body=%s", code, err, tables.String())
	}
	var tablesEnvelope struct {
		Mode   string        `json:"mode"`
		Result adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(tables.Bytes(), &tablesEnvelope); err != nil {
		t.Fatalf("tables JSON: %v: %s", err, tables.String())
	}
	if tablesEnvelope.Mode != "tables" {
		t.Fatalf("tables mode=%q, want tables", tablesEnvelope.Mode)
	}
	if tablesEnvelope.Result.SchemaVersion != adoption.PlanSchemaVersion {
		t.Fatalf("tables result schemaVersion=%q", tablesEnvelope.Result.SchemaVersion)
	}

	var relations bytes.Buffer
	code, err = adoptionPlanJSON(&relations, root, pathList{observed}, "", "relations", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("relations: code=%d err=%v body=%s", code, err, relations.String())
	}
	var relationsEnvelope struct {
		Mode   string                `json:"mode"`
		Result adoption.RelationPlan `json:"result"`
	}
	if err := json.Unmarshal(relations.Bytes(), &relationsEnvelope); err != nil {
		t.Fatalf("relations JSON: %v: %s", err, relations.String())
	}
	if relationsEnvelope.Mode != "relations" {
		t.Fatalf("relations mode=%q, want relations", relationsEnvelope.Mode)
	}
	if relationsEnvelope.Result.SchemaVersion != adoption.RelationSchemaVersion {
		t.Fatalf("relations result schemaVersion=%q, want %q",
			relationsEnvelope.Result.SchemaVersion, adoption.RelationSchemaVersion)
	}
	if len(relationsEnvelope.Result.Relations) != 1 {
		t.Fatalf("relations=%d, want 1", len(relationsEnvelope.Result.Relations))
	}
	// The orders -> customers foreign key exists physically, but this Workspace
	// adopts only the customers table, so the relation is not adopted.
	row := relationsEnvelope.Result.Relations[0]
	if row.Name != "orders_customer_fk" {
		t.Fatalf("relation name=%q", row.Name)
	}
	if row.State == adoption.RelationModelled {
		t.Fatalf("relation reported modelled with no declared Relation (reasons=%v)", row.Reasons)
	}
}

// TestAdoptionPlanRejectsAnUnknownAspect keeps the closed vocabulary closed.
func TestAdoptionPlanRejectsAnUnknownAspect(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "columns", "", 0)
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
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
	if !strings.Contains(envelope.Error.Message, "tables, relations") {
		t.Fatalf("message does not name the accepted values: %q", envelope.Error.Message)
	}
}

// TestAdoptionPlanStagesAspectUsesTheExistingPhaseVocabulary pins that the third
// aspect reports the release-plan stages a caller already knows, and that each
// entry says which object it is about. A second stage vocabulary here would make
// a consumer learn two words for one migration.
func TestAdoptionPlanStagesAspectUsesTheExistingPhaseVocabulary(t *testing.T) {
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
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "stages", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Mode   string               `json:"mode"`
		Result adoption.StageReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("JSON: %v: %s", err, out.String())
	}
	if envelope.Mode != "stages" {
		t.Fatalf("mode=%q, want stages", envelope.Mode)
	}
	if envelope.Result.SchemaVersion != adoption.StageSchemaVersion {
		t.Fatalf("schemaVersion=%q, want %q", envelope.Result.SchemaVersion, adoption.StageSchemaVersion)
	}
	if len(envelope.Result.Entries) != 2 {
		t.Fatalf("entries=%d, want 2 (one per table)", len(envelope.Result.Entries))
	}
	// The adopted table has no step left, the unadopted one is at expand. These
	// are hand-decided from the fixture, not read back from the report.
	stages := map[string]string{}
	for _, entry := range envelope.Result.Entries {
		stages[entry.Object] = string(entry.Stage)
	}
	if stages["public.customers"] != "contract" {
		t.Fatalf("public.customers stage=%q, want contract", stages["public.customers"])
	}
	if stages["public.stale_notes"] != "expand" {
		t.Fatalf("public.stale_notes stage=%q, want expand", stages["public.stale_notes"])
	}
	if len(envelope.Result.StageMeaning) == 0 {
		t.Fatal("stageMeaning is empty; the report must define the words it uses")
	}
}

// TestAdoptionPlanProgressComparesTwoObservations pins the fourth aspect: it
// answers "did adoption advance", which needs two reads. The expectations are
// hand-decided: the earlier snapshot has stale_notes unadopted and customers
// adopted, and the later one adopts stale_notes too.
func TestAdoptionPlanProgressComparesTwoObservations(t *testing.T) {
	root := writeAdoptionWorkspace(t)

	earlier := writeObservedSnapshot(t, `{
  "database": "sales_core",
  "fingerprint": "read-earlier",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ], "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "stale_notes", "kind": "table",
     "columns": [{"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["id"]}
  ]
}`)
	later := writeObservedSnapshot(t, `{
  "database": "sales_core",
  "fingerprint": "read-later",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ], "primaryKey": ["customer_id"]}
  ]
}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{later}, earlier, "progress", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Mode   string                  `json:"mode"`
		Result adoption.ProgressReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("JSON: %v: %s", err, out.String())
	}
	if envelope.Mode != "progress" {
		t.Fatalf("mode=%q, want progress", envelope.Mode)
	}
	if envelope.Result.SchemaVersion != adoption.ProgressSchemaVersion {
		t.Fatalf("schemaVersion=%q, want %q", envelope.Result.SchemaVersion, adoption.ProgressSchemaVersion)
	}
	if envelope.Result.BeforeFingerprint != "read-earlier" || envelope.Result.AfterFingerprint != "read-later" {
		t.Fatalf("fingerprints=%q->%q", envelope.Result.BeforeFingerprint, envelope.Result.AfterFingerprint)
	}
	byObject := map[string]adoption.ProgressEntry{}
	for _, entry := range envelope.Result.Entries {
		byObject[entry.Object] = entry
	}
	// stale_notes was observed earlier and not later.
	if got := byObject["public.stale_notes"].Movement; got != adoption.ProgressDisappeared {
		t.Fatalf("stale_notes movement=%q, want disappeared", got)
	}
	// customers is adopted in both.
	if got := byObject["public.customers"].Movement; got != adoption.ProgressUnchanged {
		t.Fatalf("customers movement=%q, want unchanged", got)
	}
}

// TestAdoptionPlanProgressRequiresPrevious keeps the comparison from silently
// answering "nothing moved" when there is no earlier read to compare.
func TestAdoptionPlanProgressRequiresPrevious(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "progress", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "-previous") {
		t.Fatalf("message does not name -previous: %s", out.String())
	}
}

// TestAdoptionPlanProgressRefusesDifferentDatabases keeps two unrelated
// observations from being compared as progress.
func TestAdoptionPlanProgressRefusesDifferentDatabases(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	later := writeObservedSnapshot(t, observedCustomersTable)
	earlier := writeObservedSnapshot(t, `{"database": "other_db", "tables": []}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{later}, earlier, "progress", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "INVALID_ARGUMENT") {
		t.Fatalf("not INVALID_ARGUMENT: %s", out.String())
	}
}

// TestAdoptionPlanNextActionsAspectSeparatesWhoActs pins the fifth aspect
// through the CLI: the report says who moves next, not only what is missing.
func TestAdoptionPlanNextActionsAspectSeparatesWhoActs(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, `{
  "database": "sales_core",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ], "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "stale_notes", "kind": "table",
     "columns": [{"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["id"]}
  ]
}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "next-actions", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Mode   string                     `json:"mode"`
		Result adoption.NextActionsReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("JSON: %v: %s", err, out.String())
	}
	if envelope.Mode != "next-actions" {
		t.Fatalf("mode=%q, want next-actions", envelope.Mode)
	}
	if envelope.Result.SchemaVersion != adoption.NextActionSchemaVersion {
		t.Fatalf("schemaVersion=%q", envelope.Result.SchemaVersion)
	}
	actions := map[string]adoption.ActionKind{}
	for _, action := range envelope.Result.Actions {
		actions[action.Object] = action.Action
	}
	// customers is adopted in full: nothing outstanding.
	if actions["public.customers"] != adoption.ActionNone {
		t.Fatalf("public.customers action=%q, want none", actions["public.customers"])
	}
	// stale_notes is unadopted: the caller can author a declaration.
	if actions["public.stale_notes"] != adoption.ActionAuthor {
		t.Fatalf("public.stale_notes action=%q, want author", actions["public.stale_notes"])
	}
	if len(envelope.Result.ActionMeaning) == 0 {
		t.Fatal("actionMeaning is empty; the report must define the words it uses")
	}
}

// TestAdoptionPlanOverviewPlansSeveralDatabases pins the sixth aspect: a legacy
// system is rarely one database, so the overview reports each database
// separately and keeps a database outside the managed set out of the totals.
func TestAdoptionPlanOverviewPlansSeveralDatabases(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	// sales_core is declared by the fixture; other_db is not.
	managed := writeObservedSnapshot(t, `{
  "database": "sales_core",
  "fingerprint": "read-managed",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ], "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "stale_notes", "kind": "table",
     "columns": [{"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["id"]}
  ]
}`)
	outside := writeObservedSnapshot(t, `{
  "database": "other_db",
  "tables": [
    {"schema": "public", "name": "legacy_rows", "kind": "table",
     "columns": [{"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["id"]}
  ]
}`)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{managed, outside}, "", "overview", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Mode   string            `json:"mode"`
		Result adoption.Overview `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("JSON: %v: %s", err, out.String())
	}
	if envelope.Mode != "overview" {
		t.Fatalf("mode=%q, want overview", envelope.Mode)
	}
	// Only the managed database is planned.
	if len(envelope.Result.Databases) != 1 {
		t.Fatalf("databases=%d, want 1", len(envelope.Result.Databases))
	}
	if envelope.Result.Databases[0].Database != "sales_core" {
		t.Fatalf("database=%q, want sales_core", envelope.Result.Databases[0].Database)
	}
	// The undeclared database is reported as unmanaged, not dropped.
	if len(envelope.Result.Unmanaged) != 1 || envelope.Result.Unmanaged[0].Database != "other_db" {
		t.Fatalf("unmanaged=%+v, want other_db", envelope.Result.Unmanaged)
	}
	// Its table is not counted as TEI's.
	if envelope.Result.Totals.Tables != 2 {
		t.Fatalf("totals.tables=%d, want 2 (only the managed database)", envelope.Result.Totals.Tables)
	}
}

// TestAdoptionPlanRejectsRepeatedObservedForOneDatabase keeps the single-database
// aspects unambiguous: passing several snapshots to them is an argument error,
// not a silent "use the first".
func TestAdoptionPlanRejectsRepeatedObservedForOneDatabase(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	a := writeObservedSnapshot(t, observedCustomersTable)
	b := writeObservedSnapshot(t, observedCustomersTable)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{a, b}, "", "", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "repeatable only with -aspect overview") {
		t.Fatalf("message does not name the rule: %s", out.String())
	}
}
