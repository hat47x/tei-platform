package studiohost_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/studiohost"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

// provenCollectionWorkspace is the xtea-lowcode example with the declarations a
// save_collection needs: the order header mapping and the detail capability
// with detailGuard digest. It is a test copy; the repository example is not
// modified.
func provenCollectionWorkspace(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test file")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	target := t.TempDir()
	if err := os.CopyFS(target, os.DirFS(root)); err != nil {
		t.Fatalf("copy the X-TEA example workspace: %v", err)
	}
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(target, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("databases/sales-core/persistence/order.tei", "persist sales_core.order {\n"+
		"    database sales_core\n"+
		"    semantic sales.order\n"+
		"    table public.xtea_orders\n"+
		"\n"+
		"    column sales.order.order_id -> order_id storage int64 required\n"+
		"    column sales.order.status -> status storage varchar required\n"+
		"    column sales.order.order_date -> order_date storage date required\n"+
		"\n"+
		"    primary-key sales.order.order_id\n"+
		"}\n")
	write("semantic/sales/save-lines.tei", "namespace sales\n"+
		"\n"+
		"capability save_order_lines {\n"+
		"    input order_id std.identifier\n"+
		"    input lines sales.order_line\n"+
		"    detailGuard digest\n"+
		"    outcome updated sales.order\n"+
		"    outcome conflict sales.order\n"+
		"    effect update sales.order\n"+
		"}\n")
	write("applications/order-entry/realizations/save-lines.tei", "realize sales.save_order_lines with custom go\n")
	return target
}

func provenCollectionRows(t *testing.T, db *sql.DB) string {
	t.Helper()
	var rows string
	if err := db.QueryRow(`select coalesce(string_agg(order_line_id || ':' || quantity || ':' || coalesce(amount::text, 'null'), ' ' order by order_line_id), '') from public.xtea_order_lines where order_id = 9101`).Scan(&rows); err != nil {
		t.Fatalf("read the stored detail rows: %v", err)
	}
	return rows
}

func provenCollectionReset(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`drop trigger if exists studio_bulk_limit on public.xtea_order_lines`,
		`drop trigger if exists studio_bulk_unknown on public.xtea_order_lines`,
		`delete from public.xtea_order_lines where order_id = 9101`,
		`delete from public.xtea_orders where order_id = 9101`,
		`insert into public.xtea_orders (order_id, status, order_date) values (9101, 'open', '2026-12-10')`,
		`insert into public.xtea_order_lines (order_line_id, order_id, quantity, amount) values (7101, 9101, 40, 0), (7102, 9101, 40, 0)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func provenCollectionLimitTrigger(t *testing.T, db *sql.DB, deferred bool) {
	t.Helper()
	ctx := context.Background()
	function := `create or replace function public.studio_bulk_limit() returns trigger language plpgsql as $fn$
begin
  if (select coalesce(sum(quantity), 0) from public.xtea_order_lines where order_id = 9101) > 100 then
    raise exception 'studio bulk limit exceeded' using errcode = '23514';
  end if;
  return null;
end $fn$`
	if _, err := db.ExecContext(ctx, function); err != nil {
		t.Fatalf("create the limit trigger function: %v", err)
	}
	trigger := `create trigger studio_bulk_limit after insert or update or delete on public.xtea_order_lines for each row execute function public.studio_bulk_limit()`
	if deferred {
		trigger = `create constraint trigger studio_bulk_limit after insert or update or delete on public.xtea_order_lines deferrable initially deferred for each row execute function public.studio_bulk_limit()`
	}
	if _, err := db.ExecContext(ctx, trigger); err != nil {
		t.Fatalf("create the limit trigger: %v", err)
	}
}

func provenCollectionUnknownCommitTrigger(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`create or replace function public.studio_bulk_unknown() returns trigger language plpgsql as $fn$
begin
  raise exception 'completion unknown' using errcode = '40003';
end $fn$`,
		`create constraint trigger studio_bulk_unknown after insert or update or delete on public.xtea_order_lines deferrable initially deferred for each row execute function public.studio_bulk_unknown()`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func provenCollectionLine(id int64, quantity string) map[string]any {
	return map[string]any{
		"sales.order_line.order_line_id": id,
		"sales.order_line.quantity":      quantity,
		"sales.order_line.amount":        "0",
	}
}

func provenCollectionInput(digest string, rows ...map[string]any) map[string]any {
	lineValues := make([]any, len(rows))
	for i := range rows {
		lineValues[i] = rows[i]
	}
	return map[string]any{
		"sales.order.order_id": int64(9101),
		"detail_digest":        digest,
		"sales.order.lines":    lineValues,
	}
}

// testProvenCollectionSave is called from the existing real-PG proof test, so
// its new scenarios stay under the same CI-tested parent name. It measures a
// standard save_collection through the Studio entrance: a known 23514 at the
// statement and at COMMIT is an effect-known business rejection; an unknown
// COMMIT code (40003) stays unknown; every refusal leaves the stored rows
// unchanged in an independent connection.
func testProvenCollectionSave(t *testing.T, dsn string) {
	t.Helper()
	root := provenCollectionWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the collection workspace: %v", err)
	}
	entry, err := writeentry.Compose(context.Background(), dsn, loaded.World)
	if err != nil {
		t.Fatalf("compose the write entry: %v", err)
	}
	t.Cleanup(func() { _ = entry.Close() })
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`drop trigger if exists studio_bulk_limit on public.xtea_order_lines`,
		`drop trigger if exists studio_bulk_unknown on public.xtea_order_lines`,
		`drop table if exists public.xtea_order_lines cascade`,
		`drop table if exists public.xtea_orders cascade`,
		`create table public.xtea_orders (order_id bigint primary key, status varchar(32) not null, order_date date not null)`,
		`create table public.xtea_order_lines (order_line_id bigint primary key, order_id bigint not null, quantity numeric not null, amount numeric)`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `drop trigger if exists studio_bulk_limit on public.xtea_order_lines`)
		_, _ = writer.ExecContext(context.Background(), `drop trigger if exists studio_bulk_unknown on public.xtea_order_lines`)
		_, _ = writer.ExecContext(context.Background(), `drop table if exists public.xtea_order_lines cascade`)
		_, _ = writer.ExecContext(context.Background(), `drop table if exists public.xtea_orders cascade`)
	})
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("compose the Studio host: %v", err)
	}
	host.Execution = entry.Service()
	const operation = "order_entry.save_collection.sales.order"

	for _, scenario := range []struct {
		name            string
		wantKind        string
		wantRetry       string
		wantUnknown     bool
		wantAppliedRows string
		install         func()
		rows            []map[string]any
	}{
		{
			name: "success", wantKind: "business_rejection", wantRetry: "not_retryable",
			wantUnknown: false, wantAppliedRows: "7101:30:0 7102:30:0",
			install: func() {}, rows: []map[string]any{provenCollectionLine(7101, "30"), provenCollectionLine(7102, "30")},
		},
		{
			name: "immediate 23514", wantKind: "business_rejection", wantRetry: "not_retryable",
			wantUnknown: false, wantAppliedRows: "7101:40:0 7102:40:0",
			install: func() { provenCollectionLimitTrigger(t, writer, false) }, rows: []map[string]any{provenCollectionLine(7101, "70"), provenCollectionLine(7102, "30")},
		},
		{
			name: "deferred 23514", wantKind: "business_rejection", wantRetry: "not_retryable",
			wantUnknown: false, wantAppliedRows: "7101:40:0 7102:40:0",
			install: func() { provenCollectionLimitTrigger(t, writer, true) }, rows: []map[string]any{provenCollectionLine(7101, "70"), provenCollectionLine(7102, "40")},
		},
		{
			name: "deferred 40003", wantKind: "technical_failure", wantRetry: "lookup_first",
			wantUnknown: true, wantAppliedRows: "7101:40:0 7102:40:0",
			install: func() { provenCollectionUnknownCommitTrigger(t, writer) }, rows: []map[string]any{provenCollectionLine(7101, "30"), provenCollectionLine(7102, "30")},
		},
	} {
		t.Run("collection_"+scenario.name, func(t *testing.T) {
			provenCollectionReset(t, writer)
			scenario.install()
			digest, err := entry.Digests().StoredDigest(ctx, "sales.save_order_lines", "9101")
			if err != nil {
				t.Fatalf("read the detail-set digest: %v", err)
			}
			response := host.ExecuteDerivedOperation("workspace-1", "order_entry", operation, provenCollectionInput(digest, scenario.rows...))
			stored := provenCollectionRows(t, reader)
			if scenario.name == "success" {
				t.Logf("DSH08|studio_collection|case=%s|ok=%t|failure=%+v|stored=%s", scenario.name, response.OK, response.Failure, stored)
				if !response.OK || response.Value == nil || response.Failure != nil {
					t.Fatalf("success scenario did not run: %+v", response)
				}
			} else {
				t.Logf("DSH08|studio_collection|case=%s|ok=%t|failure=%q/%q/%q/%t|stored=%s", scenario.name, response.OK, response.Failure.Code, response.Failure.Kind, response.Failure.Retryable, response.Failure.EffectUnknown, stored)
				if response.OK || response.Value != nil || response.Failure == nil {
					t.Fatalf("%s: want a Failure, got %+v", scenario.name, response)
				}
				f := response.Failure
				if f.Code != "DERIVED_OPERATION_EXECUTION_FAILED" || f.Kind != scenario.wantKind ||
					f.Retryable != scenario.wantRetry || f.EffectUnknown != scenario.wantUnknown {
					t.Fatalf("%s: failure = %+v, want DERIVED_OPERATION_EXECUTION_FAILED/%s/%s/effectUnknown=%t", scenario.name, *f, scenario.wantKind, scenario.wantRetry, scenario.wantUnknown)
				}
			}
			if stored != scenario.wantAppliedRows {
				t.Fatalf("%s: stored rows = %s, want %s", scenario.name, stored, scenario.wantAppliedRows)
			}
		})
	}
}
