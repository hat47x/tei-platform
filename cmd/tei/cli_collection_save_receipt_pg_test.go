package main

// The same-transaction receipt (#8096, Owner decision of 2026-12-12): the
// confirmed-result record is written in the transaction that writes the effect,
// so the window where the rows are confirmed and the record is missing cannot be
// created by this route. The acceptance list A1-A8 is measured here on a real
// PostgreSQL.
//
//	TEI_COMMAND_STORE_PG_DSN='postgres://.../tei_command_pg_e2e?sslmode=disable' \
//	  TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e \
//	  go test ./cmd/tei -run TestTheCLIConfirmsTheResultInTheSameTransaction -v

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"tei/internal/receiptjournal"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

func TestTheCLIConfirmsTheResultInTheSameTransaction(t *testing.T) {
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
	// A second connection is what "readable from another connection" means: the
	// effect and the record are written by the CLI's transaction, and this
	// connection is not part of it.
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the independent reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}

	receipts, err := receiptjournal.New("public.xtea_receipts")
	if err != nil {
		t.Fatalf("receipt table name: %v", err)
	}
	const brokenTable = "public.xtea_receipts_broken"
	for _, statement := range []string{
		`drop table if exists public.xtea_order_lines cascade`,
		`drop table if exists public.xtea_orders cascade`,
		`drop table if exists public.xtea_receipts cascade`,
		`drop table if exists public.xtea_receipts_broken cascade`,
		`create table public.xtea_orders (order_id bigint primary key, status varchar(32) not null, order_date date not null)`,
		`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric)`,
		receipts.DDL(),
		// A table that refuses the success word is the deterministic way to make
		// the record write fail inside the transaction (A2).
		`create table public.xtea_receipts_broken (operation_id text primary key, request_digest text not null, outcome text not null check (outcome = 'never'))`,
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
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_receipts cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_receipts_broken cascade`)
	})

	workspacePath := xteaReceiptWorkspace(t)
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		t.Fatalf("load the copied workspace: %v", err)
	}
	entry, err := writeentry.Compose(ctx, dsn, loaded.World, writeentry.WithReceiptTable(string(receipts)))
	if err != nil {
		t.Fatalf("compose the write entry: %v", err)
	}
	defer entry.Close()

	const operationID = "order_entry.save_collection.sales.order"
	const capabilityID = "sales.save_order_lines"
	readDigest := func() string {
		t.Helper()
		digest, err := entry.Digests().StoredDigest(ctx, capabilityID, "9101")
		if err != nil {
			t.Fatalf("read the detail-set digest: %v", err)
		}
		return digest
	}
	recordOf := func(operationID string, digest string, rows ...map[string]any) string {
		t.Helper()
		record := map[string]any{
			"sales.order.order_id": int64(9101),
			"detail_digest":        digest,
			"operation_id":         operationID,
			"sales.order.lines":    toAny(rows),
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			t.Fatalf("encode the record: %v", err)
		}
		return string(encoded)
	}
	twoLines := []map[string]any{
		{"sales.order_line.order_line_id": int64(7101), "sales.order_line.quantity": "2", "sales.order_line.amount": "10.0"},
		{"sales.order_line.order_line_id": int64(7102), "sales.order_line.quantity": "3", "sales.order_line.amount": "12.5"},
	}
	lineCount := func() int {
		t.Helper()
		var count int
		if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&count); err != nil {
			t.Fatalf("independent read of the lines: %v", err)
		}
		return count
	}
	receiptCount := func() int {
		t.Helper()
		var count int
		if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_receipts`).Scan(&count); err != nil {
			t.Fatalf("independent read of the receipts: %v", err)
		}
		return count
	}

	binary := buildCLIForLifecycle(t)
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
				t.Fatalf("run the CLI: %v", runErr)
			}
			code = exit.ExitCode()
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q emitted stderr: %q", args, stderr.String())
		}
		return code, stdout.String()
	}
	collectionSave := func(t *testing.T, table string, record string) (int, string) {
		t.Helper()
		args := []string{"collection-save",
			"-workspace", workspacePath,
			"-operation", operationID,
			"-record", record}
		if table != "" {
			args = append(args, "-receipts", table)
		}
		return run(t, args...)
	}
	decodeOutcome := func(t *testing.T, out string) (bool, string, map[string]any) {
		t.Helper()
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Outcome string         `json:"outcome"`
				Payload map[string]any `json:"payload"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
		}
		return report.OK, report.Result.Outcome, report.Result.Payload
	}

	// recordA1 is the exact request A1 sends: a retry is the SAME request, so the
	// stated digest (which the first save changed) is not read again.
	var recordA1 string
	t.Run("A1 the set and the record commit together", func(t *testing.T) {
		recordA1 = recordOf("op-a1", readDigest(), twoLines...)
		code, out := collectionSave(t, string(receipts), recordA1)
		if code != 0 {
			t.Fatalf("the CLI failed: code=%d out=%s", code, out)
		}
		if ok, outcome, _ := decodeOutcome(t, out); !ok || outcome != "updated" {
			t.Fatalf("ok=%t outcome=%q out=%s", ok, outcome, out)
		}
		if count := lineCount(); count != 2 {
			t.Fatalf("independent read of the lines = %d, want the replacement set of 2", count)
		}
		// The record is read from a connection that did not take part in the
		// transaction the CLI ran.
		var outcome string
		if err := reader.QueryRowContext(ctx,
			`select outcome from public.xtea_receipts where operation_id = 'op-a1'`).Scan(&outcome); err != nil {
			t.Fatalf("independent read of the record: %v", err)
		}
		if outcome != "updated" {
			t.Fatalf("recorded outcome = %q", outcome)
		}
	})

	t.Run("A4 a retry of the same request replays and does not apply twice", func(t *testing.T) {
		// The same identity with the same request: the stored result is answered
		// and the set is untouched.
		before := lineCount()
		code, out := collectionSave(t, string(receipts), recordA1)
		if code != 0 {
			t.Fatalf("the retry failed: code=%d out=%s", code, out)
		}
		ok, outcome, payload := decodeOutcome(t, out)
		if !ok || outcome != "updated" || payload["replayed"] != true {
			t.Fatalf("a retry did not replay the stored result: ok=%t outcome=%q payload=%+v", ok, outcome, payload)
		}
		if after := lineCount(); after != before {
			t.Fatalf("a replayed retry changed the set: %d -> %d", before, after)
		}
		if count := receiptCount(); count != 1 {
			t.Fatalf("retries recorded %d receipts for one operation", count)
		}
	})

	t.Run("A5 the same identity with a different request keeps the stored result", func(t *testing.T) {
		before := lineCount()
		code, out := collectionSave(t, string(receipts), recordOf("op-a1", readDigest(),
			map[string]any{"sales.order_line.order_line_id": int64(7201), "sales.order_line.quantity": "9", "sales.order_line.amount": "1"}))
		if code != 1 {
			t.Fatalf("the CLI did not exit 1: code=%d out=%s", code, out)
		}
		ok, outcome, _ := decodeOutcome(t, out)
		if ok || outcome != "conflict" {
			t.Fatalf("a different request on a used identity did not answer conflict: ok=%t outcome=%q", ok, outcome)
		}
		if after := lineCount(); after != before {
			t.Fatalf("a refused identity reuse changed the set: %d -> %d", before, after)
		}
	})

	t.Run("A2 a record that fails takes the effect with it", func(t *testing.T) {
		before := lineCount()
		code, out := collectionSave(t, brokenTable, recordOf("op-a2", readDigest(), twoLines...))
		if code == 0 {
			t.Fatalf("a save whose record cannot be written was accepted: %s", out)
		}
		if after := lineCount(); after != before {
			t.Fatalf("a failed record left the effect applied: %d -> %d", before, after)
		}
	})

	t.Run("A3 a failing detail insert rolls the whole save back", func(t *testing.T) {
		before := lineCount()
		code, out := collectionSave(t, string(receipts), recordOf("op-a3", readDigest(),
			map[string]any{"sales.order_line.order_line_id": int64(7301), "sales.order_line.quantity": "1", "sales.order_line.amount": "1"},
			// The same key twice: the second insert fails inside the transaction.
			map[string]any{"sales.order_line.order_line_id": int64(7301), "sales.order_line.quantity": "2", "sales.order_line.amount": "2"}))
		if code == 0 {
			t.Fatalf("a save with a failing detail insert was accepted: %s", out)
		}
		if after := lineCount(); after != before {
			t.Fatalf("a failing detail insert rolled the set to %d, want the previous %d", after, before)
		}
		if count := receiptCount(); count != 1 {
			t.Fatalf("a failed save recorded a receipt: %d receipts", count)
		}
	})

	t.Run("A6 two concurrent runs of one operation apply once and record once", func(t *testing.T) {
		// Both runs use the same identity and the same request. The record's
		// primary key decides: exactly one transaction can insert it, and the
		// loser's whole transaction (effect and record) rolls back. A run that
		// starts after the winner committed answers the stored result instead.
		if _, err := db.ExecContext(ctx, `delete from public.xtea_receipts where operation_id = 'op-a6'`); err != nil {
			t.Fatalf("clear the identity: %v", err)
		}
		record := recordOf("op-a6", readDigest(), twoLines...)
		type outcome struct {
			code int
			out  string
		}
		results := make(chan outcome, 2)
		for i := 0; i < 2; i++ {
			go func() {
				code, out := collectionSave(t, string(receipts), record)
				results <- outcome{code: code, out: out}
			}()
		}
		successes := 0
		for i := 0; i < 2; i++ {
			result := <-results
			if result.code == 0 {
				successes++
			}
		}
		if successes == 0 {
			t.Fatal("both concurrent runs failed")
		}
		var count int
		if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_receipts where operation_id = 'op-a6'`).Scan(&count); err != nil {
			t.Fatalf("independent read of the record: %v", err)
		}
		if count != 1 {
			t.Fatalf("concurrent runs recorded %d receipts for one operation", count)
		}
		if lines := lineCount(); lines != 2 {
			t.Fatalf("concurrent runs left %d lines, want the replacement set of 2", lines)
		}
	})

	t.Run("A7 a lost record leaves the rows confirmed and the lookup unknown", func(t *testing.T) {
		// The record is removed by an operation outside this route (the state
		// #8096 measured). The rows stay confirmed, and the lookup answers
		// found=false - `unknown`, not "not applied".
		if _, err := db.ExecContext(ctx, `delete from public.xtea_receipts where operation_id = 'op-a1'`); err != nil {
			t.Fatalf("remove the record: %v", err)
		}
		var stored int
		if err := reader.QueryRowContext(ctx, `select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&stored); err != nil || stored == 0 {
			t.Fatalf("the rows are no longer confirmed: count=%d err=%v", stored, err)
		}
		_, found, err := entry.LookupReceipt(ctx, "op-a1")
		if err != nil {
			t.Fatalf("a lookup after the record was lost returned an error rather than an answer: %v", err)
		}
		if found {
			t.Fatal("the removed record was still found")
		}
	})
	t.Run("A8 a capability that requires a receipt is refused without a configured table", func(t *testing.T) {
		before := lineCount()
		code, out := collectionSave(t, "", recordOf("op-a8", readDigest(), twoLines...))
		if code == 0 {
			t.Fatalf("a receipt-required capability ran without a configured table: %s", out)
		}
		if !strings.Contains(out, "receipt") {
			t.Fatalf("the refusal does not name the receipt: %s", out)
		}
		if after := lineCount(); after != before {
			t.Fatalf("a refused receipt-required save changed the set: %d -> %d", before, after)
		}
	})
}
