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
	postgressqlgen "tei/internal/database/sqlgen/postgres"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// TestTwoStepRelationQueryPostgresIntegration reads a two-hop relation in one
// statement against real PostgreSQL. The single-hop fixture cannot tell whether
// the SECOND join is reachable: each joined Data is given an alias, so a
// builder that names the table itself produces SQL the server rejects. Reading
// two hops also checks that the columns of the first target are read through
// the alias of the first step rather than the root table.
func TestTwoStepRelationQueryPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("two-step relation query PostgreSQL read NOT RUN: TEI_RELATION_QUERY_PG_DSN unset")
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
		DROP TABLE IF EXISTS public.regions, public.customers, public.orders;
		CREATE TABLE public.orders (
			id VARCHAR PRIMARY KEY,
			customer_id VARCHAR NOT NULL,
			status VARCHAR NOT NULL
		);
		CREATE TABLE public.customers (
			id VARCHAR PRIMARY KEY,
			name VARCHAR NOT NULL,
			region_id VARCHAR NOT NULL
		);
		CREATE TABLE public.regions (
			id VARCHAR PRIMARY KEY,
			label VARCHAR NOT NULL
		);
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.regions, public.customers, public.orders")
	})
	for _, entry := range [][3]string{{"O1", "C1", "active"}, {"O2", "C1", "active"}, {"O3", "C2", "inactive"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.orders (id, customer_id, status) VALUES ($1, $2, $3)", entry[0], entry[1], entry[2]); err != nil {
			t.Fatalf("cannot seed orders: %v", err)
		}
	}
	for _, entry := range [][3]string{{"C1", "Alice", "R1"}, {"C2", "Bob", "R2"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.customers (id, name, region_id) VALUES ($1, $2, $3)", entry[0], entry[1], entry[2]); err != nil {
			t.Fatalf("cannot seed customers: %v", err)
		}
	}
	for _, entry := range [][2]string{{"R1", "North"}, {"R2", "South"}} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO public.regions (id, label) VALUES ($1, $2)", entry[0], entry[1]); err != nil {
			t.Fatalf("cannot seed regions: %v", err)
		}
	}

	world := ir.World{
		Applications: []application.Application{{
			ID:           "order_entry",
			Databases:    []application.DatabaseRequirement{{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead}},
			SemanticUses: []core.CanonicalID{"sales", "customer", "region"},
		}},
		Semantics: []semantic.Namespace{
			{ID: "sales", Data: []semantic.Data{
				{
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
				},
			}},
			{ID: "customer", Data: []semantic.Data{
				{
					ID: "customer.customer",
					Attributes: []semantic.Attribute{
						{ID: "customer.customer.customer_id", TypeRef: "customer.customer_id"},
						{ID: "customer.customer.name", TypeRef: "std.text"},
						{ID: "customer.customer.region_id", TypeRef: "region.region_id"},
					},
					Relations: []semantic.Relation{{
						ID:          "customer.customer.region",
						Target:      "region.region",
						Cardinality: semantic.CardinalityOne,
						Keys:        []semantic.RelationKey{{SourceAttribute: "customer.customer.region_id", TargetAttribute: "region.region.region_id"}},
					}},
				},
			}},
			{ID: "region", Data: []semantic.Data{
				{
					ID: "region.region",
					Attributes: []semantic.Attribute{
						{ID: "region.region.region_id", TypeRef: "region.region_id"},
						{ID: "region.region.label", TypeRef: "std.text"},
					},
				},
			}},
		},
		RelationQueries: []query.RelationQuery{{
			ID:          "order_entry.order_with_region",
			Application: "order_entry",
			Datasource:  "master",
			Root:        "sales.order",
			Relations: []query.RelationStep{
				{Relation: "sales.order.customer"},
				{Relation: "customer.customer.region"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
				{Column: "label", Attribute: "region.region.label"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("order_entry", "order_entry.order_with_region")
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}

	mappings := []persistence.Mapping{
		{SemanticData: "sales.order", Table: "orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.order_id", Column: "id"},
			{Attribute: "sales.order.customer_id", Column: "customer_id"},
			{Attribute: "sales.order.status", Column: "status"},
		}},
		{SemanticData: "customer.customer", Table: "customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: "id"},
			{Attribute: "customer.customer.name", Column: "name"},
			{Attribute: "customer.customer.region_id", Column: "region_id"},
		}},
		{SemanticData: "region.region", Table: "regions", Columns: []persistence.ColumnMapping{
			{Attribute: "region.region.region_id", Column: "id"},
			{Attribute: "region.region.label", Column: "label"},
		}},
	}
	executor := Executor{DB: db, Database: "master_data", Mappings: mappings}
	execution, err := executor.ExecuteRelationQuery(ctx, resolved, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery error: %v", err)
	}
	if len(execution.Raw.Rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(execution.Raw.Rows))
	}
	var explicit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders
		JOIN customers ON orders.customer_id = customers.id
		JOIN regions ON customers.region_id = regions.id
	`).Scan(&explicit); err != nil {
		t.Fatalf("explicit SQL count error: %v", err)
	}
	if explicit != len(execution.Raw.Rows) {
		t.Fatalf("explicit SQL count %d does not match the query's %d", explicit, len(execution.Raw.Rows))
	}
	_ = postgressqlgen.NewDialect()
	_ = workspace.Result{}
}
