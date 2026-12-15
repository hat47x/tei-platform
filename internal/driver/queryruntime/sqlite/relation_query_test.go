package sqlitequery_test

import (
	"context"
	"database/sql"
	"reflect"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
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
		INSERT INTO orders (id, customer_id, status) VALUES ('O1','C1','active'), ('O2','C2','inactive'), ('O3','missing','active');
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
	// No ORDER BY is declared: compare a multiset, not the first row. The
	// unmatched order must survive the default LEFT JOIN with a NULL name.
	assertSQLiteRelationRows(t, result, []string{"order_id", "name"}, map[[2]any]int{
		{"O1", "Alice"}: 1,
		{"O2", "Bob"}:   1,
		{"O3", nil}:     1,
	})

	many, err := resolver.ResolveRelationQuery("sales", "sales.order_products")
	if err != nil {
		t.Fatalf("resolve many-to-many query: %v", err)
	}
	manyResult, err := executor.ExecuteRelationQuery(ctx, many, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("ExecuteRelationQuery (many-to-many) error: %v", err)
	}
	assertSQLiteRelationRows(t, manyResult, []string{"order_id", "product_name"}, map[[2]any]int{
		{"O1", "Pen"}:   1,
		{"O1", "Paper"}: 1,
		{"O2", "Pen"}:   1,
		{"O3", nil}:     1,
	})

	// Batch is an internal fetch boundary, not an ordering guarantee. Use
	// explicit ordering and no declared page to isolate column preservation.
	for _, tc := range []struct {
		name   string
		filter string
		want   [][]any
	}{
		{"empty", "orders.id = 'absent'", [][]any{}},
		{"exact batch", "orders.id <= 'O2'", [][]any{{"O1", "Alice"}, {"O2", "Bob"}}},
		{"short last batch", "orders.id <= 'O3'", [][]any{{"O1", "Alice"}, {"O2", "Bob"}, {"O3", nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []query.RelationFetchMode{query.RelationFetchModeEager, query.RelationFetchModeBatch} {
				t.Run(string(mode), func(t *testing.T) {
					q := single
					q.Query.FetchMode = mode
					q.Query.BatchSize = 2
					q.Query.Filters = []query.Filter{{Expression: tc.filter}}
					q.Query.Sorts = []query.Sort{{Expression: "orders.id asc"}}
					got, err := executor.ExecuteRelationQuery(ctx, q, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got.Raw.Columns, []string{"order_id", "name"}) || !reflect.DeepEqual(got.Raw.Rows, tc.want) {
						t.Fatalf("columns/rows = %v/%v, want the DECLARED result column names [order_id name]/%v", got.Raw.Columns, got.Raw.Rows, tc.want)
					}
				})
			}
		})
	}

	t.Run("many to many duplicate projection across batches", func(t *testing.T) {
		// P1 and P3 are distinct products with the same projected name.
		// Keep both relation rows when their identical projections straddle
		// the boundary between the first and second batch.
		if _, err := db.ExecContext(ctx, `
			INSERT INTO products (id, name) VALUES ('P3','Pen');
			INSERT INTO order_products (order_id, product_id) VALUES ('O1','P3');
		`); err != nil {
			t.Fatal(err)
		}
		want := [][]any{{"O1", "Paper"}, {"O1", "Pen"}, {"O1", "Pen"}, {"O2", "Pen"}, {"O3", nil}}
		for _, mode := range []query.RelationFetchMode{query.RelationFetchModeEager, query.RelationFetchModeBatch} {
			t.Run(string(mode), func(t *testing.T) {
				q := many
				q.Query.FetchMode = mode
				q.Query.BatchSize = 2
				q.Query.Sorts = []query.Sort{
					{Expression: "orders.id asc"},
					{Expression: "rel_0_target.name asc"},
					{Expression: "rel_0_target.id asc"},
				}
				got, err := executor.ExecuteRelationQuery(ctx, q, application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got.Raw.Columns, []string{"order_id", "product_name"}) || !reflect.DeepEqual(got.Raw.Rows, want) {
					t.Fatalf("columns/rows = %v/%v, want the DECLARED result column names [order_id product_name]/%v", got.Raw.Columns, got.Raw.Rows, want)
				}
			})
		}
	})

}

// Both queries select the mapped physical columns id and name. Preserve
// multiplicity, NULL, and every projected value without imposing row order.
func assertSQLiteRelationRows(t *testing.T, result driver.RelationQueryResult, wantColumns []string, want map[[2]any]int) {
	t.Helper()
	if !reflect.DeepEqual(result.Raw.Columns, wantColumns) {
		t.Fatalf("columns=%v, want the DECLARED result column names %v: the answer is keyed to the declaration, not to the database columns", result.Raw.Columns, wantColumns)
	}
	got := make(map[[2]any]int)
	for _, row := range result.Raw.Rows {
		if len(row) != 2 {
			t.Fatalf("row width=%d, want 2", len(row))
		}
		id, ok := row[0].(string)
		if !ok {
			t.Fatalf("order id is not a string: %v", row[0])
		}
		if row[1] != nil {
			if _, ok := row[1].(string); !ok {
				t.Fatalf("joined name is not a string or NULL: %v", row[1])
			}
		}
		got[[2]any{id, row[1]}]++
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows=%v, want %v", got, want)
	}
}
