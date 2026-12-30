package command_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// This is a REAL PostgreSQL round trip for the product command path: a declared
// capability's effect is applied through the generic save mechanism into a real
// database, and the row is read back through a second, independent pool.
//
// The point of the test is the size of the application-side description. The
// capability declares an effect on one Data; the persistence mapping declares
// the table and columns; the candidate key declares the identity. The executor
// reads all three. What the caller writes is the capability and the input values
// — no table name, no column name, no SQL, no key layout.
//
// It is opt-in and needs a dedicated disposable database. Never point it at a
// live database: it creates and drops public.pg_exec_orders.
//
//	CREATE DATABASE tei_command_pg_e2e;
//	TEI_COMMAND_STORE_PG_DSN='postgres://.../tei_command_pg_e2e?sslmode=disable' \
//	  TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e \
//	  go test ./internal/command -run TestPostgresDataExecutorAgainstIsolatedPostgres -v
func TestPostgresDataExecutorAgainstIsolatedPostgres(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_exec_orders without the explicit disposable database confirmation")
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

	if _, err := db.ExecContext(ctx, `drop table if exists public.pg_exec_orders cascade`); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_exec_orders cascade`)
	})
	if _, err := db.ExecContext(ctx, `create table public.pg_exec_orders (
		order_id bigint primary key,
		status varchar(32) not null,
		customer varchar(128)
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	world := pgExecutorWorld()
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the store mappings from the workspace: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, worldSemantics{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the PostgreSQL store: %v", err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}
	open := "open" // the status the updates below read

	t.Run("a declared create is applied to the real database", func(t *testing.T) {
		result, err := executor.Execute(ctx, command.Request{
			Application: "orders",
			Pattern:     "orders.order_record",
			Capability:  "orders.order.create",
			Inputs: map[string]string{
				"orderId":  "100",
				"status":   "open",
				"customer": "C-100",
			},
		})
		if err != nil {
			t.Fatalf("execute the declared create: %v", err)
		}
		if result.Effect == nil || result.Effect.Kind != semantic.DataEffectCreate {
			t.Fatalf("effect=%+v", result.Effect)
		}
		if len(result.Applied) != 1 {
			t.Fatalf("applied=%+v", result.Applied)
		}

		// Independent read through the same pool but a plain SELECT: the executor
		// is not the reader here.
		var status, customer string
		if err := db.QueryRowContext(ctx, `select status, customer from public.pg_exec_orders where order_id = 100`).Scan(&status, &customer); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "open" || customer != "C-100" {
			t.Fatalf("status=%q customer=%q", status, customer)
		}
	})

	t.Run("a declared update changes only the column it names", func(t *testing.T) {
		if _, err := executor.Execute(ctx, command.Request{
			Application: "orders",
			Pattern:     "orders.order_status",
			Capability:  "orders.order.update_status",
			Inputs: map[string]string{
				"orderId": "100",
				"status":  "confirmed",
			},
			ExpectedState: map[string]*string{"status": &open},
		}); err != nil {
			t.Fatalf("execute the declared update: %v", err)
		}
		var status, customer string
		if err := db.QueryRowContext(ctx, `select status, customer from public.pg_exec_orders where order_id = 100`).Scan(&status, &customer); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "confirmed" {
			t.Fatalf("status=%q", status)
		}
		// The customer was not named by the update, so it must keep its value.
		if customer != "C-100" {
			t.Fatalf("customer=%q, an unnamed column was lost", customer)
		}
	})

	t.Run("an update that does not state what it read changes nothing", func(t *testing.T) {
		text := func(value string) *string { return &value }
		for name, expected := range map[string]map[string]*string{
			"nothing":           nil,
			"another attribute": {"customer": text("C-100")},
		} {
			_, err := executor.Execute(ctx, command.Request{
				Application: "orders", Pattern: "orders.order_status", Capability: "orders.order.update_status",
				Inputs:        map[string]string{"orderId": "100", "status": "mine"},
				ExpectedState: expected,
			})
			if err == nil || !strings.Contains(err.Error(), "does not state the value read for orders.order.status") {
				t.Errorf("%s: err=%v", name, err)
			}
			var status string
			if err := db.QueryRowContext(ctx, `select status from public.pg_exec_orders where order_id = 100`).Scan(&status); err != nil || status != "confirmed" {
				t.Errorf("%s: stored status=%q err=%v, want confirmed", name, status, err)
			}
		}
	})

	t.Run("an update that addresses no row is refused", func(t *testing.T) {
		_, err := executor.Execute(ctx, command.Request{
			Application: "orders",
			Pattern:     "orders.order_status",
			Capability:  "orders.order.update_status",
			Inputs: map[string]string{
				"orderId": "404",
				"status":  "confirmed",
			},
			ExpectedState: map[string]*string{"status": &open},
		})
		if err == nil {
			t.Fatal("an update that matched no row was accepted")
		}
		// The caller stated a value it read, so the row must have gone since.
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) || !conflict.Missing {
			t.Fatalf("err=%v, expected the refusal that the row is no longer stored", err)
		}
	})

	t.Run("a create whose key is already stored is refused by the database", func(t *testing.T) {
		_, err := executor.Execute(ctx, command.Request{
			Application: "orders",
			Pattern:     "orders.order_record",
			Capability:  "orders.order.create",
			Inputs: map[string]string{
				"orderId":  "100",
				"status":   "again",
				"customer": "C-100",
			},
		})
		if err == nil {
			t.Fatal("a duplicate key was accepted")
		}
		var reference *saveunit.ReferenceFailure
		if !errorsAs(err, &reference) || reference.Code != saveunit.ReferenceRecordExists {
			t.Fatalf("err=%v, expected the RECORD_EXISTS refusal", err)
		}
		// The refused create must not have changed the stored row.
		var status string
		if err := db.QueryRowContext(ctx, `select status from public.pg_exec_orders where order_id = 100`).Scan(&status); err != nil {
			t.Fatalf("independent read: %v", err)
		}
		if status != "confirmed" {
			t.Fatalf("status=%q, a refused create changed the row", status)
		}
	})

	t.Run("a request without the key value is refused before any statement", func(t *testing.T) {
		_, err := executor.Execute(ctx, command.Request{
			Application: "orders",
			Pattern:     "orders.order_status",
			Capability:  "orders.order.update_status",
			Inputs: map[string]string{
				"status": "confirmed",
			},
		})
		if err == nil {
			t.Fatal("an update without the key was accepted")
		}
	})
}

// pgExecutorWorld is the minimal declaration the executor reads: one Data, its
// candidate key, its persistence mapping, and the capabilities that write it.
// Nothing here names a column in SQL terms; the mapping does, and the mapping is
// the database's own decision.
func pgExecutorWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "orders",
			SemanticUses: []core.CanonicalID{"orders"},
			Patterns: []application.Pattern{{
				ID:         "orders.order_record",
				Kind:       application.PatternCommand,
				Data:       "orders.order",
				Query:      "orders.order_record",
				Capability: "orders.order.create",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.create",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
						{Name: "status", Attribute: "orders.order.status"},
						{Name: "customer", Attribute: "orders.order.customer"},
					},
				}}},
			}, {
				ID:         "orders.order_status",
				Kind:       application.PatternCommand,
				Data:       "orders.order",
				Query:      "orders.order_status",
				Capability: "orders.order.update_status",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.update_status",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
						{Name: "status", Attribute: "orders.order.status"},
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
					{ID: "orders.order.status", Symbol: "status", TypeRef: "std.identifier", Required: true},
					{ID: "orders.order.customer", Symbol: "customer", TypeRef: "std.identifier"},
				},
				CandidateKeys: []semantic.CandidateKey{{
					ID:         "orders.order.business_key",
					Attributes: []core.CanonicalID{"orders.order.order_id"},
				}},
			}},
			Capabilities: []semantic.Capability{{
				ID: "orders.order.create",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "status", Type: "std.identifier"},
					{Name: "customer", Type: "std.identifier"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "orders.order"},
			}, {
				ID: "orders.order.update_status",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "status", Type: "std.identifier"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "orders.order"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "orders_core.order",
			Database:     "orders_core",
			SemanticData: "orders.order",
			Table:        "public.pg_exec_orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "orders.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "orders.order.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "orders.order.customer", Column: "customer", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"orders.order.order_id"},
		}},
	}
}

type worldSemantics struct {
	world ir.World
}

func (w worldSemantics) Semantics() []semantic.Namespace { return w.world.Semantics }

// errorsAs is errors.As, named so the test file does not need the errors import
// twice for one assertion.
func errorsAs(err error, target any) bool { return errors.As(err, target) }
