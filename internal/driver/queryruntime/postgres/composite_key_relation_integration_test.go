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
	defer db.Close()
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
			('T2', 'O2', 'C1');
		INSERT INTO public.composite_customers (tenant_id, customer_id, name) VALUES
			('T1', 'C1', 'Alice-in-T1'),
			('T2', 'C1', 'Bob-in-T2');
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.composite_orders, public.composite_customers")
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
	if len(execution.Raw.Rows) != 2 {
		t.Fatalf("rows=%d, want the 2 orders", len(execution.Raw.Rows))
	}
	// Both orders point at customer C1, which exists in BOTH tenants with
	// different names. A one-condition join would read the same name for both;
	// the composite join reads the tenant's own customer.
	names := map[string]string{}
	for _, row := range execution.Raw.Rows {
		tenant, ok := row[0].(string)
		if !ok {
			t.Fatalf("tenant is not a string: %v", row[0])
		}
		name, ok := row[2].(string)
		if !ok {
			t.Fatalf("name is not a string: %v", row[2])
		}
		names[tenant] = name
	}
	if names["T1"] != "Alice-in-T1" {
		t.Fatalf("T1 customer=%q, want Alice-in-T1 (the tenant key did not take part in the join)", names["T1"])
	}
	if names["T2"] != "Bob-in-T2" {
		t.Fatalf("T2 customer=%q, want Bob-in-T2", names["T2"])
	}
}
