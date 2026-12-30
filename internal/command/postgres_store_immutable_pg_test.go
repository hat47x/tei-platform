package command_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// immutableExecutorWorld is one command pattern that updates a column whose
// attribute the meaning declares immutable.
func immutableExecutorWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "orders",
			SemanticUses: []core.CanonicalID{"orders"},
			Patterns: []application.Pattern{{
				ID:         "orders.order_change_code",
				Kind:       application.PatternCommand,
				Data:       "orders.order",
				Query:      "orders.order_change_code",
				Capability: "orders.order.change_code",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.change_code",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
						{Name: "code", Attribute: "orders.order.code"},
					},
				}}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "orders",
			Data: []semantic.Data{{
				ID: "orders.order",
				Attributes: []semantic.Attribute{
					{ID: "orders.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
					{ID: "orders.order.code", Symbol: "code", TypeRef: "std.identifier", Immutable: true},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID: "orders.order.change_code",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "code", Type: "std.identifier"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "orders.order"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "orders.order",
			Database:     "orders_core",
			SemanticData: "orders.order",
			Table:        "public.pg_imm_orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "orders.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "orders.order.code", Column: "code", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"orders.order.order_id"},
		}},
	}
}

// An update that changes an attribute the meaning declares immutable is refused
// on the real-DB route. The reference executor already refuses it; before this
// check the two routes disagreed about the same accepted Application, which the
// parity principle forbids.
//
// The row is seeded directly so the test speaks about the stored state, not
// about a create the executor performed.
func TestThePostgresExecutorRefusesAnImmutableChange(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_imm_orders without the explicit disposable database confirmation")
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
	if _, err := db.ExecContext(ctx, `drop table if exists public.pg_imm_orders cascade`); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_imm_orders cascade`)
	})
	if _, err := db.ExecContext(ctx, `create table public.pg_imm_orders (
		order_id bigint primary key,
		code varchar(32)
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `insert into public.pg_imm_orders (order_id, code) values (1, 'A-1'), (2, null)`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	world := immutableExecutorWorld()
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the store mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, immutableWorldSemantics{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}
	read := "A-1"

	_, err = executor.Execute(ctx, command.Request{
		Application:   "orders",
		Pattern:       "orders.order_change_code",
		Capability:    "orders.order.change_code",
		Inputs:        map[string]string{"orderId": "1", "code": "B-2"},
		ExpectedState: map[string]*string{"code": &read},
	})
	if err == nil {
		t.Fatal("an immutable change was accepted")
	}
	var unchanged *saveunit.UnchangedField
	if !errors.As(err, &unchanged) {
		t.Fatalf("err=%v, expected the immutable-field refusal", err)
	}

	// The refused change must not have reached the table.
	var code string
	if err := db.QueryRowContext(ctx, `select code from public.pg_imm_orders where order_id = 1`).Scan(&code); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if code != "A-1" {
		t.Fatalf("code=%q, the refused change reached the table", code)
	}

	// The same value the table already holds is not a change, so it is allowed.
	if _, err := executor.Execute(ctx, command.Request{
		Application:   "orders",
		Pattern:       "orders.order_change_code",
		Capability:    "orders.order.change_code",
		Inputs:        map[string]string{"orderId": "1", "code": "A-1"},
		ExpectedState: map[string]*string{"code": &read},
	}); err != nil {
		t.Fatalf("re-stating the stored value was refused: %v", err)
	}

	// Another writer sets the empty code first and commits while this update
	// waits for the row, so the check has already passed. The NULL this caller
	// read is what keeps the other value.
	t.Run("the first value of another writer stays", func(t *testing.T) {
		other, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Rollback()
		if _, err := other.ExecContext(ctx, `update public.pg_imm_orders set code = 'theirs' where order_id = 2`); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := executor.Execute(ctx, command.Request{
				Application:   "orders",
				Pattern:       "orders.order_change_code",
				Capability:    "orders.order.change_code",
				Inputs:        map[string]string{"orderId": "2", "code": "mine"},
				ExpectedState: map[string]*string{"code": nil},
			})
			done <- err
		}()
		for waiting, deadline := 0, time.Now().Add(30*time.Second); waiting == 0; time.Sleep(20 * time.Millisecond) {
			select {
			case err := <-done:
				t.Fatalf("the update did not wait for the other writer: %v", err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("no update waited for the row")
			}
			if err := db.QueryRowContext(ctx, `select count(*) from pg_stat_activity where datname = current_database() and wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
		}
		if err := other.Commit(); err != nil {
			t.Fatal(err)
		}
		var conflict *saveunit.ExpectedStateConflict
		if err := <-done; !errors.As(err, &conflict) {
			t.Errorf("err=%v, want ExpectedStateConflict", err)
		}
		if err := db.QueryRowContext(ctx, `select code from public.pg_imm_orders where order_id = 2`).Scan(&code); err != nil || code != "theirs" {
			t.Errorf("code=%q err=%v, want theirs", code, err)
		}
	})
}

// immutableWorldSemantics adapts one World to the store's SemanticWorld port.
type immutableWorldSemantics struct{ world ir.World }

func (w immutableWorldSemantics) Semantics() []semantic.Namespace { return w.world.Semantics }
