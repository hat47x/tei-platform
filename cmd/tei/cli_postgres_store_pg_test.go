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

// This is a REAL PostgreSQL round trip through the product CLI: the user runs
// `tei view -command ... -execute -postgres-store`, and the declared effect
// reaches a real database.
//
// The workspace is the X-TEA example (examples/xtea-lowcode), copied into a
// temporary directory and given one addition: a persistence mapping that names
// the table and the columns. Nothing else is added. The application side writes
// no SQL, no column name, no key layout and no code — the capability declares
// the effect, the pattern binds the inputs to attributes, and the mapping says
// where the rows live.
//
// The test holds to:
//
//   - the CLI path exists and is selectable without naming a table,
//   - the DSN comes from the environment, not from an argument,
//   - the row that reaches the database is the one the declaration describes,
//   - the response says "persisted" only because an independent read saw the row,
//   - an update that names one column leaves the other column alone.
//
// It is opt-in and needs a dedicated disposable database. Never point it at a
// live database: it creates and drops public.xtea_orders.
//
//	CREATE DATABASE tei_command_pg_e2e;
//	TEI_COMMAND_STORE_PG_DSN='postgres://.../tei_command_pg_e2e?sslmode=disable' \
//	  TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e \
//	  go test ./cmd/tei -run TestCLIAppliesADeclaredEffectToRealPostgres -v
func TestCLIAppliesADeclaredEffectToRealPostgres(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.xtea_order_lines cascade`); err != nil {
		t.Fatalf("reset detail table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.xtea_orders cascade`); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_order_lines cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.xtea_orders cascade`)
	})
	// The tables are the ones the persistence mappings name. Writing them by hand
	// here is what a user does before the first save; the point of the test is
	// that the CLI then finds them through the declaration.
	if _, err := db.ExecContext(ctx, `create table public.xtea_orders (
		order_id bigint primary key,
		status varchar(32) not null,
		order_date date not null
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	// The detail table the example's own persistence declaration names
	// (examples/xtea-lowcode/databases/sales-core/persistence/order_line.tei).
	if _, err := db.ExecContext(ctx, `create table public.xtea_order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		quantity numeric not null,
		amount numeric
	)`); err != nil {
		t.Fatalf("create the detail table: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	workspace := xteaStoreWorkspace(t)

	// The X-TEA example declares period sales.month over sales.order, and a
	// period that has no state refuses the write. The state lives outside the
	// model, so the caller supplies it; this is the same file the CLI's
	// -period-state option reads.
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
				t.Fatalf("run the CLI: %v", runErr)
			}
			code = exit.ExitCode()
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q emitted stderr: %q", args, stderr.String())
		}
		return code, stdout.String()
	}

	t.Run("the flag needs an execution", func(t *testing.T) {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_create",
			"-postgres-store")
		if code == 0 {
			t.Fatalf("-postgres-store without -execute was accepted: %s", out)
		}
		if !strings.Contains(out, "-execute") {
			t.Fatalf("the refusal does not name the missing flag: %s", out)
		}
	})

	t.Run("the two stores cannot both be chosen", func(t *testing.T) {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_create",
			"-command", "sales.create_order",
			"-execute", "-reference-store", "-postgres-store")
		if code == 0 {
			t.Fatalf("two stores were accepted: %s", out)
		}
	})

	t.Run("a declared create reaches the real database", func(t *testing.T) {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_create",
			"-command", "sales.create_order",
			"-input", "order_id=9001",
			"-input", "status=open",
			"-input", "order_date=2026-12-07",
			"-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json")
		if code != 0 {
			t.Fatalf("the CLI failed: code=%d out=%s", code, out)
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Committed   bool   `json:"committed"`
				Persisted   bool   `json:"persisted"`
				Persistence string `json:"persistence"`
				Effect      struct {
					Kind string `json:"kind"`
					Data string `json:"data"`
				} `json:"effect"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, out)
		}
		if !report.OK {
			t.Fatalf("the CLI reported not ok: %s", out)
		}
		if !report.Result.Committed {
			t.Fatalf("the CLI did not report a commit: %s", out)
		}
		// The response must say the row was persisted, because an independent
		// read of the stored resource saw it. Reporting "not-applicable
		// persistence" for a real database write would be false.
		if !report.Result.Persisted || report.Result.Persistence != "resource-observed" {
			t.Fatalf("persisted=%t persistence=%q, expected a resource observation", report.Result.Persisted, report.Result.Persistence)
		}
		if report.Result.Effect.Kind != "create" || report.Result.Effect.Data != "sales.order" {
			t.Fatalf("effect=%+v", report.Result.Effect)
		}

		// Independent read: the row must be in the real table.
		var status, orderDate string
		if err := db.QueryRowContext(ctx, `select status, order_date::text from public.xtea_orders where order_id = 9001`).Scan(&status, &orderDate); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "open" || orderDate != "2026-12-07" {
			t.Fatalf("status=%q order_date=%q", status, orderDate)
		}
	})

	t.Run("the pattern path carries no detail-row flag", func(t *testing.T) {
		// The Owner decision of 2026-12-12 (#8095) settled the route: a
		// save_collection runs through the operation contract's DetailSet and
		// the standardadapter.CollectionAdapter (tei collection-save), never
		// through the pattern path's -execute. So the pattern path has no
		// detail-row flag at all, and naming one is refused before anything
		// runs. The accepted route is measured in cli_collection_save_pg_test.go.
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_lines",
			"-command", "sales.create_order",
			"-input", "order_id=9101",
			"-rows", "[]",
			"-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json")
		if code == 0 {
			t.Fatalf("the pattern path accepted a detail-row flag; the decision says it must not carry one: %s", out)
		}
		if !strings.Contains(out, "rows") {
			t.Fatalf("the refusal does not name the flag it cannot accept: %s", out)
		}
		var lines int
		if err := db.QueryRowContext(ctx,
			`select count(*) from public.xtea_order_lines where order_id = 9101`).Scan(&lines); err != nil {
			t.Fatalf("independent read of the detail table: %v", err)
		}
		if lines != 0 {
			t.Fatalf("a refused detail-row run wrote %d line(s)", lines)
		}
	})

	t.Run("an update that does not state what it read changes nothing", func(t *testing.T) {
		for _, stated := range [][]string{nil, {"-input", "expected:status=open"}, {"-input", "expected_null:status=", "-input", "expected:order_date=2026-12-07"}} {
			args := []string{"view", "-workspace", workspace,
				"-application", "order_entry", "-pattern", "order_entry.order_update",
				"-command", "sales.update_order_status",
				"-input", "order_id=9001", "-input", "status=cancelled", "-input", "order_date=2026-12-07",
				"-period-state", periodState, "-execute", "-postgres-store", "-format", "json"}
			code, out := run(t, append(args, stated...)...)
			if code == 0 || len(stated) < 4 && !strings.Contains(out, "does not state the value read for sales.order.order_date") {
				t.Errorf("stated=%v: code=%d out=%s", stated, code, out)
			}
			var status string
			if err := db.QueryRowContext(ctx, `select status from public.xtea_orders where order_id = 9001`).Scan(&status); err != nil || status != "open" {
				t.Errorf("stated=%v: stored status=%q err=%v, want open", stated, status, err)
			}
		}
	})

	t.Run("an update does not leave a closed half by naming an open date", func(t *testing.T) {
		firstHalfClosed := filepath.Join(t.TempDir(), "period-closed.json")
		if err := os.WriteFile(firstHalfClosed, []byte(`{"sales.month#1": "closed"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ name, read, refusal string }{
			{"no read date", "", "does not state the value read for sales.order.order_date"},
			{"the stored date", "2026-12-07", "COMMAND_PERIOD_CORRECTION_REQUIRED"},
			{"a date that is not stored", "2026-12-25", "COMMAND_RESOURCE_CONFLICT"},
		} {
			args := []string{"view", "-workspace", workspace,
				"-application", "order_entry", "-pattern", "order_entry.order_update",
				"-command", "sales.update_order_status",
				"-input", "order_id=9001", "-input", "status=cancelled", "-input", "expected:status=open",
				"-input", "order_date=2026-12-25",
				"-period-state", firstHalfClosed, "-execute", "-postgres-store", "-format", "json"}
			if tc.read != "" {
				args = append(args, "-input", "expected:order_date="+tc.read)
			}
			if code, out := run(t, args...); code == 0 || !strings.Contains(out, tc.refusal) {
				t.Errorf("%s: code=%d out=%s, want %s", tc.name, code, out, tc.refusal)
			}
			var status, orderDate string
			if err := db.QueryRowContext(ctx, `select status, order_date::text from public.xtea_orders where order_id = 9001`).Scan(&status, &orderDate); err != nil || status != "open" || orderDate != "2026-12-07" {
				t.Errorf("%s: stored status=%q order_date=%q err=%v", tc.name, status, orderDate, err)
			}
		}
	})

	t.Run("a declared update changes only the column it names", func(t *testing.T) {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_update",
			"-command", "sales.update_order_status",
			"-input", "order_id=9001",
			"-input", "status=cancelled",
			"-input", "expected:status=open",
			"-input", "order_date=2026-12-07",
			"-input", "expected:order_date=2026-12-07",
			"-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json")
		if code != 0 {
			t.Fatalf("the CLI failed: code=%d out=%s", code, out)
		}
		var status, orderDate string
		if err := db.QueryRowContext(ctx, `select status, order_date::text from public.xtea_orders where order_id = 9001`).Scan(&status, &orderDate); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "cancelled" {
			t.Fatalf("status=%q", status)
		}
		// The update restates order_date, so it must keep its value.
		if orderDate != "2026-12-07" {
			t.Fatalf("order_date=%q, an unnamed column was lost", orderDate)
		}
	})

	t.Run("a create whose key is already stored is refused and changes nothing", func(t *testing.T) {
		code, out := run(t, "view", "-workspace", workspace,
			"-application", "order_entry", "-pattern", "order_entry.order_create",
			"-command", "sales.create_order",
			"-input", "order_id=9001",
			"-input", "status=again",
			"-input", "order_date=2026-12-08",
			"-period-state", periodState,
			"-execute", "-postgres-store", "-format", "json")
		if code == 0 {
			t.Fatalf("a duplicate key was accepted: %s", out)
		}
		var status, orderDate string
		if err := db.QueryRowContext(ctx, `select status, order_date::text from public.xtea_orders where order_id = 9001`).Scan(&status, &orderDate); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "cancelled" || orderDate != "2026-12-07" {
			t.Fatalf("status=%q order_date=%q, a refused create changed the row", status, orderDate)
		}
	})
}

