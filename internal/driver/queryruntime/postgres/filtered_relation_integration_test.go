package postgresquery

import (
	"context"
	"database/sql"
	"os"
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

// TestFilteredSortedPagedRelationQueryPostgresIntegration reads a Relation
// Query with a filter, an explicit sort and paging against real PostgreSQL.
// The statement is assembled from three separate declarations (WHERE, ORDER BY,
// LIMIT/OFFSET), so only a server can tell whether they compose: a filter that
// lands in the wrong clause, or a sort that is written before the WHERE, is a
// statement the parser rejects or a result that silently differs from the
// caller's explicit SQL.
func TestFilteredSortedPagedRelationQueryPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("filtered relation query PostgreSQL read NOT RUN: TEI_RELATION_QUERY_PG_DSN unset")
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
	defer db.Close()
	db.SetMaxOpenConns(1)
	var dbName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil ||
		dbName != "tei_relation_query_e2e" {
		t.Fatalf("refusing to create fixture in unexpected database: %q", dbName)
	}
	if _, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.filter_orders, public.filter_customers;
		CREATE TABLE public.filter_orders (id VARCHAR PRIMARY KEY, customer_id VARCHAR NOT NULL, status VARCHAR NOT NULL);
		CREATE TABLE public.filter_customers (id VARCHAR PRIMARY KEY, name VARCHAR NOT NULL);
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.filter_orders, public.filter_customers")
	})
	for _, entry := range [][3]string{
		{"O1", "C1", "active"}, {"O2", "C1", "active"}, {"O3", "C2", "inactive"},
		{"O4", "C2", "active"}, {"O5", "C1", "active"},
	} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.filter_orders (id, customer_id, status) VALUES ($1, $2, $3)",
			entry[0], entry[1], entry[2]); err != nil {
			t.Fatalf("cannot seed orders: %v", err)
		}
	}
	for _, entry := range [][2]string{{"C1", "Alice"}, {"C2", "Bob"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.filter_customers (id, name) VALUES ($1, $2)", entry[0], entry[1]); err != nil {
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
			ID:          "order_entry.filtered_orders",
			Application: "order_entry",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{{Relation: "sales.order.customer"}},
			Filters:     []query.Filter{{Expression: "filter_orders.status = 'active'"}},
			Sorts:       []query.Sort{{Expression: "filter_orders.id desc"}},
			PageSize:    2,
			PageOffset:  1,
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("order_entry", "order_entry.filtered_orders")
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	mappings := []persistence.Mapping{
		{SemanticData: "sales.order", Table: "filter_orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.order_id", Column: "id"},
			{Attribute: "sales.order.customer_id", Column: "customer_id"},
			{Attribute: "sales.order.status", Column: "status"},
		}},
		{SemanticData: "customer.customer", Table: "filter_customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: "id"},
			{Attribute: "customer.customer.name", Column: "name"},
		}},
	}
	executor := Executor{DB: db, Database: "master_data", Mappings: mappings}
	execution, err := executor.ExecuteRelationQuery(ctx, resolved, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery error: %v", err)
	}
	if len(execution.Raw.Rows) != 2 {
		t.Fatalf("expected 2 rows for page size 2, got %d", len(execution.Raw.Rows))
	}

	// The same statement written explicitly: four active orders, newest first,
	// offset one, two rows.
	rows, err := db.QueryContext(ctx, `
		SELECT filter_orders.id, rel_0.name
		FROM filter_orders
		LEFT JOIN filter_customers AS rel_0 ON filter_orders.customer_id = rel_0.id
		WHERE filter_orders.status = 'active'
		ORDER BY filter_orders.id DESC
		LIMIT 2 OFFSET 1
	`)
	if err != nil {
		t.Fatalf("explicit query error: %v", err)
	}
	defer rows.Close()
	var expected []string
	for rows.Next() {
		var id, name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			t.Fatalf("scan explicit row: %v", err)
		}
		expected = append(expected, id.String)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("explicit rows: %v", err)
	}

	got := make([]string, 0, len(execution.Raw.Rows))
	for _, row := range execution.Raw.Rows {
		if len(row) != 2 {
			t.Fatalf("row has %d columns, want 2", len(row))
		}
		value, ok := row[0].(string)
		if !ok {
			t.Fatalf("order id is not a string: %v", row[0])
		}
		got = append(got, value)
	}
	if len(got) != len(expected) {
		t.Fatalf("query rows %v, explicit rows %v", got, expected)
	}
	for i := range expected {
		if got[i] != expected[i] {
			t.Fatalf("row %d: query %q, explicit %q (all: %v vs %v)", i, got[i], expected[i], got, expected)
		}
	}
}
