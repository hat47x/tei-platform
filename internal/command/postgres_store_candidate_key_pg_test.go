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

// candidateKeyExecutorWorld declares a candidate key over `code`, which is not
// the primary key.
func candidateKeyExecutorWorld() ir.World {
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
					{ID: "orders.order.code", Symbol: "code", TypeRef: "std.identifier", Required: true},
				},
				CandidateKeys: []semantic.CandidateKey{
					// The only candidate key, so it identifies the row (#8563).
					// The table does not enforce it.
					{ID: "orders.order.by_code", Symbol: "by_code", Attributes: []core.CanonicalID{"orders.order.code"}},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID: "orders.order.create",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "code", Type: "std.identifier"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "orders.order"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "orders.order",
			Database:     "orders_core",
			SemanticData: "orders.order",
			Table:        "public.pg_ck_orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "orders.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "orders.order.code", Column: "code", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{"orders.order.order_id"},
			// No unique constraint on code: that is the point. The meaning
			// declares the candidate key; the table must not be relied on to
			// enforce it.
		}},
	}
}

// A create whose candidate-key values already appear on another stored row is
// refused on the real-DB route.
//
// The reference executor refuses it. The declared candidate key is not a
// physical unique constraint — `desired-schema` derives constraints only from
// the persistence Mapping — so the table holds two rows with the same code
// unless the executor reads it before writing. That is what the parity principle
// requires (plan/design/CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md §1).
func TestThePostgresExecutorRefusesADuplicateCandidateKey(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_ck_orders without the explicit disposable database confirmation")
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
	if _, err := db.ExecContext(ctx, `drop table if exists public.pg_ck_orders cascade`); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_ck_orders cascade`)
	})
	// No unique constraint on code: that is the point. The meaning declares the
	// candidate key; the table must not be relied on to enforce it.
	if _, err := db.ExecContext(ctx, `create table public.pg_ck_orders (
		order_id bigint primary key,
		code varchar(32) not null
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	world := candidateKeyExecutorWorld()
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the store mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, candidateKeyWorldSemantics{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}

	first := command.Request{
		Application: "orders",
		Pattern:     "orders.order_create",
		Capability:  "orders.order.create",
		Inputs:      map[string]string{"orderId": "1", "code": "A-1"},
	}
	if _, err := executor.Execute(ctx, first); err != nil {
		t.Fatalf("the first create was refused: %v", err)
	}

	// A different row with the same candidate-key value is refused.
	duplicate := command.Request{
		Application: "orders",
		Pattern:     "orders.order_create",
		Capability:  "orders.order.create",
		Inputs:      map[string]string{"orderId": "2", "code": "A-1"},
	}
	_, err = executor.Execute(ctx, duplicate)
	if err == nil {
		t.Fatal("a duplicate candidate key was accepted")
	}
	var saveErr *saveunit.SaveError
	if !errors.As(err, &saveErr) {
		t.Fatalf("err=%v", err)
	}
	var refusal *saveunit.ReferenceFailure
	if !errors.As(err, &refusal) || refusal.Code != saveunit.ReferenceCandidateKeyDuplicated {
		t.Fatalf("err=%v, expected the candidate-key refusal", err)
	}

	// Independent read: the refused create must not have reached the table.
	var count int
	if err := db.QueryRowContext(ctx, `select count(*) from public.pg_ck_orders where order_id = 2`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if count != 0 {
		t.Fatalf("rows=%d, the refused create reached the table", count)
	}

	// A distinct candidate-key value is accepted.
	distinct := command.Request{
		Application: "orders",
		Pattern:     "orders.order_create",
		Capability:  "orders.order.create",
		Inputs:      map[string]string{"orderId": "3", "code": "B-2"},
	}
	if _, err := executor.Execute(ctx, distinct); err != nil {
		t.Fatalf("a distinct candidate key was refused: %v", err)
	}

	// The key is carried as attribute and value, so delimiters in the value are
	// only value text: the same row is written and read back.
	delimited := distinct
	delimited.Inputs = map[string]string{"orderId": "4", "code": `C/3=code="x"`}
	if _, err := executor.Execute(ctx, delimited); err != nil {
		t.Fatalf("a key value holding delimiters was refused: %v", err)
	}
	var stored string
	if err := db.QueryRowContext(ctx, `select code from public.pg_ck_orders where order_id = 4`).Scan(&stored); err != nil || stored != `C/3=code="x"` {
		t.Fatalf("stored code=%q err=%v", stored, err)
	}
}

// candidateKeyWorldSemantics adapts one World to the store's SemanticWorld port.
type candidateKeyWorldSemantics struct{ world ir.World }

func (w candidateKeyWorldSemantics) Semantics() []semantic.Namespace { return w.world.Semantics }
