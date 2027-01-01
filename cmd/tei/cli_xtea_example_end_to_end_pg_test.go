package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The shipped example itself runs the chain the product promises, on its own
// declarations: TEI generates the DDL from the example's persistence mapping,
// TEI's own store writes rows through the example's commands, TEI's own row
// check reads those rows back and judges them, and the on-delete policy the
// example declares is enforced by the database — deleting an order through TEI
// removes its lines. Nothing in this test writes a declaration or a mapping;
// the copy of examples/xtea-lowcode is used exactly as shipped.
func TestTheShippedExampleRunsDeclarationToDDLToWriteToReadToRowCheck(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_XTEA_EXAMPLE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_XTEA_EXAMPLE_PG_DSN unset")
	}
	if os.Getenv("TEI_XTEA_EXAMPLE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the example tables without the explicit disposable "+
			"database confirmation (want TEI_XTEA_EXAMPLE_PG_CONFIRM_ISOLATED=%s)", databaseName)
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

	// The workspace is the shipped example, copied as-is.
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}
	exampleRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	workspace := filepath.Join(t.TempDir(), "xtea-lowcode")
	if err := os.CopyFS(workspace, os.DirFS(exampleRoot)); err != nil {
		t.Fatalf("copy the shipped example: %v", err)
	}
	persistDir := filepath.Join(workspace, "databases", "sales-core", "persistence")

	binary := buildCLIForLifecycle(t)
	run := func(t *testing.T, args ...string) (int, string) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(),
			"TEI_COMMAND_STORE_PG_DSN="+dsn,
			"TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED="+databaseName,
		)
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, isExit := runErr.(*exec.ExitError)
			if !isExit {
				t.Fatalf("run %v: %v", args, runErr)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String() + stderr.String()
	}

	// Declaration → DDL: the statements come from TEI rendering the shipped
	// mapping, not from this test.
	code, out := run(t, "desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if code != 0 {
		t.Fatalf("desired-schema failed: code=%d out=%s", code, out)
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	// xtea_notes is not part of the example but may exist from earlier probing
	// against the same disposable database; a restrict key from it would block
	// dropping xtea_orders, so it goes first.
	for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
		exec("drop table if exists " + table)
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
			_, _ = db.ExecContext(context.Background(), "drop table if exists "+table)
		}
	})
	for _, statement := range strings.Split(out, ";\n") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		exec(statement + ";")
	}

	// The shipped declaration's cascade must be in the created key: the
	// constraint is what makes the later deletion remove the line.
	var confdeltype string
	if err := db.QueryRowContext(ctx,
		`select confdeltype from pg_constraint where conname = 'order_line_order'`).Scan(&confdeltype); err != nil {
		t.Fatalf("read pg_constraint: %v", err)
	}
	if confdeltype != "c" {
		t.Fatalf("the created key's delete action is %q, want 'c' (cascade)", confdeltype)
	}

	periodState := filepath.Join(t.TempDir(), "period-state.json")
	if err := os.WriteFile(periodState, []byte(`{"sales.month": "open"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Write: TEI's own store, through the example's own commands.
	code, out = run(t, "view", "-workspace", workspace,
		"-application", "order_entry", "-pattern", "order_entry.order_create",
		"-command", "sales.create_order",
		"-input", "order_id=9001",
		"-input", "status=open",
		"-input", "order_date=2026-12-09",
		"-period-state", periodState,
		"-execute", "-postgres-store", "-format", "json")
	if code != 0 {
		t.Fatalf("the order write failed: code=%d out=%s", code, out)
	}
	code, out = run(t, "view", "-workspace", workspace,
		"-application", "order_entry", "-pattern", "order_entry.line_create",
		"-command", "sales.create_line",
		"-input", "order_line_id=9101",
		"-input", "order_id=9001",
		"-input", "quantity=2",
		"-execute", "-postgres-store", "-format", "json")
	if code != 0 {
		t.Fatalf("the line write failed: code=%d out=%s", code, out)
	}

	// Read + judge: the shipped declarations carry the mapping to TEI's row
	// check, and the rows TEI wrote are clean under it.
	modelPath := filepath.Join(t.TempDir(), "example-model.json")
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "sales-core",
  "name": "Sales core",
  "dataElements": [
    {"id": "sales.order", "name": "Order", "attributes": [
      {"id": "sales.order.order_id", "name": "Order ID", "type": "number"},
      {"id": "sales.order.status", "name": "Status", "type": "text"}
    ]},
    {"id": "sales.order_line", "name": "Order line", "attributes": [
      {"id": "sales.order_line.order_line_id", "name": "Line ID", "type": "number"},
      {"id": "sales.order_line.order_id", "name": "Order ID", "type": "number"},
      {"id": "sales.order_line.quantity", "name": "Quantity", "type": "number"}
    ]}
  ]
}`
	if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	readRows := func(t *testing.T) map[string]any {
		t.Helper()
		code, out := run(t, "three-element", "check-rows", "-model", modelPath,
			"-persist", persistDir, "-rows-dsn", dsn, "-db-limit", "0")
		if code != 0 {
			t.Fatalf("check-rows failed: code=%d out=%s", code, out)
		}
		var envelope struct {
			OK     bool           `json:"ok"`
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &envelope); err != nil {
			t.Fatalf("invalid check-rows JSON: %v (%s)", err, out)
		}
		if !envelope.OK {
			t.Fatalf("check-rows reported not ok: %s", out)
		}
		return envelope.Result
	}

	result := readRows(t)
	if violated, _ := result["violated"].(float64); violated != 0 {
		t.Fatalf("the rows TEI wrote are judged violated: %+v", result)
	}

	// The delete is refused as a whole while a payment restricts it, and reaches
	// only the declared rows once it does not (#6058, #1129).
	for _, command := range [][]string{
		{"order_entry.order_create", "sales.create_order", "order_id=9002", "status=open", "order_date=2026-12-09"},
		{"order_entry.line_create", "sales.create_line", "order_line_id=9102", "order_id=9002", "quantity=5"},
		{"order_entry.payment_create", "sales.create_payment", "payment_id=9201", "order_id=9001"},
	} {
		args := []string{"view", "-workspace", workspace, "-application", "order_entry",
			"-pattern", command[0], "-command", command[1], "-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json"}
		for _, input := range command[2:] {
			args = append(args, "-input", input)
		}
		if code, out := run(t, args...); code != 0 {
			t.Fatalf("%s failed: code=%d out=%s", command[1], code, out)
		}
	}
	// Every write statement on the three tables advances a sequence. A sequence
	// is not rolled back, so an attempt that was undone is still counted.
	exec("drop sequence if exists public.xtea_write_attempts")
	exec("create sequence public.xtea_write_attempts")
	exec(`create or replace function public.xtea_count_write() returns trigger language plpgsql as
		$$ begin perform nextval('public.xtea_write_attempts'); return null; end $$`)
	for _, table := range []string{"public.xtea_orders", "public.xtea_order_lines", "public.xtea_payments"} {
		exec("create trigger count_write before insert or update or delete on " + table +
			" for each statement execute function public.xtea_count_write()")
	}
	t.Cleanup(func() {
		// Registered after the table cleanup, so this runs first and the triggers
		// still depend on the function.
		_, _ = db.ExecContext(context.Background(), "drop function if exists public.xtea_count_write() cascade")
		_, _ = db.ExecContext(context.Background(), "drop sequence if exists public.xtea_write_attempts")
	})
	observe := func(t *testing.T) (rows string, attempts int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `select
			coalesce((select string_agg(o::text, ' ' order by order_id) from public.xtea_orders o), '') || ' | ' ||
			coalesce((select string_agg(l::text, ' ' order by order_line_id) from public.xtea_order_lines l), '') || ' | ' ||
			coalesce((select string_agg(p::text, ' ' order by payment_id) from public.xtea_payments p), ''),
			(select case when is_called then last_value else 0 end from public.xtea_write_attempts)`).Scan(&rows, &attempts); err != nil {
			t.Fatalf("read the three tables: %v", err)
		}
		return rows, attempts
	}
	deleteOrder := func(orderID string, extra ...string) []string {
		return append([]string{"view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_delete",
			"-command", "sales.delete_order",
			"-input", "order_id=" + orderID, "-input", "order_date=2026-12-09",
			"-format", "json"}, extra...)
	}
	commit := []string{"-period-state", periodState, "-execute", "-postgres-store"}
	for _, refusal := range []struct {
		name     string
		args     []string
		code     int
		says     []string
		attempts bool
	}{
		{"checking the command without executing it", deleteOrder("9001"), 0, []string{"sales.delete_order"}, false},
		{"an actor without the capability", deleteOrder("9001", append([]string{"-allow-capability", "sales.create_order"}, commit...)...),
			1, []string{"COMMAND_UNAUTHORIZED"}, false},
		{"a payment that restricts the delete", deleteOrder("9001", commit...), 1, []string{"payment_order"}, true},
		{"an order that does not exist", deleteOrder("9999", commit...), 1, nil, true},
	} {
		t.Run("nothing is removed by "+refusal.name, func(t *testing.T) {
			before, attemptsBefore := observe(t)
			code, out := run(t, refusal.args...)
			after, attemptsAfter := observe(t)
			t.Logf("exit=%d write attempts=%d out=%s", code, attemptsAfter-attemptsBefore, out)
			if code != refusal.code {
				t.Errorf("exit=%d, want %d", code, refusal.code)
			}
			for _, want := range refusal.says {
				if !strings.Contains(out, want) {
					t.Errorf("the answer does not contain %q", want)
				}
			}
			if after != before {
				t.Errorf("rows changed\nbefore: %s\nafter:  %s", before, after)
			}
			if attempted := attemptsAfter > attemptsBefore; attempted != refusal.attempts {
				t.Errorf("write attempted=%t, want %t", attempted, refusal.attempts)
			}
		})
	}
	code, out = run(t, "view", "-workspace", workspace,
		"-application", "order_entry", "-pattern", "order_entry.payment_delete",
		"-command", "sales.delete_payment",
		"-input", "payment_id=9201", "-input", "order_id=9001",
		"-execute", "-postgres-store", "-format", "json")
	if code != 0 {
		t.Fatalf("the payment delete failed: code=%d out=%s", code, out)
	}

	// on-delete enforced: deleting the order through TEI removes its line from
	// the database.
	code, out = run(t, "view", "-workspace", workspace,
		"-application", "order_entry", "-pattern", "order_entry.order_delete",
		"-command", "sales.delete_order",
		"-input", "order_id=9001",
		"-input", "order_date=2026-12-09",
		"-period-state", periodState,
		"-execute", "-postgres-store", "-format", "json")
	if code != 0 {
		t.Fatalf("the order delete failed: code=%d out=%s", code, out)
	}

	var lines int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.xtea_order_lines where order_id = 9001`).Scan(&lines); err != nil {
		t.Fatalf("count lines after the delete: %v", err)
	}
	if lines != 0 {
		t.Fatalf("the cascade left %d line(s) behind; the policy is not enforced", lines)
	}
	var remaining string
	if err := db.QueryRowContext(ctx, `select
		(select string_agg(order_id::text, ',') from public.xtea_orders) || '/' ||
		(select string_agg(order_line_id::text, ',') from public.xtea_order_lines) || '/' ||
		(select count(*)::text from public.xtea_payments)`).Scan(&remaining); err != nil {
		t.Fatalf("read what the delete left: %v", err)
	}
	if remaining != "9002/9102/0" {
		t.Fatalf("remaining orders/lines/payments=%s, want only the other order and its line (9002/9102/0)", remaining)
	}

	result = readRows(t)
	if violated, _ := result["violated"].(float64); violated != 0 {
		t.Fatalf("after the cascade the remaining rows are judged violated: %+v", result)
	}

	// The order date chooses the half of the month, so naming a date in the open
	// half must not delete an order stored in the closed one (#6058).
	code, out = run(t, "view", "-workspace", workspace, "-application", "order_entry",
		"-pattern", "order_entry.order_create", "-command", "sales.create_order",
		"-input", "order_id=9300", "-input", "status=open", "-input", "order_date=2026-12-09",
		"-period-state", periodState, "-execute", "-postgres-store", "-format", "json")
	if code != 0 {
		t.Fatalf("the order write failed: code=%d out=%s", code, out)
	}
	firstHalfClosed := filepath.Join(t.TempDir(), "period-closed.json")
	if err := os.WriteFile(firstHalfClosed, []byte(`{"sales.month#1": "closed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	deleteClosed := func(date string) (int, string) {
		return run(t, "view", "-workspace", workspace, "-application", "order_entry",
			"-pattern", "order_entry.order_delete", "-command", "sales.delete_order",
			"-input", "order_id=9300", "-input", "order_date="+date,
			"-period-state", firstHalfClosed, "-execute", "-postgres-store", "-format", "json")
	}
	code, out = deleteClosed("2026-12-25")
	if code != 1 || !strings.Contains(out, "COMMAND_RESOURCE_CONFLICT") {
		t.Fatalf("a date in the open half was accepted: code=%d out=%s", code, out)
	}
	var kept int
	if err := db.QueryRowContext(ctx, "select count(*) from public.xtea_orders where order_id=9300").Scan(&kept); err != nil {
		t.Fatalf("read the order of the closed half: %v", err)
	}
	if kept != 1 {
		t.Fatalf("the order of the closed half was deleted")
	}
}
