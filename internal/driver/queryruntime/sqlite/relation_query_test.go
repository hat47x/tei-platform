package sqlitequery_test

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/driver"
	sqlitequery "tei/internal/driver/queryruntime/sqlite"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
)

// TestRelationQueryOnSQLiteJoinsThroughTheAlias reads a Relation Query on real
// SQLite. The statement is built by the shared Relation Query builder, which
// gives each joined Data its own alias; a column list that names the table
// instead of the alias is a statement SQLite refuses, and no string test can
// tell that apart from SQLite that accepts it. The expected rows come from the
// tables this test wrote, not from the executor's output.
func TestRelationQueryOnSQLiteJoinsThroughTheAlias(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE orders (id TEXT PRIMARY KEY, customer_id TEXT NOT NULL, status TEXT NOT NULL);
		CREATE TABLE customers (id TEXT PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE order_products (order_id TEXT NOT NULL, product_id TEXT NOT NULL);
		CREATE TABLE products (id TEXT PRIMARY KEY, name TEXT NOT NULL);
		INSERT INTO orders (id, customer_id, status) VALUES ('O1','C1','active'), ('O2','C2','inactive');
		INSERT INTO customers (id, name) VALUES ('C1','Alice'), ('C2','Bob');
		INSERT INTO products (id, name) VALUES ('P1','Pen'), ('P2','Paper');
		INSERT INTO order_products (order_id, product_id) VALUES ('O1','P1'), ('O1','P2'), ('O2','P1');
	`); err != nil {
		t.Fatalf("cannot create fixture tables: %v", err)
	}

	orderData := semantic.Data{
		ID: "sales.order",
		Attributes: []semantic.Attribute{
			{ID: "sales.order.order_id", TypeRef: "sales.order_id"},
			{ID: "sales.order.customer_id", TypeRef: "customer.customer_id"},
			{ID: "sales.order.status", TypeRef: "std.text"},
		},
		Relations: []semantic.Relation{
			{
				ID:          "sales.order.customer",
				Target:      "customer.customer",
				Cardinality: semantic.CardinalityOne,
				Keys:        []semantic.RelationKey{{SourceAttribute: "sales.order.customer_id", TargetAttribute: "customer.customer.customer_id"}},
			},
			{
				ID:          "sales.order.products",
				Target:      "sales.product",
				Cardinality: semantic.CardinalityMany,
				JoinTable:   "sales.order_product",
				Keys: []semantic.RelationKey{
					{SourceAttribute: "sales.order.order_id", TargetAttribute: "sales.order_product.order_id"},
					{SourceAttribute: "sales.product.product_id", TargetAttribute: "sales.order_product.product_id"},
				},
			},
		},
	}
	world := ir.World{
		Applications: []application.Application{{
			ID:           "sales",
			Databases:    []application.DatabaseRequirement{{Alias: "master", TargetDatabase: "master_data", Access: database.AccessRead}},
			SemanticUses: []core.CanonicalID{"sales", "customer"},
		}},
		Semantics: []semantic.Namespace{
			{ID: "sales", Data: []semantic.Data{
				orderData,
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
			}},
			{ID: "customer", Data: []semantic.Data{{
				ID: "customer.customer",
				Attributes: []semantic.Attribute{
					{ID: "customer.customer.customer_id", TypeRef: "customer.customer_id"},
					{ID: "customer.customer.name", TypeRef: "std.text"},
				},
			}}},
		},
		RelationQueries: []query.RelationQuery{
			{
				ID:          "sales.order_with_customer",
				Application: "sales",
				Datasource:  "master",
				Root:        "sales.order",
				Relations:   []query.RelationStep{{Relation: "sales.order.customer"}},
				ResultColumns: []query.ResultColumnMapping{
					{Column: "order_id", Attribute: "sales.order.order_id"},
					{Column: "name", Attribute: "customer.customer.name"},
				},
			},
			{
				ID:          "sales.order_products",
				Application: "sales",
				Datasource:  "master",
				Root:        "sales.order",
				Relations:   []query.RelationStep{{Relation: "sales.order.products"}},
				ResultColumns: []query.ResultColumnMapping{
					{Column: "order_id", Attribute: "sales.order.order_id"},
					{Column: "product_name", Attribute: "sales.product.name"},
				},
			},
		},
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
	resolver := driver.NewResolver(world)

	single, err := resolver.ResolveRelationQuery("sales", "sales.order_with_customer")
	if err != nil {
		t.Fatalf("resolve single-step query: %v", err)
	}
	executor := sqlitequery.Executor{DB: db, Database: "master_data", Mappings: mappings}
	result, err := executor.ExecuteRelationQuery(ctx, single, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery (single step) error: %v", err)
	}
	if len(result.Raw.Rows) != 2 {
		t.Fatalf("single-step rows=%d, want 2 (every order keeps its row)", len(result.Raw.Rows))
	}
	// The first row is O1/Alice: the joined Data is read through its alias, so
	// the customer name is the one the key points at.
	if got := result.Raw.Rows[0][1]; got != "Alice" {
		t.Fatalf("first row customer=%v, want Alice (the join condition did not use the key)", got)
	}

	many, err := resolver.ResolveRelationQuery("sales", "sales.order_products")
	if err != nil {
		t.Fatalf("resolve many-to-many query: %v", err)
	}
	manyResult, err := executor.ExecuteRelationQuery(ctx, many, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery (many-to-many) error: %v", err)
	}
	if len(manyResult.Raw.Rows) != 3 {
		t.Fatalf("many-to-many rows=%d, want 3 (the join table's three pairs)", len(manyResult.Raw.Rows))
	}

	var explicit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM orders
		JOIN customers AS rel_0 ON orders.customer_id = rel_0.id
	`).Scan(&explicit); err != nil {
		t.Fatalf("explicit SQL count error: %v", err)
	}
	if explicit != 2 {
		t.Fatalf("explicit SQL count=%d, want 2", explicit)
	}
	_ = sqlitedialect.NewDialect()
}
