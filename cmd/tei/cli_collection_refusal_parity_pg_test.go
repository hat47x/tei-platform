package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/studiohost"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

// TestBothEntrancesAnswerTheSameContractRefusal is a behavior parity check
// for the business rules of a detail-set save (#8363's rule set): the Studio
// screen entrance (a UI) and the CLI entrance (an API/batch caller) must answer
// the SAME COLLECTION_INPUT_* code for the SAME record without changing the database.
//
// Both entrances are designed to share writeentry.Compose. This test checks
// observed refusal parity, not the absence of duplicated implementation;
// two copies of the same rule could still pass it.
func TestBothEntrancesAnswerTheSameContractRefusal(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.xtea_orders without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	for _, statement := range []string{
		`drop table if exists public.xtea_order_lines cascade`,
		`drop table if exists public.xtea_orders cascade`,
		`create table public.xtea_orders (order_id bigint primary key, status varchar(32) not null, order_date date not null)`,
		`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric)`,
		`insert into public.xtea_orders values (9101, 'open', '2026-12-10')`,
		`insert into public.xtea_order_lines values (7000, 9101, 1, 1)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_order_lines cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_orders cascade`)
	})

	workspacePath := xteaStoreWorkspace(t)
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		t.Fatalf("load the workspace: %v", err)
	}
	entry, err := writeentry.Compose(ctx, dsn, loaded.World)
	if err != nil {
		t.Fatalf("compose the write entry: %v", err)
	}
	defer entry.Close()
	host, err := studiohost.NewReadOnly([]string{workspacePath})
	if err != nil {
		t.Fatalf("compose the Studio host: %v", err)
	}
	host.Execution = entry.Service()

	const operationID = "order_entry.save_collection.sales.order"
	const capabilityID = "sales.save_order_lines"
	const workspaceRef = "workspace-1"
	digestOf := func() string {
		t.Helper()
		digest, err := entry.Digests().StoredDigest(ctx, core.CanonicalID(capabilityID), "9101")
		if err != nil {
			t.Fatalf("read the stored digest: %v", err)
		}
		return digest
	}

	// The record is the SAME one for both entrances: a detail row that names a
	// parent this save does not belong to (the detail's own FK column points at
	// order 9999, while the save is for order 9101).
	refusalRecord := map[string]any{
		"sales.order.order_id": int64(9101),
		"detail_digest":        digestOf(),
		"sales.order.lines": []any{
			map[string]any{
				"sales.order_line.order_line_id": int64(7901),
				"sales.order_line.order_id":      int64(9999),
				"sales.order_line.quantity":      "2",
			},
		},
	}
	encoded, err := json.Marshal(refusalRecord)
	if err != nil {
		t.Fatalf("encode the refusal record: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	runCLI := func() (int, string) {
		command := exec.Command(binary, "collection-save",
			"-workspace", workspacePath,
			"-operation", operationID,
			"-record", string(encoded))
		command.Env = append(os.Environ(), "TEI_COMMAND_STORE_PG_DSN="+dsn)
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, ok := runErr.(*exec.ExitError)
			if !ok {
				t.Fatalf("run the CLI: %v", runErr)
			}
			code = exit.ExitCode()
		}
		if stderr.Len() > 0 {
			t.Fatalf("the CLI emitted stderr: %s", stderr.String())
		}
		return code, stdout.String()
	}

	// Compare independent database values, not just row counts: a refusal
	// must not replace a row, change its values, or update the parent.
	assertUnchanged := func(entrance string) {
		t.Helper()
		var parents, lines int
		if err := db.QueryRowContext(ctx, "select count(*) from public.xtea_orders").Scan(&parents); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, "select count(*) from public.xtea_order_lines").Scan(&lines); err != nil {
			t.Fatal(err)
		}
		if parents != 1 || lines != 1 {
			t.Fatalf("%s: parent/detail counts = %d/%d, want 1/1", entrance, parents, lines)
		}
		var orderID, lineID, lineParent int64
		var status, date, quantity, amount string
		if err := db.QueryRowContext(ctx, "select order_id, status, order_date::text from public.xtea_orders").Scan(&orderID, &status, &date); err != nil {
			t.Fatal(err)
		}
		if orderID != 9101 || status != "open" || date != "2026-12-10" {
			t.Fatalf("%s: parent = %d/%s/%s, want 9101/open/2026-12-10", entrance, orderID, status, date)
		}
		if err := db.QueryRowContext(ctx, "select order_line_id, order_id, quantity::text, amount::text from public.xtea_order_lines").Scan(&lineID, &lineParent, &quantity, &amount); err != nil {
			t.Fatal(err)
		}
		if lineID != 7000 || lineParent != 9101 || quantity != "1" || amount != "1" {
			t.Fatalf("%s: detail = %d/%d/%s/%s, want 7000/9101/1/1", entrance, lineID, lineParent, quantity, amount)
		}
	}
	assertUnchanged("before either entrance")
	studio := host.ExecuteDerivedOperation(workspaceRef, "order_entry", operationID, refusalRecord)
	if studio.OK {
		t.Fatalf("the Studio entrance accepted a record that names a different parent: %+v", studio)
	}
	if studio.Failure == nil {
		t.Fatalf("the Studio entrance answered neither a value nor a failure: %+v", studio)
	}
	const businessCode = "COLLECTION_INPUT_FK_MISMATCH"
	if !strings.Contains(studio.Failure.Message, businessCode) {
		t.Fatalf("the Studio refusal does not name %s: %+v", businessCode, studio.Failure)
	}
	assertUnchanged("Studio")

	cliCode, cliOut := runCLI()
	if cliCode == 0 {
		t.Fatalf("the CLI accepted the record the Studio entrance refused: %s", cliOut)
	}
	if !strings.Contains(cliOut, businessCode) {
		t.Fatalf("the CLI refusal does not name %s: %s", businessCode, cliOut)
	}
	assertUnchanged("CLI")

	// The envelopes differ (each entrance has its own failure vocabulary) but
	// the business rule's code is identical for this input. This observation
	// alone cannot prove that the rule has only one implementation.
	t.Logf("both entrances refuse the same record with %s: Studio failure code=%q", businessCode, studio.Failure.Code)
}
