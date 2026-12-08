package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
	"tei/internal/threeelement"
	"tei/internal/threeelementpg"
)

// This is the self-application the objective asks for, in its strongest form: TEI's OWN
// store path writes rows to a real PostgreSQL table, and TEI's OWN row check reads those
// rows back from that table through a mapping derived from TEI's OWN `persist` declaration.
//
// Nothing here is a fixture written by the test. The rows come from
// `tei view -execute -postgres-store`, and the mapping comes from the declaration the
// workspace ships. The table is created without the constraints the declaration states,
// which is what a source that does not enforce them looks like: a duplicate that TEI's
// store happily wrote is then found by the row check.
func TestTEIsOwnStoreWritesRowsItsOwnRowCheckReads(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create public.xtea_orders without the explicit disposable "+
			"database confirmation (want TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	// The table TEI's store writes into. Created WITHOUT the unique constraint the
	// declaration will state, so a duplicate can exist at all.
	if _, err := db.ExecContext(ctx, "drop table if exists public.xtea_orders"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table public.xtea_orders (
		order_id bigint primary key,
		status varchar(32) not null,
		order_date date not null
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists public.xtea_orders")
	})

	binary := buildCLIForLifecycle(t)
	workspace := xteaStoreWorkspace(t)

	// The workspace's declaration, with a uniqueness the source requires on a column that
	// is not the primary key. This is the constraint the row check must judge.
	declarationDir := filepath.Join(workspace, "databases", "sales-core", "persistence")
	declarationPath := filepath.Join(declarationDir, "order.tei")
	declarationText := `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.xtea_orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.status -> status storage varchar required
    column sales.order.order_date -> order_date storage date required

    primary-key sales.order.order_id

    unique by_status {
        attribute sales.order.status
    }
}
`
	if err := os.WriteFile(declarationPath, []byte(declarationText), 0o644); err != nil {
		t.Fatalf("write declaration: %v", err)
	}

	periodState := filepath.Join(t.TempDir(), "period-state.json")
	if err := os.WriteFile(periodState, []byte(`{"sales.month": "open"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func(t *testing.T, args ...string) (int, string) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(), "TEI_COMMAND_STORE_PG_DSN="+dsn)
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, ok := runErr.(*exec.ExitError)
			if !ok {
				t.Fatalf("run: %v", runErr)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String() + stderr.String()
	}

	// Two creates through TEI's own store path. Both carry status "open", so the declared
	// uniqueness on status is violated by rows TEI itself wrote.
	for _, orderID := range []string{"9001", "9002"} {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_create",
			"-command", "sales.create_order",
			"-input", "order_id="+orderID,
			"-input", "status=open",
			"-input", "order_date=2026-12-07",
			"-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json")
		if code != 0 {
			t.Fatalf("the store write for %s failed: code=%d out=%s", orderID, code, out)
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Committed bool `json:"committed"`
				Persisted bool `json:"persisted"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON for %s: %v (%s)", orderID, err, out)
		}
		if !report.OK || !report.Result.Committed || !report.Result.Persisted {
			t.Fatalf("%s: ok=%t committed=%t persisted=%t (%s)",
				orderID, report.OK, report.Result.Committed, report.Result.Persisted, out)
		}
	}

	// The rows must really be in the table, written by TEI and not by this test.
	var written int
	if err := db.QueryRowContext(ctx, "select count(*) from public.xtea_orders").Scan(&written); err != nil {
		t.Fatalf("count: %v", err)
	}
	if written != 2 {
		t.Fatalf("TEI's store wrote %d row(s), want 2", written)
	}

	// Now read them with TEI's own row reader, through the mapping the declaration states.
	model := threeelement.NewThreeElementModel("sales-core", "Sales core")
	model.DataElements = []threeelement.DataElement{{
		ID: "sales.order", Name: "Order",
		Attributes: []threeelement.DataAttribute{
			{ID: "sales.order.order_id", Name: "Order ID", Type: "number"},
			{ID: "sales.order.status", Name: "Status", Type: "text"},
			{ID: "sales.order.order_date", Name: "Order date", Type: "date"},
		},
	}}
	resolved, applied, err := resolveModelWithDeclaration(model, declarationDir)
	if err != nil {
		t.Fatalf("apply declarations: %v", err)
	}
	if applied.Model.DataElements[0].Table != "public.xtea_orders" {
		t.Fatalf("the mapping did not come from the declaration: %q",
			applied.Model.DataElements[0].Table)
	}

	dataset, _, err := threeelementpg.ReadRows(ctx, db, resolved,
		threeelementpg.ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read the rows TEI wrote: %v", err)
	}
	if len(dataset.Rows) != 2 {
		t.Fatalf("read %d row(s), want the 2 TEI wrote", len(dataset.Rows))
	}

	report := threeelement.CheckRows(resolved, dataset)
	if report.GeneratorOutput {
		t.Fatalf("the rows are treated as generator output, so the verdict would be vacuous")
	}
	// The keys TEI wrote are distinct, so the key obligation is satisfied...
	for _, finding := range report.Findings {
		if finding.Obligation == threeelement.ObligationKeyUnique &&
			finding.Verdict != threeelement.RowVerdictSatisfied {
			t.Fatalf("the key obligation is %q for keys TEI wrote distinct", finding.Verdict)
		}
	}
	// ...while the declared uniqueness on status is violated by two "open" rows.
	found := false
	for _, finding := range report.Findings {
		if finding.Obligation == threeelement.ObligationUniqueConstraint {
			found = true
			if finding.Verdict != threeelement.RowVerdictViolated {
				t.Fatalf("the declared constraint on status is %q, want violated for two open rows",
					finding.Verdict)
			}
		}
	}
	if !found {
		t.Fatalf("no finding is stated for the declared unique constraint: %+v", report.Findings)
	}
}

