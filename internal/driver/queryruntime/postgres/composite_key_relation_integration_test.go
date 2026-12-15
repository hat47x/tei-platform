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

// TestCompositeKeyRelationQueryPostgresIntegration reads a relation whose keys
// are COMPOSITE (tenant + id) against real PostgreSQL. One key alone would join
// a customer of another tenant, so the answer this test reads is the only thing
// that can tell a two-condition join from a one-condition join: both rows
// exist, and only the row with the same tenant is the customer of the order.
func TestCompositeKeyRelationQueryPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("composite-key relation query PostgreSQL read NOT RUN: TEI_RELATION_QUERY_PG_DSN unset")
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
			t.Errorf("close fixture database: %v", err)
		}
	})
	db.SetMaxOpenConns(1)
	var dbName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil ||
		dbName != "tei_relation_query_e2e" {
		t.Fatalf("refusing to create fixture in unexpected database: %q", dbName)
	}
	if _, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.composite_orders, public.composite_customers;
		CREATE TABLE public.composite_orders (
			tenant_id text NOT NULL,
			order_id text NOT NULL,
			customer_id text NOT NULL,
			PRIMARY KEY (tenant_id, order_id)
		);
		CREATE TABLE public.composite_customers (
			tenant_id text NOT NULL,
			customer_id text NOT NULL,
			name text NOT NULL,
			PRIMARY KEY (tenant_id, customer_id)
		);
		INSERT INTO public.composite_orders (tenant_id, order_id, customer_id) VALUES
			('T1', 'O1', 'C1'),
			('T2', 'O1', 'C1');
		INSERT INTO public.composite_customers (tenant_id, customer_id, name) VALUES
			('T1', 'C1', 'Alice-in-T1'),
			('T2', 'C1', 'Bob-in-T2'),
			('T1', 'C2', 'Other-in-T1'),
			('T2', 'C2', 'Other-in-T2');
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.composite_orders, public.composite_customers"); err != nil {
			t.Errorf("drop fixture tables: %v", err)
		}
	})

	world := ir.World{
		Applications: []application.Application{{
			ID:           "tenant_entry",
			Databases:    []application.DatabaseRequirement{{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead}},
			SemanticUses: []core.CanonicalID{"sales", "customer"},
		}},
		Semantics: []semantic.Namespace{
			{ID: "sales", Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.tenant_id", TypeRef: "std.identifier"},
					{ID: "sales.order.order_id", TypeRef: "sales.order_id"},
					{ID: "sales.order.customer_id", TypeRef: "customer.customer_id"},
				},
				Relations: []semantic.Relation{{
					ID:          "sales.order.customer",
					Target:      "customer.customer",
					Cardinality: semantic.CardinalityOne,
					Keys: []semantic.RelationKey{
						{SourceAttribute: "sales.order.tenant_id", TargetAttribute: "customer.customer.tenant_id"},
						{SourceAttribute: "sales.order.customer_id", TargetAttribute: "customer.customer.customer_id"},
					},
				}},
			}}},
			{ID: "customer", Data: []semantic.Data{{
				ID: "customer.customer",
				Attributes: []semantic.Attribute{
					{ID: "customer.customer.tenant_id", TypeRef: "std.identifier"},
					{ID: "customer.customer.customer_id", TypeRef: "customer.customer_id"},
					{ID: "customer.customer.name", TypeRef: "std.text"},
				},
			}}},
		},
		RelationQueries: []query.RelationQuery{{
			ID:          "tenant_entry.order_with_customer",
			Application: "tenant_entry",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{{Relation: "sales.order.customer"}},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "tenant_id", Attribute: "sales.order.tenant_id"},
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("tenant_entry", "tenant_entry.order_with_customer")
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	if len(resolved.Steps) != 1 || len(resolved.Steps[0].Relation.Keys) != 2 {
		t.Fatalf("the resolved step does not carry both keys: %+v", resolved.Steps)
	}
	mappings := []persistence.Mapping{
		{SemanticData: "sales.order", Table: "composite_orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.tenant_id", Column: "tenant_id"},
			{Attribute: "sales.order.order_id", Column: "order_id"},
			{Attribute: "sales.order.customer_id", Column: "customer_id"},
		}},
		{SemanticData: "customer.customer", Table: "composite_customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.tenant_id", Column: "tenant_id"},
			{Attribute: "customer.customer.customer_id", Column: "customer_id"},
			{Attribute: "customer.customer.name", Column: "name"},
		}},
	}
	executor := Executor{DB: db, Database: "master_data", Mappings: mappings}
	execution, err := executor.ExecuteRelationQuery(ctx, resolved, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery error: %v", err)
	}
	if len(execution.Raw.Columns) != 3 || execution.Raw.Columns[0] != "tenant_id" ||
		execution.Raw.Columns[1] != "order_id" || execution.Raw.Columns[2] != "name" {
		t.Fatalf("columns=%v, want tenant_id/order_id/name", execution.Raw.Columns)
	}
	if len(execution.Raw.Rows) != 2 {
		t.Fatalf("rows=%d, want the 2 orders", len(execution.Raw.Rows))
	}

	// The same order ID exists in both tenants. Each tenant also has another
	// customer, so dropping either JOIN key independently changes the result.
	want := map[[2]string]string{
		{"T1", "O1"}: "Alice-in-T1",
		{"T2", "O1"}: "Bob-in-T2",
	}
	for _, row := range execution.Raw.Rows {
		if len(row) != 3 {
			t.Fatalf("row width=%d, want 3", len(row))
		}
		tenant, tenantOK := row[0].(string)
		order, orderOK := row[1].(string)
		name, nameOK := row[2].(string)
		if !tenantOK || !orderOK || !nameOK {
			t.Fatalf("unexpected row values: %v", row)
		}
		key := [2]string{tenant, order}
		expected, ok := want[key]
		if !ok || name != expected {
			t.Fatalf("unexpected or duplicate row: %v", row)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf("missing rows: %v", want)
	}
}
