package command_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"tei/internal/command"
	"tei/internal/saveunit"
)

// Temporary observation for #9324, not for main.
func TestZZProbe9324SingleTrailingBlankDomain(t *testing.T) {
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Fatal("TEI_COMMAND_STORE_PG_DSN unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, column := range []string{"char(7)", "varchar(7)"} {
		for _, declared := range []string{"AB ", "AB"} {
			if _, err := db.ExecContext(ctx, `drop table if exists public.pg_dom_orders; create table public.pg_dom_orders (order_id bigint primary key, status `+column+` not null)`); err != nil {
				t.Fatal(err)
			}
			world := valueDomainExecutorWorld()
			world.Semantics[0].Types[0].Values = []string{declared}
			mappings, err := command.PostgresMappingsFromWorld(world)
			if err != nil {
				t.Fatal(err)
			}
			store, err := saveunit.NewPostgresStore(db, valueDomainWorldSemantics{world: world}, mappings)
			if err != nil {
				t.Fatal(err)
			}
			executor := command.PostgresDataExecutor{World: world, Store: store}
			create := func(id, value string) error {
				_, err := executor.Execute(ctx, command.Request{Application: "orders", Pattern: "orders.order_create", Capability: "orders.order.create", Inputs: map[string]string{"orderId": id, "status": value}})
				return err
			}
			first := create("1", "AB ")
			var stored string
			_ = db.QueryRowContext(ctx, `select coalesce(max('[' || status::text || ']' || octet_length(status)), '(no row)') from public.pg_dom_orders where order_id = 1`).Scan(&stored)
			// Submitting what a read returns (the trailing blank removed).
			again := create("2", "AB")
			t.Logf("OBS column=%s domain=[%s] create[AB ] err=%v stored=%s create[AB] err=%v", column, declared, first, stored, again)
		}
	}
}
