package command_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// valueDomainExecutorWorld is one create whose input attribute has a closed
// value domain: status may only be "open" or "closed".
func valueDomainExecutorWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "orders",
			SemanticUses: []core.CanonicalID{"orders"},
			Patterns: []application.Pattern{{
				ID:         "orders.order_create",
				Kind:       application.PatternCommand,
				Data:       "orders.order",
				Query:      "orders.order_create",
				Capability: "orders.order.create",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.create",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
						{Name: "status", Attribute: "orders.order.status"},
					},
				}}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "orders",
			Types: []semantic.Type{{
				ID:     "orders.status",
				Kind:   semantic.TypeAlias,
				Values: []string{"open", "closed"},
			}},
			Data: []semantic.Data{{
				ID: "orders.order",
				Attributes: []semantic.Attribute{
					{ID: "orders.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
					{ID: "orders.order.status", Symbol: "status", TypeRef: "orders.status", Required: true},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID: "orders.order.create",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "status", Type: "orders.status"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "orders.order"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "orders.order",
			Database:     "orders_core",
			SemanticData: "orders.order",
			Table:        "public.pg_dom_orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "orders.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "orders.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{"orders.order.order_id"},
		}},
	}
}

// A value outside the closed domain its attribute's type declares is refused on
// the real-DB route too.
//
// The reference executor already refuses it. Before this check the two routes
// disagreed about the same accepted Application: the in-memory route refused
// "unknown" and the PostgreSQL route stored it, which the parity principle
// forbids.
func TestThePostgresExecutorRefusesAnOutOfDomainValue(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_dom_orders without the explicit disposable database confirmation")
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
	if _, err := db.ExecContext(ctx, `drop table if exists public.pg_dom_orders cascade`); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_dom_orders cascade`)
	})
	if _, err := db.ExecContext(ctx, `create table public.pg_dom_orders (
		order_id bigint primary key,
		status varchar(32) not null
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	world := valueDomainExecutorWorld()
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the store mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, valueDomainWorldSemantics{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}

	// An in-domain value is applied.
	if _, err := executor.Execute(ctx, command.Request{
		Application: "orders",
		Pattern:     "orders.order_create",
		Capability:  "orders.order.create",
		Inputs:      map[string]string{"orderId": "1", "status": "open"},
	}); err != nil {
		t.Fatalf("in-domain value was refused: %v", err)
	}

	// An out-of-domain value is refused, and nothing is stored.
	_, err = executor.Execute(ctx, command.Request{
		Application: "orders",
		Pattern:     "orders.order_create",
		Capability:  "orders.order.create",
		Inputs:      map[string]string{"orderId": "2", "status": "unknown"},
	})
	if err == nil {
		t.Fatal("an out-of-domain value was accepted")
	}
	var refusal *command.ReferenceFailure
	if !errors.As(err, &refusal) || refusal.Code != command.ReferenceValueRejected {
		t.Fatalf("err=%v, expected the value-domain refusal", err)
	}

	// Independent read: the refused create must not have reached the table.
	var count int
	if err := db.QueryRowContext(ctx, `select count(*) from public.pg_dom_orders where order_id = 2`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if count != 0 {
		t.Fatalf("rows=%d, the refused create reached the table", count)
	}
}

// valueDomainWorldSemantics adapts one World to the store's SemanticWorld port.
type valueDomainWorldSemantics struct{ world ir.World }

func (w valueDomainWorldSemantics) Semantics() []semantic.Namespace { return w.world.Semantics }
