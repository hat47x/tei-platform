package driver_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlitequery "tei/internal/driver/queryruntime/sqlite"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
)

// TestTheSameRelationQueryAnswersTheSameOnTwoProviders is the cross-provider
// agreement check for a Relation Query: one declared query — a join, a
// filter, an ORDER BY and a page — is read on real SQLite and on real
// PostgreSQL over the SAME logical rows, and the answers are compared after
// the semantic mapping.
//
// The comparison is deliberately limited to what this test actually observes.
// The columns are TEXT and INTEGER, which both providers hand back as a Go
// string and int64, so the values are comparable without a normalisation step
// that could hide a disagreement. Decimal and date columns are NOT compared
// here: their Go types differ per provider (and per driver), and claiming
// agreement for them without measuring it would be a claim this test cannot
// support. That limit is named in the test output, not hidden.
//
// PostgreSQL is opt-in by DSN (the same disposable database and confirmation
// the other Relation Query real-DB tests use), so a missing database is a
// SKIP, never a pass. SQLite is in-memory, so the hermetic half always runs.
func TestTheSameRelationQueryAnswersTheSameOnTwoProviders(t *testing.T) {
	ctx := context.Background()

	_, resolved := relationQueryAgreementFixture(t)

	// The same logical rows, written once into each provider.
	rows := [][3]string{
		{"O1", "C1", "active"},
		{"O2", "C1", "active"},
		{"O3", "C2", "inactive"},
		{"O4", "C2", "active"},
		{"O5", "C1", "active"},
	}
	customers := [][2]string{{"C1", "Alice"}, {"C2", "Bob"}}

	// --- SQLite: in-memory, hermetic -------------------------------------
	sqliteDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqliteDB.SetMaxOpenConns(1)
	defer sqliteDB.Close()
	if _, err := sqliteDB.ExecContext(ctx, `
		CREATE TABLE xprov_orders (id TEXT PRIMARY KEY, customer_id TEXT NOT NULL, status TEXT NOT NULL);
		CREATE TABLE xprov_customers (id TEXT PRIMARY KEY, name TEXT NOT NULL);
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}
	for _, row := range rows {
		if _, err := sqliteDB.ExecContext(ctx,
			`INSERT INTO xprov_orders (id, customer_id, status) VALUES (?, ?, ?)`, row[0], row[1], row[2]); err != nil {
			t.Fatalf("seed SQLite orders: %v", err)
		}
	}
	for _, customer := range customers {
		if _, err := sqliteDB.ExecContext(ctx,
			`INSERT INTO xprov_customers (id, name) VALUES (?, ?)`, customer[0], customer[1]); err != nil {
			t.Fatalf("seed SQLite customers: %v", err)
		}
	}
	sqliteExecutor := sqlitequery.Executor{DB: sqliteDB, Database: "master_data", Mappings: relationQueryAgreementMappings()}
	sqliteResult, err := sqliteExecutor.ExecuteRelationQuery(ctx, resolved,
		application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("SQLite relation query: %v", err)
	}
	sqliteRows := mappedRows(t, "SQLite", resolved, sqliteResult.Raw)

	// --- PostgreSQL: opt-in by DSN ---------------------------------------
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("cross-provider agreement NOT RUN for PostgreSQL: TEI_RELATION_QUERY_PG_DSN unset (only the SQLite half was read)")
	}
	if os.Getenv("TEI_RELATION_QUERY_PG_CONFIRM_ISOLATED") != "tei_relation_query_e2e" {
		t.Fatal("refusing to create the agreement fixture without the explicit disposable database confirmation")
	}
	pgDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	pgDB.SetMaxOpenConns(1)
	defer pgDB.Close()
	var dbName string
	if err := pgDB.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil || dbName != "tei_relation_query_e2e" {
		t.Fatalf("refusing to create the fixture in %q: err=%v", dbName, err)
	}
	if _, err := pgDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.xprov_orders, public.xprov_customers;
		CREATE TABLE public.xprov_orders (id text PRIMARY KEY, customer_id text NOT NULL, status text NOT NULL);
		CREATE TABLE public.xprov_customers (id text PRIMARY KEY, name text NOT NULL);
	`); err != nil {
		t.Fatalf("create the PostgreSQL fixture: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10e9)
		defer cancel()
		_, _ = pgDB.ExecContext(cleanupCtx, "DROP TABLE IF EXISTS public.xprov_orders, public.xprov_customers")
	})
	for _, row := range rows {
		if _, err := pgDB.ExecContext(ctx,
			`INSERT INTO public.xprov_orders (id, customer_id, status) VALUES ($1, $2, $3)`, row[0], row[1], row[2]); err != nil {
			t.Fatalf("seed PostgreSQL orders: %v", err)
		}
	}
	for _, customer := range customers {
		if _, err := pgDB.ExecContext(ctx,
			`INSERT INTO public.xprov_customers (id, name) VALUES ($1, $2)`, customer[0], customer[1]); err != nil {
			t.Fatalf("seed PostgreSQL customers: %v", err)
		}
	}
	pgExecutor := postgresquery.Executor{DB: pgDB, Database: "master_data", Mappings: relationQueryAgreementMappings()}
	pgResult, err := pgExecutor.ExecuteRelationQuery(ctx, resolved,
		application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("PostgreSQL relation query: %v", err)
	}
	pgRows := mappedRows(t, "PostgreSQL", resolved, pgResult.Raw)

	// --- The agreement ---------------------------------------------------
	if len(sqliteRows) != len(pgRows) {
		t.Fatalf("the two providers disagree on the row count: SQLite=%d PostgreSQL=%d\nSQLite: %v\nPostgreSQL: %v",
			len(sqliteRows), len(pgRows), sqliteRows, pgRows)
	}
	if len(pgRows) != 3 {
		t.Fatalf("rows=%d, want the 3 active orders in the fixture (the filter did not apply the same way)", len(pgRows))
	}
	for i := range pgRows {
		if len(sqliteRows[i]) != len(pgRows[i]) {
			t.Fatalf("row %d: column count SQLite=%d PostgreSQL=%d", i, len(sqliteRows[i]), len(pgRows[i]))
		}
		for j := range pgRows[i] {
			if sqliteRows[i][j] != pgRows[i][j] {
				t.Fatalf("row %d attribute %s: SQLite=%v PostgreSQL=%v (the two providers disagree on the business meaning)\nSQLite: %v\nPostgreSQL: %v",
					i, resolved.Query.ResultColumns[j].Attribute, sqliteRows[i][j], pgRows[i][j], sqliteRows, pgRows)
			}
		}
	}
	t.Logf("the same relation query answered the same on SQLite and PostgreSQL: %v", sqliteRows)
	t.Logf("not compared by this test (their Go types differ per provider, so agreement is unmeasured): decimal and date columns, and NULL columns")
}

