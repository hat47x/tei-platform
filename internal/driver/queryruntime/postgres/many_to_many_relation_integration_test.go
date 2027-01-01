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
)

// TestManyToManyRelationQueryPostgresIntegration reads a many-to-many relation
// (one joined THROUGH a join table) against real PostgreSQL. The join table
// paths used to compare attribute names and the wrong key, which no synthetic
// string test can tell from SQL a server accepts; reading the rows here is what
// separates the two.
func TestManyToManyRelationQueryPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("many-to-many relation query PostgreSQL read NOT RUN: TEI_RELATION_QUERY_PG_DSN unset")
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
		DROP TABLE IF EXISTS public.order_products, public.products, public.orders;
		CREATE TABLE public.orders (id VARCHAR PRIMARY KEY);
		CREATE TABLE public.products (id VARCHAR PRIMARY KEY, name VARCHAR NOT NULL);
		CREATE TABLE public.order_products (order_id VARCHAR NOT NULL, product_id VARCHAR NOT NULL, PRIMARY KEY (order_id, product_id));
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = db.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.order_products, public.products, public.orders")
	})
	for _, entry := range [][1]string{{"O1"}, {"O2"}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO public.orders (id) VALUES ($1)", entry[0]); err != nil {
			t.Fatalf("cannot seed orders: %v", err)
		}
	}
	for _, entry := range [][2]string{{"P1", "Pen"}, {"P2", "Paper"}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO public.products (id, name) VALUES ($1, $2)", entry[0], entry[1]); err != nil {
			t.Fatalf("cannot seed products: %v", err)
		}
	}
	for _, entry := range [][2]string{{"O1", "P1"}, {"O1", "P2"}, {"O2", "P1"}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO public.order_products (order_id, product_id) VALUES ($1, $2)", entry[0], entry[1]); err != nil {
			t.Fatalf("cannot seed order products: %v", err)
		}
	}

	world := ir.World{
		Applications: []application.Application{{
			ID:           "sales",
			Databases:    []application.DatabaseRequirement{{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead}},
			SemanticUses: []core.CanonicalID{"sales"},
		}},
		Semantics: []semantic.Namespace{{ID: "sales", Data: []semantic.Data{
			{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", TypeRef: "sales.order_id"},
				},
				Relations: []semantic.Relation{{
					ID:          "sales.order.products",
					Target:      "sales.product",
					Cardinality: semantic.CardinalityMany,
					JoinTable:   "sales.order_product",
					Keys: []semantic.RelationKey{
						{SourceAttribute: "sales.order.order_id", TargetAttribute: "sales.order_product.order_id"},
						{SourceAttribute: "sales.product.product_id", TargetAttribute: "sales.order_product.product_id"},
					},
				}},
			},
			{
				ID: "sales.product",
				Attributes: []semantic.Attribute{
					{ID: "sales.product.product_id", TypeRef: "sales.product_id"},
					{ID: "sales.product.name", TypeRef: "std.text"},
				},
			},
			{
				ID: "sales.order_product",
				Attributes: []semantic.Attribute{
					{ID: "sales.order_product.order_id", TypeRef: "sales.order_id"},
					{ID: "sales.order_product.product_id", TypeRef: "sales.product_id"},
				},
			},
		}}},
		RelationQueries: []query.RelationQuery{{
			ID:          "sales.order_products",
			Application: "sales",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{{Relation: "sales.order.products"}},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "product_name", Attribute: "sales.product.name"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("sales", "sales.order_products")
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	if len(resolved.Steps) != 1 || resolved.Steps[0].JoinTable != "sales.order_product" {
		t.Fatalf("the step did not resolve through the join table: %+v", resolved.Steps)
	}

	mappings := []persistence.Mapping{
		{SemanticData: "sales.order", Table: "orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.order_id", Column: "id"},
		}},
		{SemanticData: "sales.product", Table: "products", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.product.product_id", Column: "id"},
			{Attribute: "sales.product.name", Column: "name"},
		}},
		{SemanticData: "sales.order_product", Table: "order_products", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order_product.order_id", Column: "order_id"},
			{Attribute: "sales.order_product.product_id", Column: "product_id"},
		}},
	}
	builder := driver.RelationQuerySQL{Dialect: postgressqlgen.NewDialect(), Resolved: resolved, Mappings: mappings}
	if built, buildErr := builder.BuildSelect(); buildErr != nil {
		t.Fatalf("build SQL: %v", buildErr)
	} else {
		t.Logf("built SQL: %s", built.Statement)
	}
	executor := Executor{DB: db, Database: "master_data", Mappings: mappings}
	execution, err := executor.ExecuteRelationQuery(ctx, resolved, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery error: %v", err)
	}
	if len(execution.Raw.Rows) != 3 {
		t.Fatalf("expected 3 rows (three order-product pairs), got %d", len(execution.Raw.Rows))
	}
	var explicit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders
		JOIN order_products ON orders.id = order_products.order_id
		JOIN products ON order_products.product_id = products.id
	`).Scan(&explicit); err != nil {
		t.Fatalf("explicit SQL count error: %v", err)
	}
	if explicit != len(execution.Raw.Rows) {
		t.Fatalf("explicit SQL count %d does not match the query's %d", explicit, len(execution.Raw.Rows))
	}
}
