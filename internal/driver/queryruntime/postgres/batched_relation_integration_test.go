package postgresquery

import (
	"context"
	"database/sql"
	"os"
	"reflect"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
)

// TestBatchedRelationQueryPostgresIntegration reads a Relation Query in pages
// against real PostgreSQL. Batch fetching pages with its own LIMIT/OFFSET, and
// the executor used to keep an EMPTY column list (never the first batch's) and
// to let a declared page size put a second LIMIT on the same statement, so the
// whole fetch mode is only verifiable by reading rows.
func TestBatchedRelationQueryPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("batched relation query PostgreSQL read NOT RUN: TEI_RELATION_QUERY_PG_DSN unset")
	}
	if os.Getenv("TEI_RELATION_QUERY_PG_CONFIRM_ISOLATED") != "tei_relation_query_e2e" {
		t.Fatal("refusing to create relation query fixture without explicit disposable database confirmation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize PostgreSQL driver")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	db.SetMaxOpenConns(1)
	var dbName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil ||
		dbName != "tei_relation_query_e2e" {
		t.Fatalf("refusing to create fixture in unexpected database: %q", dbName)
	}
	if _, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.batch_orders, public.batch_customers;
		CREATE TABLE public.batch_orders (id VARCHAR PRIMARY KEY, customer_id VARCHAR NOT NULL, status VARCHAR NOT NULL);
		CREATE TABLE public.batch_customers (id VARCHAR PRIMARY KEY, name VARCHAR NOT NULL);
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.batch_orders, public.batch_customers"); err != nil {
			t.Errorf("drop fixture: %v", err)
		}
	})
	for i, entry := range [][3]string{{"O1", "C1", "active"}, {"O2", "C1", "active"}, {"O3", "C2", "inactive"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.batch_orders (id, customer_id, status) VALUES ($1, $2, $3)",
			entry[0], entry[1], entry[2]); err != nil {
			t.Fatalf("cannot seed orders %d: %v", i, err)
		}
	}
	for _, entry := range [][2]string{{"C1", "Alice"}, {"C2", "Bob"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.batch_customers (id, name) VALUES ($1, $2)", entry[0], entry[1]); err != nil {
			t.Fatalf("cannot seed customers: %v", err)
		}
	}

	world := ir.World{
		Applications: []application.Application{{
			ID:           "order_entry",
			Databases:    []application.DatabaseRequirement{{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead}},
			SemanticUses: []core.CanonicalID{"sales", "customer"},
		}},
		Semantics: []semantic.Namespace{
			{ID: "sales", Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", TypeRef: "sales.order_id"},
					{ID: "sales.order.customer_id", TypeRef: "customer.customer_id"},
					{ID: "sales.order.status", TypeRef: "std.text"},
				},
				Relations: []semantic.Relation{{
					ID:          "sales.order.customer",
					Target:      "customer.customer",
					Cardinality: semantic.CardinalityOne,
					Keys:        []semantic.RelationKey{{SourceAttribute: "sales.order.customer_id", TargetAttribute: "customer.customer.customer_id"}},
				}},
			}}},
			{ID: "customer", Data: []semantic.Data{{
				ID: "customer.customer",
				Attributes: []semantic.Attribute{
					{ID: "customer.customer.customer_id", TypeRef: "customer.customer_id"},
					{ID: "customer.customer.name", TypeRef: "std.text"},
				},
			}}},
		},
		RelationQueries: []query.RelationQuery{{
			ID:          "order_entry.batched_orders",
			Application: "order_entry",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{{Relation: "sales.order.customer"}},
			FetchMode:   query.RelationFetchModeBatch,
			BatchSize:   2,
			Sorts:       []query.Sort{{Expression: "batch_orders.id asc"}},
			// A declared page must not become a second paging clause: batch
			// fetching owns the LIMIT/OFFSET of each read.
			PageSize: 1,
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("order_entry", "order_entry.batched_orders")
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	mappings := []persistence.Mapping{
		{SemanticData: "sales.order", Table: "batch_orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.order_id", Column: "id"},
			{Attribute: "sales.order.customer_id", Column: "customer_id"},
			{Attribute: "sales.order.status", Column: "status"},
		}},
		{SemanticData: "customer.customer", Table: "batch_customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: "id"},
			{Attribute: "customer.customer.name", Column: "name"},
		}},
	}
	executor := Executor{DB: db, Database: "master_data", Mappings: mappings}
	execution, err := executor.ExecuteRelationQuery(ctx, resolved, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery (batch) error: %v", err)
	}
	if len(execution.Raw.Rows) != 3 {
		t.Fatalf("batched read returned %d rows, want 3", len(execution.Raw.Rows))
	}
	wantColumns := []string{"order_id", "name"}
	if !reflect.DeepEqual(execution.Raw.Columns, wantColumns) {
		t.Fatalf("columns = %v, want the DECLARED result column names %v: the answer is keyed to the declaration, not to the database columns", execution.Raw.Columns, wantColumns)
	}
	if want := [][]any{{"O1", "Alice"}, {"O2", "Alice"}, {"O3", "Bob"}}; !reflect.DeepEqual(execution.Raw.Rows, want) {
		t.Fatalf("rows = %v, want %v", execution.Raw.Rows, want)
	}

	// Use no declared page here: this tests the fetch boundary independently
	// of the separate question of how a declared page combines with batch.
	for _, tc := range []struct {
		name   string
		filter string
		want   [][]any
	}{
		{"empty", "batch_orders.id = 'absent'", [][]any{}},
		{"exact batch", "batch_orders.id <= 'O2'", [][]any{{"O1", "Alice"}, {"O2", "Alice"}}},
		{"short last batch", "batch_orders.id <= 'O3'", [][]any{{"O1", "Alice"}, {"O2", "Alice"}, {"O3", "Bob"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []query.RelationFetchMode{query.RelationFetchModeEager, query.RelationFetchModeBatch} {
				t.Run(string(mode), func(t *testing.T) {
					q := resolved
					q.Query.FetchMode = mode
					q.Query.PageSize = 0
					q.Query.PageOffset = 0
					q.Query.Filters = []query.Filter{{Expression: tc.filter}}
					got, err := executor.ExecuteRelationQuery(ctx, q, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got.Raw.Columns, wantColumns) || !reflect.DeepEqual(got.Raw.Rows, tc.want) {
						t.Fatalf("columns/rows = %v/%v, want %v/%v", got.Raw.Columns, got.Raw.Rows, wantColumns, tc.want)
					}
				})
			}
		})
	}
}