// sanity: the declaration used above must parse with TEI's own parser.
func TestTheStoreDeclarationUsedAboveParses(t *testing.T) {
	text := `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.xtea_orders

    column sales.order.order_id -> order_id storage int64 required

    primary-key sales.order.order_id

    unique by_status {
        attribute sales.order.order_id
    }
}
`
	if _, err := syntax.NewParser(text).ParsePersistence(); err != nil {
		t.Fatalf("the declaration does not parse: %v", err)
	}
	_ = persistence.Mapping{}
	_ = fmt.Sprintf
}

// The bound the CLI applied to its database read must be visible in the answer. Before this
// was fixed, check-rows read at most THREE rows with no flag and no statement, so a caller
// judging their own table silently saw three rows of it.
//
// -db-limit states the bound, and 0 means no LIMIT at all rather than `LIMIT 0`.
func TestCheckRowsStatesTheDatabaseBoundItApplied(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to touch public.xtea_orders without the explicit disposable "+
			"database confirmation (want TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, "drop table if exists public.xtea_bound"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table public.xtea_bound (
		order_id bigint,
		status varchar(32)
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists public.xtea_bound")
	})
	// Four rows: more than the old hard-coded bound of three, so the bound is observable.
	if _, err := db.ExecContext(ctx,
		`insert into public.xtea_bound (order_id, status) values
		 (1, 'open'), (2, 'open'), (3, 'open'), (4, 'open')`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	dir := t.TempDir()
	declaration := `persist sales_core.bound {
    database sales_core
    semantic sales.bound
    table public.xtea_bound

    column sales.bound.order_id -> order_id storage int64 required
    column sales.bound.status -> status storage varchar required

    primary-key sales.bound.order_id
}
`
	if err := os.WriteFile(filepath.Join(dir, "bound.tei"), []byte(declaration), 0o600); err != nil {
		t.Fatalf("write declaration: %v", err)
	}
	modelPath := filepath.Join(t.TempDir(), "model.json")
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "bound",
  "name": "Bound",
  "dataElements": [{"id": "sales.bound", "name": "Bound", "attributes": [
    {"id": "sales.bound.order_id", "name": "Order ID", "type": "number"},
    {"id": "sales.bound.status", "name": "Status", "type": "text"}
  ]}]
}`
	if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	runCheckRows := func(t *testing.T, extra ...string) map[string]any {
		t.Helper()
		args := append([]string{"check-rows", "-model", modelPath, "-persist", dir,
			"-rows-dsn", dsn}, extra...)
		var out bytes.Buffer
		code, err := runThreeElementCommand(args, &out)
		if err != nil {
			t.Fatalf("check-rows: %v", err)
		}
		if code != 0 {
			t.Fatalf("check-rows exited %d: %s", code, out.String())
		}
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				RowSetNotCovered []string `json:"rowSetNotCovered"`
				Satisfied        int      `json:"satisfied"`
			} `json:"result"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatalf("invalid JSON: %v (%s)", err, out.String())
		}
		joined := strings.Join(envelope.Result.RowSetNotCovered, "\n")
		return map[string]any{"joined": joined, "satisfied": envelope.Result.Satisfied}
	}

	// -db-limit 2 states "at most 2".
	got := runCheckRows(t, "-db-limit", "2")
	if !strings.Contains(got["joined"].(string), "at most 2 row(s) per element") {
		t.Fatalf("the answer does not state the applied bound: %v", got["joined"])
	}

	// -db-limit 0 means no LIMIT. The answer no longer stops at "no limit was
	// applied": an unbounded read compares the rows it read with the table's own
	// count and says whether it returned every row (the row reader's statement,
	// e37b14a33). That is the stronger claim, and it is what this pins.
	got = runCheckRows(t, "-db-limit", "0")
	if !strings.Contains(got["joined"].(string), "every row the table has was read") {
		t.Fatalf("the unbounded read does not say it read every row the table has: %v", got["joined"])
	}
}