// relationQueryAgreementFixture declares one Relation Query over two Data with
// a filter, an explicit descending sort and a page, and returns the resolved
// query both providers build their statement from.
func relationQueryAgreementFixture(t *testing.T) (ir.World, query.ResolvedRelationQuery) {
	t.Helper()
	world := ir.World{
		Applications: []application.Application{{
			ID:           "agreement",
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
			ID:          "agreement.orders_with_customer",
			Application: "agreement",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{{Relation: "sales.order.customer"}},
			// The filter and the sort are written in one declaration and must
			// mean the same on both providers; the page narrows the answer.
			Filters:    []query.Filter{{Expression: "xprov_orders.status = 'active'"}},
			Sorts:      []query.Sort{{Expression: "xprov_orders.id desc"}},
			PageSize:   3,
			PageOffset: 1,
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
			},
		}},
	}
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolveRelationQuery("agreement", "agreement.orders_with_customer")
	if err != nil {
		t.Fatalf("resolve the agreement query: %v", err)
	}
	return world, resolved
}

// relationQueryAgreementMappings maps the declared Data to the fixture tables
// whose columns the two providers read.
func relationQueryAgreementMappings() []persistence.Mapping {
	return []persistence.Mapping{
		{SemanticData: "sales.order", Table: "xprov_orders", Columns: []persistence.ColumnMapping{
			{Attribute: "sales.order.order_id", Column: "id"},
			{Attribute: "sales.order.customer_id", Column: "customer_id"},
			{Attribute: "sales.order.status", Column: "status"},
		}},
		{SemanticData: "customer.customer", Table: "xprov_customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: "id"},
			{Attribute: "customer.customer.name", Column: "name"},
		}},
	}
}

// mappedRows maps a provider's raw answer through the semantic mapping and
// returns each row as the text of its attribute values, in the declared
// column order. The text form is used because both providers hand a TEXT and
// an INTEGER column back as a Go string and int64 respectively; fmt's %v of
// those is the value itself, so a difference in the text is a difference in
// the answer.
func mappedRows(t *testing.T, provider string, resolved query.ResolvedRelationQuery, raw queryresult.RawResult) [][]string {
	t.Helper()
	mapped, err := queryresult.MapRelationQuery(resolved, raw)
	if err != nil {
		t.Fatalf("%s answer could not be mapped: %v", provider, err)
	}
	out := make([][]string, 0, len(mapped.Rows))
	for _, row := range mapped.Rows {
		cells := make([]string, 0, len(row))
		for _, value := range row {
			cells = append(cells, fmt.Sprintf("%v", value))
		}
		out = append(out, cells)
	}
	return out
}
