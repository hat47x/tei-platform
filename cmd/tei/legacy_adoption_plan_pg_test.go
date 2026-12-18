package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The adoption plan must read an existing system's catalog the way an adopter
// meets it: tables the declaration only partly covers, a declared column the
// database does not have, a table nobody has claimed, and a foreign key that is
// physically enforced but not accepted as a business Relation.
//
// The shipped example test (cli_xtea_example_adoption_pg_test.go) observes back
// tables TEI itself created. This test starts from a schema TEI never created:
// every state below is decided from the hand-written declarations and the
// hand-written DDL, never from a previous run's output.
//
// A missing DSN skips the test; a skip is not a pass, and the workflow that runs
// this file rejects a skip that names the DSN.
func TestLegacySchemaAdoptionPlanReportsEveryCoverageState(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ADOPTION_LEGACY_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ADOPTION_LEGACY_PG_DSN is unset; the legacy schema adoption plan was not run")
	}
	if os.Getenv("TEI_ADOPTION_LEGACY_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create and drop a probe schema without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the disposable database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q", actual)
	}

	// The probe lives in its own schema so it can coexist with the other suites
	// that share this disposable database, and so cleanup removes all of it.
	const probeSchema = "legacy_adoption_probe"
	drop := func() {
		if _, err := db.Exec("drop schema if exists " + probeSchema + " cascade"); err != nil {
			t.Errorf("cannot drop the probe schema: %v", err)
		}
	}
	drop()
	t.Cleanup(drop)
	_, err = db.Exec(`create schema ` + probeSchema + `;
create table ` + probeSchema + `.customers (
    customer_id bigint primary key,
    customer_name varchar(80) not null,
    legacy_flag boolean not null default false
);
create table ` + probeSchema + `.order_lines (
    order_id bigint not null,
    line_no integer not null,
    quantity integer not null,
    unit_price numeric(12,2) not null,
    primary key (order_id, line_no)
);
create table ` + probeSchema + `.notes (
    note_id bigint primary key,
    body text
);
create table ` + probeSchema + `.audit_log (
    audit_id bigint primary key,
    happened_at timestamp not null,
    note text
);
alter table ` + probeSchema + `.order_lines
    add constraint order_lines_customer_fk foreign key (order_id)
    references ` + probeSchema + `.customers (customer_id);`)
	if err != nil {
		t.Fatalf("cannot create the legacy schema: %v", err)
	}

	// The adopter's declarations. They are deliberately not a copy of the
	// catalog: customers and order_lines are mapped, `note` is declared but the
	// column does not exist, audit_log is unclaimed, and the foreign key is not
	// declared as a Relation. Those differences are the states this test
	// expects, written before the CLI runs.
	root := t.TempDir()
	writeProbeFile(t, root, "tei.workspace.yaml", `workspace: legacy_adoption_probe
formatVersion: 1
sources:
  - semantic
  - databases
`)
	writeProbeFile(t, root, "semantic/sales/order.tei", `namespace sales

data Customers {
    candidate-key CustomerKey {
        field sales.customers.customer_id
    }
    attribute customerId type std.integer
    attribute customerName type std.text
}

data OrderLines {
    candidate-key OrderLineKey {
        field sales.order_lines.order_id
        field sales.order_lines.line_no
    }
    attribute orderId type std.integer
    attribute lineNo type std.integer
    attribute quantity type std.integer
    attribute unitPrice type std.money
    attribute note type std.text
}

data Notes {
    candidate-key NoteKey {
        field sales.notes.note_id
    }
    attribute noteId type std.integer
    attribute body type std.text
}
`)
	writeProbeFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	writeProbeFile(t, root, "databases/sales-core/persistence/customers.tei", `persist sales_core.customers {
    database sales_core
    semantic sales.customers
    table `+probeSchema+`.customers

    column sales.customers.customer_id -> customer_id storage int64 required
    column sales.customers.customer_name -> customer_name storage varchar required

    primary-key sales.customers.customer_id
}
`)
	writeProbeFile(t, root, "databases/sales-core/persistence/order-lines.tei", `persist sales_core.order_lines {
    database sales_core
    semantic sales.order_lines
    table `+probeSchema+`.order_lines

    column sales.order_lines.order_id -> order_id storage int64 required
    column sales.order_lines.line_no -> line_no storage int64 required
    column sales.order_lines.quantity -> quantity storage int64 required
    column sales.order_lines.unit_price -> unit_price storage decimal required
    column sales.order_lines.note -> note storage text optional

    primary-key sales.order_lines.order_id
    primary-key sales.order_lines.line_no
}
`)
	writeProbeFile(t, root, "databases/sales-core/persistence/notes.tei", `persist sales_core.notes {
    database sales_core
    semantic sales.notes
    table `+probeSchema+`.notes

    column sales.notes.note_id -> note_id storage int64 required
    column sales.notes.body -> body storage text required

    primary-key sales.notes.note_id
}
`)

	binary := buildCLIForLifecycle(t)
	argvDSN, passwordEnv := connectionWithoutPassword(t, dsn)
	run := func(t *testing.T, args ...string) string {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(), passwordEnv...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("argv=%q: %v\n%s", redactDSNs(args), err, output)
		}
		if strings.Contains(string(output), "PGPASSWORD") {
			t.Fatalf("argv=%q leaked the password environment: %s", redactDSNs(args), output)
		}
		return string(output)
	}

	if output := run(t, "validate", "-workspace", root); !strings.Contains(output, "ok") {
		t.Fatalf("the adopter's declarations did not validate: %s", output)
	}

	observedPath := filepath.Join(t.TempDir(), "observed.json")
	run(t, "db-introspect", "-provider", "postgres", "-dsn", argvDSN,
		"-database", "sales_core", "-snapshot-out", observedPath)
	if _, err := os.Stat(observedPath); err != nil {
		t.Fatalf("db-introspect wrote no snapshot: %v", err)
	}

	type tableRow struct {
		Table               string   `json:"table"`
		State               string   `json:"state"`
		NextStep            string   `json:"nextStep"`
		SemanticData        string   `json:"semanticData"`
		MappedColumns       []string `json:"mappedColumns"`
		ObservedColumns     []string `json:"observedColumns"`
		UnmappedInMapping   []string `json:"unmappedInMapping"`
		MissingInCatalog    []string `json:"missingInCatalog"`
		NullabilityDrift    []string `json:"nullabilityDrift"`
		AcceptedCandidateKe []string `json:"acceptedCandidateKeys"`
		Reasons             []string `json:"reasons"`
	}
	type totals struct {
		Tables          int `json:"tables"`
		Modelled        int `json:"modelled"`
		MappedWithDrift int `json:"mappedWithDrift"`
		CandidateOnly   int `json:"candidateOnly"`
		Unexplained     int `json:"unexplained"`
	}
	decodePlan := func(body string) ([]tableRow, totals) {
		t.Helper()
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Tables []tableRow `json:"tables"`
				Totals totals     `json:"totals"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			t.Fatalf("the plan did not answer JSON: %v\n%s", err, body)
		}
		if !envelope.OK {
			t.Fatalf("the plan did not report ok: %s", body)
		}
		return envelope.Result.Tables, envelope.Result.Totals
	}

	rows, planTotals := decodePlan(run(t, "adoption-plan", "-workspace", root,
		"-observed", observedPath, "-aspect", "tables"))
	byTable := map[string]tableRow{}
	for _, row := range rows {
		byTable[row.Table] = row
	}

	// 1. A mapped table whose declared columns all exist is modelled, and the
	//    column the declaration does not know is reported, not dropped.
	customers, ok := byTable[probeSchema+".customers"]
	if !ok {
		t.Fatalf("the plan did not report %s.customers: %v", probeSchema, rows)
	}
	if customers.State != "modelled" || customers.NextStep != "none" || customers.SemanticData != "sales.customers" {
		t.Fatalf("customers=%+v, want modelled/none with sales.customers", customers)
	}
	if len(customers.UnmappedInMapping) != 1 || customers.UnmappedInMapping[0] != "legacy_flag" {
		t.Fatalf("customers unmappedInMapping=%v, want [legacy_flag]", customers.UnmappedInMapping)
	}

	// 2. A mapped table whose declared column is absent is drift, and the
	//    missing column is named. A plan that silently passed this column would
	//    let a stale declaration read as adopted.
	orderLines, ok := byTable[probeSchema+".order_lines"]
	if !ok {
		t.Fatalf("the plan did not report %s.order_lines: %v", probeSchema, rows)
	}
	if orderLines.State != "mapped-with-drift" || orderLines.NextStep != "reconcile-mapping" {
		t.Fatalf("order_lines=%+v, want mapped-with-drift/reconcile-mapping", orderLines)
	}
	if len(orderLines.MissingInCatalog) != 1 || orderLines.MissingInCatalog[0] != "note" {
		t.Fatalf("order_lines missingInCatalog=%v, want [note]", orderLines.MissingInCatalog)
	}

	// 2b. NULL drift on its own table: the declaration requires `body`, the
	// catalog lets it be NULL, and no mapped column is missing. A row with a
	// missing column returns before this comparison, so the two kinds of drift
	// are pinned on separate tables.
	notes, ok := byTable[probeSchema+".notes"]
	if !ok {
		t.Fatalf("the plan did not report %s.notes: %v", probeSchema, rows)
	}
	if notes.State != "mapped-with-drift" || notes.NextStep != "reconcile-mapping" {
		t.Fatalf("notes=%+v, want mapped-with-drift/reconcile-mapping", notes)
	}
	if len(notes.MissingInCatalog) != 0 {
		t.Fatalf("notes missingInCatalog=%v, want none", notes.MissingInCatalog)
	}
	if len(notes.NullabilityDrift) != 1 ||
		notes.NullabilityDrift[0] != "body: declared required but the catalog allows NULL" {
		t.Fatalf("notes nullabilityDrift=%v, want the body NULL drift", notes.NullabilityDrift)
	}
	if !legacyAdoptionHasReason(notes.Reasons, "column-nullability-drift") {
		t.Fatalf("notes reasons=%v, want column-nullability-drift", notes.Reasons)
	}

	// 3. A table the declarations never claim is candidate-only and asks to be
	//    modelled; it is not silently treated as not-there.
	if audit, ok := byTable[probeSchema+".audit_log"]; !ok {
		t.Fatalf("the plan did not report the unclaimed table %s.audit_log: %v", probeSchema, rows)
	} else if audit.State != "candidate-only" || audit.NextStep != "model-table" {
		t.Fatalf("audit_log=%+v, want candidate-only/model-table", audit)
	}

	// 4. The totals must count every table once, with nothing unexplained.
	if planTotals.Tables != 4 || planTotals.Modelled != 1 || planTotals.MappedWithDrift != 2 ||
		planTotals.CandidateOnly != 1 || planTotals.Unexplained != 0 {
		t.Fatalf("totals=%+v, want 4 tables and 1/2/1/0 by state", planTotals)
	}

	// 5. The physical foreign key is observed and reported as not accepted, with
	//    its delete action, and no declared action to compare it with.
	var relations struct {
		OK     bool `json:"ok"`
		Result struct {
			Relations []struct {
				Name             string `json:"name"`
				FromTable        string `json:"fromTable"`
				ToTable          string `json:"toTable"`
				State            string `json:"state"`
				NextStep         string `json:"nextStep"`
				ObservedOnDelete string `json:"observedOnDelete"`
				DeclaredOnDelete string `json:"declaredOnDelete"`
			} `json:"relations"`
			Totals struct {
				Relations     int `json:"relations"`
				CandidateOnly int `json:"candidateOnly"`
				Modelled      int `json:"modelled"`
			} `json:"totals"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run(t, "adoption-plan", "-workspace", root,
		"-observed", observedPath, "-aspect", "relations")), &relations); err != nil {
		t.Fatalf("the relations plan did not answer JSON: %v", err)
	}
	if !relations.OK || len(relations.Result.Relations) != 1 {
		t.Fatalf("the relations plan did not report the one physical foreign key: %+v", relations.Result)
	}
	relation := relations.Result.Relations[0]
	if relation.Name != "order_lines_customer_fk" || relation.State != "candidate-only" ||
		relation.NextStep != "declare-and-store" {
		t.Fatalf("relation=%+v, want order_lines_customer_fk candidate-only/declare-and-store", relation)
	}
	if relation.ObservedOnDelete != "no-action" {
		t.Fatalf("observedOnDelete=%q, want no-action", relation.ObservedOnDelete)
	}
	if relation.DeclaredOnDelete != "" {
		t.Fatalf("declaredOnDelete=%q, want empty: nothing declared an action", relation.DeclaredOnDelete)
	}
	if relations.Result.Totals.Relations != 1 || relations.Result.Totals.CandidateOnly != 1 || relations.Result.Totals.Modelled != 0 {
		t.Fatalf("relations totals=%+v, want 1 relation and 0 modelled", relations.Result.Totals)
	}

	// 6. The next actions separate what a caller can author from what no read
	//    can decide; this adopter has three author steps and one finished table.
	var actions struct {
		OK     bool `json:"ok"`
		Result struct {
			Actions []struct {
				Object   string   `json:"object"`
				Aspect   string   `json:"aspect"`
				Coverage string   `json:"coverage"`
				Action   string   `json:"action"`
				Reasons  []string `json:"reasons"`
			} `json:"actions"`
			Totals struct {
				Actions  int `json:"actions"`
				Observe  int `json:"observe"`
				Author   int `json:"author"`
				AskOwner int `json:"askOwner"`
				None     int `json:"none"`
			} `json:"totals"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run(t, "adoption-plan", "-workspace", root,
		"-observed", observedPath, "-aspect", "next-actions")), &actions); err != nil {
		t.Fatalf("the next-actions plan did not answer JSON: %v", err)
	}
	if !actions.OK {
		t.Fatalf("the next-actions plan did not report ok")
	}
	if actions.Result.Totals.Actions != 5 || actions.Result.Totals.Author != 4 ||
		actions.Result.Totals.None != 1 || actions.Result.Totals.AskOwner != 0 {
		t.Fatalf("next-actions totals=%+v, want 5 actions with author 4 and none 1", actions.Result.Totals)
	}
	kinds := map[string]string{}
	for _, action := range actions.Result.Actions {
		kinds[action.Object+"/"+action.Aspect] = action.Action
	}
	for wantObject, wantAction := range map[string]string{
		probeSchema + ".audit_log/tables":   "author",
		probeSchema + ".notes/tables":       "author",
		probeSchema + ".order_lines/tables": "author",
		// The relation action names the two observed tables it joins, not the
		// constraint name: that is the object a caller would declare.
		probeSchema + ".order_lines -> " + probeSchema + ".customers/relations": "author",
		probeSchema + ".customers/tables":                                       "none",
	} {
		if kinds[wantObject] != wantAction {
			t.Fatalf("next action for %s=%q, want %q (actions=%v)", wantObject, kinds[wantObject], wantAction, kinds)
		}
	}
}

// writeProbeFile writes one file of the probe Workspace, creating parents.
func writeProbeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// hasReason reports whether reasons names want, so a test states which reason
// it needs instead of comparing a whole list that may gain entries.
func legacyAdoptionHasReason(reasons []string, want string) bool {
	for _, reason := range reasons {
		if reason == want {
			return true
		}
	}
	return false
}