// xteaStoreWorkspace copies the X-TEA example and adds the one declaration the
// example does not have: where the rows live. The update capability and its
// record pattern are added in the same named-input shape the create already
// uses, because the example's own update capability takes a whole Data and so
// names no attribute. The declarations are all it takes: no code, no SQL, no
// column name.
func xteaStoreWorkspace(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	target := t.TempDir()
	if err := os.CopyFS(target, os.DirFS(root)); err != nil {
		t.Fatalf("copy the X-TEA example workspace: %v", err)
	}
	dir := filepath.Join(target, "databases", "sales-core", "persistence")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mapping := "persist sales_core.order {\n" +
		"    database sales_core\n" +
		"    semantic sales.order\n" +
		"    table public.xtea_orders\n" +
		"\n" +
		"    column sales.order.order_id -> order_id storage int64 required\n" +
		"    column sales.order.status -> status storage varchar required\n" +
		"    column sales.order.order_date -> order_date storage date required\n" +
		"\n" +
		"    primary-key sales.order.order_id\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(dir, "order.tei"), []byte(mapping), 0o644); err != nil {
		t.Fatal(err)
	}
	capabilityPath := filepath.Join(target, "semantic", "sales", "update.tei")
	capability := "namespace sales\n" +
		"\n" +
		"capability update_order_status {\n" +
		"    input order_id sales.order.order_id\n" +
		"    input status sales.order.status\n" +
		"    input order_date sales.order.order_date\n" +
		"    outcome updated sales.order\n" +
		"    effect update sales.order\n" +
		"}\n"
	if err := os.WriteFile(capabilityPath, []byte(capability), 0o644); err != nil {
		t.Fatal(err)
	}
	// The multi-level save: the capability states that it updates the header and
	// accepts the detail Data, and requires the detail-set digest. The
	// derivation turns exactly that into a save_collection operation whose
	// contract names the detail set (#8095).
	collectionCapability := "namespace sales\n" +
		"\n" +
		"capability save_order_lines {\n" +
		"    input order_id std.identifier\n" +
		"    input lines sales.order_line\n" +
		"    detailGuard digest\n" +
		"    outcome updated sales.order\n" +
		"    outcome conflict sales.order\n" +
		"    effect update sales.order\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(target, "semantic", "sales", "save-lines.tei"), []byte(collectionCapability), 0o644); err != nil {
		t.Fatal(err)
	}
	// The capability needs a binding before the driver chain can run it: the
	// same `realize <capability> with custom go` declaration the other writes in
	// this fixture use. The composition resolves the adapter per binding.
	bindingDir := filepath.Join(target, "applications", "order-entry", "realizations")
	if err := os.MkdirAll(bindingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bindingDir, "save-lines.tei"),
		[]byte("realize sales.save_order_lines with custom go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	patternDir := filepath.Join(target, "applications", "order-entry", "patterns")
	pattern := "pattern order_entry.order_update record {\n" +
		"    data sales.order\n" +
		"    interaction {\n" +
		"        item sales.order.order_id\n" +
		"        item sales.order.status\n" +
		"        item sales.order.order_date\n" +
		"        command sales.update_order_status {\n" +
		"            input order_id sales.order.order_id\n" +
		"            input status sales.order.status\n" +
		"            input order_date sales.order.order_date\n" +
		"        }\n" +
		"    }\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(patternDir, "order-update.tei"), []byte(pattern), 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}

// xteaReceiptWorkspace is xteaStoreWorkspace with the collection capability
// declaring `receipt required`: the confirmed result must be recorded in the
// same transaction as the effect (#8096).
func xteaReceiptWorkspace(t *testing.T) string {
	t.Helper()
	target := xteaStoreWorkspace(t)
	capabilityPath := filepath.Join(target, "semantic", "sales", "save-lines.tei")
	declaration := "namespace sales\n" +
		"\n" +
		"capability save_order_lines {\n" +
		"    input order_id std.identifier\n" +
		"    input lines sales.order_line\n" +
		"    detailGuard digest\n" +
		"    receipt required\n" +
		"    outcome updated sales.order\n" +
		"    outcome conflict sales.order\n" +
		"    effect update sales.order\n" +
		"}\n"
	if err := os.WriteFile(capabilityPath, []byte(declaration), 0o644); err != nil {
		t.Fatal(err)
	}
	// A second binding directory is not needed: xteaStoreWorkspace already
	// declares the custom-Go binding for this capability.
	return target
}
