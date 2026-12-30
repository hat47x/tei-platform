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

// Staged adoption is not a single jump from "nobody declared this table" to
// "modelled". A declaration comes first, the catalog is reconciled second, and a
// rollback has to be visible third. This test walks that path against a real
// PostgreSQL catalog and pins what the plan says at each step, so the states the
// guide explains are the states the CLI answers.
//
// The expected states are written from the declarations and the DDL below, never
// from a previous run: the workspace declares a column the catalog does not have
// (drift), adding it moves the table to modelled, dropping it moves it back.
// That is a catalog change the test performs, and the plan only reports it: the
// plan itself changes no database.
func TestAdoptionPlanFollowsAStagedChangeAndItsRollback(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ADOPTION_LEGACY_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ADOPTION_LEGACY_PG_DSN is unset; the staged adoption plan was not run")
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

	const probeSchema = "legacy_adoption_stage"
	drop := func() {
		if _, err := db.Exec("drop schema if exists " + probeSchema + " cascade"); err != nil {
			t.Errorf("cannot drop the probe schema: %v", err)
		}
	}
	drop()
	t.Cleanup(drop)
	if _, err := db.Exec(`
create schema ` + probeSchema + `;
create table ` + probeSchema + `.customers (
    customer_id bigint primary key,
    customer_name varchar(80) not null
);
create table ` + probeSchema + `.order_lines (
    order_id bigint not null,
    line_no integer not null,
    quantity integer not null,
    primary key (order_id, line_no)
);`); err != nil {
		t.Fatalf("cannot create the legacy schema: %v", err)
	}

	// The adopter's declaration includes the column a later migration adds. The
	// declaration is written once; the catalog catches up in step 2 and loses it
	// again in step 3.
	root := t.TempDir()
	writeStageFile(t, root, "tei.workspace.yaml", `workspace: legacy_adoption_stage
formatVersion: 1
sources:
  - semantic
  - databases
`)
	writeStageFile(t, root, "semantic/sales/order.tei", `namespace sales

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
    attribute note type std.text
}
`)
	writeStageFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	writeStageFile(t, root, "databases/sales-core/persistence/customers.tei", `persist sales_core.customers {
    database sales_core
    semantic sales.customers
    table `+probeSchema+`.customers

    column sales.customers.customer_id -> customer_id storage int64 required
    column sales.customers.customer_name -> customer_name storage varchar required

    primary-key sales.customers.customer_id
}
`)
	writeStageFile(t, root, "databases/sales-core/persistence/order-lines.tei", `persist sales_core.order_lines {
    database sales_core
    semantic sales.order_lines
    table `+probeSchema+`.order_lines

    column sales.order_lines.order_id -> order_id storage int64 required
    column sales.order_lines.line_no -> line_no storage int64 required
    column sales.order_lines.quantity -> quantity storage int64 required
    column sales.order_lines.note -> note storage text optional

    primary-key sales.order_lines.order_id
    primary-key sales.order_lines.line_no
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
		return string(output)
	}
	observe := func(t *testing.T, name string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		run(t, "db-introspect", "-provider", "postgres", "-dsn", argvDSN,
			"-database", "sales_core", "-snapshot-out", path)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("db-introspect wrote no snapshot for %s: %v", name, err)
		}
		return path
	}

	type tableState struct {
		Table            string   `json:"table"`
		State            string   `json:"state"`
		NextStep         string   `json:"nextStep"`
		MissingInCatalog []string `json:"missingInCatalog"`
		MappedColumns    []string `json:"mappedColumns"`
		ObservedColumns  []string `json:"observedColumns"`
	}
	tables := func(t *testing.T, snapshot string) map[string]tableState {
		t.Helper()
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Tables []tableState `json:"tables"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(run(t, "adoption-plan", "-workspace", root,
			"-observed", snapshot, "-aspect", "tables")), &envelope); err != nil {
			t.Fatalf("tables plan did not answer JSON: %v", err)
		}
		if !envelope.OK {
			t.Fatal("tables plan did not report ok")
		}
		byTable := map[string]tableState{}
		for _, row := range envelope.Result.Tables {
			byTable[row.Table] = row
		}
		return byTable
	}
	progress := func(t *testing.T, before, after string) map[string]struct {
		Before   string `json:"before"`
		After    string `json:"after"`
		Movement string `json:"movement"`
	} {
		t.Helper()
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Entries []struct {
					Object   string `json:"object"`
					Aspect   string `json:"aspect"`
					Before   string `json:"before"`
					After    string `json:"after"`
					Movement string `json:"movement"`
				} `json:"entries"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(run(t, "adoption-plan", "-workspace", root,
			"-observed", after, "-previous", before, "-aspect", "progress")), &envelope); err != nil {
			t.Fatalf("progress did not answer JSON: %v", err)
		}
		if !envelope.OK {
			t.Fatal("progress did not report ok")
		}
		byObject := map[string]struct {
			Before   string `json:"before"`
			After    string `json:"after"`
			Movement string `json:"movement"`
		}{}
		for _, entry := range envelope.Result.Entries {
			byObject[entry.Object+"/"+entry.Aspect] = struct {
				Before   string `json:"before"`
				After    string `json:"after"`
				Movement string `json:"movement"`
			}{entry.Before, entry.After, entry.Movement}
		}
		return byObject
	}

	orderLines := probeSchema + ".order_lines"

	// Step 1: the declaration is ahead of the catalog, so the plan reports drift
	// and names the column the catalog does not have.
	snapshot1 := observe(t, "observed-1.json")
	first := tables(t, snapshot1)
	if first[orderLines].State != "mapped-with-drift" ||
		first[orderLines].NextStep != "reconcile-mapping" ||
		len(first[orderLines].MissingInCatalog) != 1 ||
		first[orderLines].MissingInCatalog[0] != "note" {
		t.Fatalf("step 1: order_lines=%+v, want mapped-with-drift naming the missing note column", first[orderLines])
	}

	// Step 2 is the catalog catching up: the adopter applies the migration the
	// declaration expects. The test performs the DDL; the plan only observes it.
	if _, err := db.Exec("alter table " + probeSchema + ".order_lines add column note text"); err != nil {
		t.Fatalf("cannot add the declared column: %v", err)
	}
	snapshot2 := observe(t, "observed-2.json")
	second := tables(t, snapshot2)
	if second[orderLines].State != "modelled" || second[orderLines].NextStep != "none" {
		t.Fatalf("step 2: order_lines=%+v, want modelled/none once the catalog carries the column", second[orderLines])
	}
	if len(second[orderLines].MissingInCatalog) != 0 {
		t.Fatalf("step 2: order_lines still reports missing columns: %v", second[orderLines].MissingInCatalog)
	}

	// The human check the guide recommends: one line per table, no JSON reading.
	text := run(t, "adoption-plan", "-workspace", root, "-observed", snapshot2, "-aspect", "tables", "-format", "text")
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		t.Fatalf("the text invocation answered JSON: %s", text)
	}
	if !strings.Contains(text, "order_lines") || !strings.Contains(text, "modelled") {
		t.Fatalf("the text form does not state that order_lines is modelled:\n%s", text)
	}
	if strings.Contains(text, "missing in catalog: note") {
		t.Fatalf("the text form still reports the column as missing:\n%s", text)
	}

	// Progress between the two observations must name this table as advanced, and
	// must not claim anything else moved.
	moved := progress(t, snapshot1, snapshot2)
	entry, ok := moved[orderLines+"/tables"]
	if !ok {
		t.Fatalf("progress did not report %s: %v", orderLines, moved)
	}
	if entry.Before != "mapped-with-drift" || entry.After != "modelled" || entry.Movement != "advanced" {
		t.Fatalf("progress entry=%+v, want mapped-with-drift -> modelled as advanced", entry)
	}
	for object, other := range moved {
		if object == orderLines+"/tables" {
			continue
		}
		if other.Movement == "regressed" {
			t.Fatalf("progress reports an unexpected regression at %s: %+v", object, other)
		}
	}

	// Step 3 is the rollback: the column is dropped again. The plan must report
	// the same drift it started from, and progress must name it as a regression
	// rather than hide it behind an unchanged total.
	if _, err := db.Exec("alter table " + probeSchema + ".order_lines drop column note"); err != nil {
		t.Fatalf("cannot drop the added column: %v", err)
	}
	snapshot3 := observe(t, "observed-3.json")
	third := tables(t, snapshot3)
	if third[orderLines].State != "mapped-with-drift" ||
		len(third[orderLines].MissingInCatalog) != 1 ||
		third[orderLines].MissingInCatalog[0] != "note" {
		t.Fatalf("step 3: order_lines=%+v, want the drift back after the rollback", third[orderLines])
	}
	rolledBack := progress(t, snapshot2, snapshot3)
	entry, ok = rolledBack[orderLines+"/tables"]
	if !ok {
		t.Fatalf("progress after the rollback did not report %s: %v", orderLines, rolledBack)
	}
	if entry.Before != "modelled" || entry.After != "mapped-with-drift" || entry.Movement != "regressed" {
		t.Fatalf("rollback entry=%+v, want modelled -> mapped-with-drift as regressed", entry)
	}
}

// writeStageFile writes one file of the staged probe Workspace, creating parents.
func writeStageFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