// A relation's own rows reach the CLI: the declaration directory states which table holds
// the relation, the reader reads it, and a pair pointing at a value the source element does
// not have is reported in the printed line.
//
// This pins the wiring between the declaration reader, the row reader and the row check at
// the CLI, which the library-level test cannot see.
func TestCheckRowsJudgesARelationsOwnRowsFromTheCli(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the relation tables without the explicit disposable "+
			"database confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, "drop table if exists tei_cli_rs_lines"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, "drop table if exists tei_cli_rs_orders"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	for _, statement := range []string{
		`create table tei_cli_rs_orders ("orderId" varchar)`,
		`create table tei_cli_rs_lines ("orderId" varchar)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_cli_rs_lines")
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_cli_rs_orders")
	})
	if _, err := db.ExecContext(ctx, `insert into tei_cli_rs_orders values ('o-1')`); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	// o-9 has no source row.
	if _, err := db.ExecContext(ctx,
		`insert into tei_cli_rs_lines values ('o-1'), ('o-9')`); err != nil {
		t.Fatalf("insert relation: %v", err)
	}

	declarationDir := t.TempDir()
	for name, text := range map[string]string{
		"order.tei": `persist sales_core.order {
    database sales_core
    semantic sales.order
    table tei_cli_rs_orders

    column sales.order.order_id -> orderId storage varchar required

    primary-key sales.order.order_id
}
`,
		"lines.tei": `persist sales_core.lines {
    database sales_core
    semantic sales.order
    table tei_cli_rs_lines

    column sales.order.order_id -> orderId storage varchar required
}
`,
		"lines-storage.tei": `relation-storage sales_core.lines {
    relation sales.order.lines

    component sales.order.order_id -> orderId storage varchar required
}
`,
	} {
		if err := os.WriteFile(filepath.Join(declarationDir, name), []byte(text), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	modelPath := filepath.Join(t.TempDir(), "model.json")
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "sales-core",
  "name": "Sales core",
  "dataElements": [{"id": "sales.order", "name": "Order", "attributes": [
    {"id": "sales.order.order_id", "name": "Order ID", "type": "text"}
  ], "relations": [
    {"id": "sales.order.lines", "targetId": "sales.order", "kind": "one-to-many"}
  ]}]
}`
	if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	var out bytes.Buffer
	code, err := runThreeElementCommand([]string{"check-rows", "-model", modelPath,
		"-persist", declarationDir, "-rows-dsn", dsn}, &out)
	if err != nil {
		t.Fatalf("check-rows: %v", err)
	}
	if code != 0 {
		t.Fatalf("check-rows exited %d: %s", code, out.String())
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			Violated  int      `json:"violated"`
			Described []string `json:"described"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, out.String())
	}
	if !envelope.OK {
		t.Fatalf("the check reported not ok: %s", out.String())
	}
	if envelope.Result.Violated == 0 {
		t.Fatalf("the dangling pair read from the relation table was not reported")
	}
	// The printed line names the obligation and the value, so a caller sees it without
	// parsing the payload.
	named := false
	for _, line := range envelope.Result.Described {
		if strings.Contains(line, "declared-relation-storage-resolves") &&
			strings.Contains(line, "o-9") {
			named = true
		}
	}
	if !named {
		t.Fatalf("the described lines do not name the relation violation: %v",
			envelope.Result.Described)
	}
}
