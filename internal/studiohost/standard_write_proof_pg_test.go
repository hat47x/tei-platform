package studiohost_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/studiohost"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

func dsh08ProofTrigger(t *testing.T, db *sql.DB, shape string) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`drop trigger if exists dsh08_proof_immediate on public.orders`,
		`drop trigger if exists dsh08_proof_deferred on public.orders`,
		`create or replace function public.dsh08_proof_raise() returns trigger language plpgsql as $fn$
begin
  if new.status = 'cancelled' then
    raise exception 'DSH08 studio proof constraint' using errcode = '23514';
  end if;
  return new;
end $fn$`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	trigger := `create trigger dsh08_proof_immediate before update on public.orders for each row execute function public.dsh08_proof_raise()`
	if shape == "deferred" {
		trigger = `create constraint trigger dsh08_proof_deferred after update on public.orders deferrable initially deferred for each row execute function public.dsh08_proof_raise()`
	}
	if _, err := db.ExecContext(ctx, trigger); err != nil {
		t.Fatalf("%s: %v", trigger, err)
	}
}

func TestAProvenStandardWriteClassifiesImmediateAndCommitConstraintsAtRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STUDIO_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_STUDIO_PG_DSN unset")
	}
	if os.Getenv("TEI_STUDIO_PG_CONFIRM_ISOLATED") != "tei_studio_e2e" {
		t.Fatal("refusing to create public.orders without the explicit disposable database confirmation")
	}
	root := executionWorkspaceRoot(t)
	// writeentry.Compose resolves the Data's persistence mapping without naming
	// a Database. Remove the fixture's unused archive mapping so the copy has one
	// mapping for sales.order, as the CLI and Studio compositions require.
	if err := os.RemoveAll(filepath.Join(root, "databases", "sales-archive")); err != nil {
		t.Fatalf("remove the archive mapping from the test workspace: %v", err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the execution workspace: %v", err)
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
		`drop trigger if exists dsh08_proof_immediate on public.orders`,
		`drop trigger if exists dsh08_proof_deferred on public.orders`,
		`drop table if exists public.orders cascade`,
		`create table public.orders (order_id bigint primary key, status text not null)`,
		`insert into public.orders (order_id, status) values (1, 'open')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `drop trigger if exists dsh08_proof_immediate on public.orders`)
		_, _ = writer.ExecContext(context.Background(), `drop trigger if exists dsh08_proof_deferred on public.orders`)
		_, _ = writer.ExecContext(context.Background(), `drop table if exists public.orders cascade`)
	})
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("compose host: %v", err)
	}
	host.Execution = entry.Service()

	for _, shape := range []string{"immediate", "deferred"} {
		t.Run(shape, func(t *testing.T) {
			for _, statement := range []string{
				`drop trigger if exists dsh08_proof_immediate on public.orders`,
				`drop trigger if exists dsh08_proof_deferred on public.orders`,
				`update public.orders set status = 'open' where order_id = 1`,
			} {
				if _, err := writer.ExecContext(ctx, statement); err != nil {
					t.Fatalf("%s: %v", statement, err)
				}
			}
			dsh08ProofTrigger(t, writer, shape)
			response := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", map[string]any{
				"sales.order.order_id":        "1",
				"sales.order.status":          "cancelled",
				"expected:sales.order.status": "open",
			})
			if response.OK || response.Value != nil || response.Failure == nil {
				t.Fatalf("shape %s: want a Failure, got %+v", shape, response)
			}
			f := response.Failure
			t.Logf("DSH08|studio_proven|shape=%s|code=%q|kind=%q|retryable=%q|effectUnknown=%t|message=%q",
				shape, f.Code, f.Kind, f.Retryable, f.EffectUnknown, f.Message)
			if f.Code != "DERIVED_OPERATION_EXECUTION_FAILED" || f.Kind != "business_rejection" ||
				f.Retryable != "not_retryable" || f.EffectUnknown {
				t.Fatalf("shape %s: failure = %+v, want DERIVED_OPERATION_EXECUTION_FAILED/business_rejection/not_retryable/effect known", shape, *f)
			}
			var status string
			if err := reader.QueryRowContext(ctx, `select status from public.orders where order_id = 1`).Scan(&status); err != nil {
				t.Fatalf("independent read after refusal: %v", err)
			}
			if status != "open" {
				t.Fatalf("shape %s: a refused write changed the row: status=%q, want open", shape, status)
			}
		})
	}
	t.Run("a concurrent abort is the declared conflict", func(t *testing.T) {
		for _, statement := range []string{
			`drop trigger if exists dsh08_proof_immediate on public.orders`,
			`drop trigger if exists dsh08_proof_deferred on public.orders`,
			`create or replace function public.dsh08_proof_raise() returns trigger language plpgsql as $fn$ begin raise exception 'aborted' using errcode = '40001'; end $fn$`,
			`create constraint trigger dsh08_proof_deferred after update on public.orders deferrable initially deferred for each row execute function public.dsh08_proof_raise()`,
		} {
			if _, err := writer.ExecContext(ctx, statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		response := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", map[string]any{
			"sales.order.order_id": "1", "sales.order.status": "cancelled", "expected:sales.order.status": "open",
		})
		if !response.OK || response.Value == nil || response.Value.Outcome != "conflict" {
			t.Fatalf("a serialization failure at COMMIT answered %+v (failure %+v), want the declared conflict", response.Value, response.Failure)
		}
		var status string
		if err := reader.QueryRowContext(ctx, `select status from public.orders where order_id = 1`).Scan(&status); err != nil || status != "open" {
			t.Fatalf("the row holds %q (%v), want open", status, err)
		}
	})
	t.Run("collection_known_and_unknown_commit", func(t *testing.T) {
		testProvenCollectionSave(t, dsn)
	})
}
