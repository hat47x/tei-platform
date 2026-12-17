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
	"tei/internal/detaildigest"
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
// What is compared, and why it is comparable:
//   - an INTEGER column: both providers hand back int64, so the values are
//     compared directly;
//   - a TEXT column that is NULL for an unmatched LEFT JOIN row: the row must
//     survive with a NULL on both providers (dropping it would be a different
//     answer, not a different type);
//   - a DECIMAL column: the providers hand back DIFFERENT Go types, so the raw
//     values are not compared directly. Instead each value is read through the
//     one canonical form the product already uses (internal/detaildigest) and
//     the canonical texts are compared. That is the business meaning, and it is
//     where agreement is claimed.
//
// PostgreSQL is opt-in by DSN (the disposable database and confirmation the
// other Relation Query real-DB tests use), so a missing database is a SKIP,
// never a pass. SQLite is in-memory, so the hermetic half always runs.
func TestTheSameRelationQueryAnswersTheSameOnTwoProviders(t *testing.T) {
	ctx := context.Background()
	_, resolved := relationQueryAgreementFixture(t)

	// The same logical rows, written once into each provider.
	rows := [][5]string{
		{"O1", "C1", "active", "10.50", "2026-12-01"},
		{"O2", "C1", "active", "7", "2026-12-02"},
		{"O3", "C2", "inactive", "3.25", "2026-12-03"},
		{"O4", "C2", "active", "0.5", "2026-12-04"},
		{"O5", "C1", "active", "2.50", "2026-12-05"},
		// O6 names a customer that does not exist: the LEFT JOIN must keep the
		// order and answer a NULL name, on both providers.
		{"O6", "C9", "active", "1", "2026-12-06"},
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
		-- The decimal column is TEXT here because that is what TEI's own SQLite
		-- realization declares for a decimal (internal/database/providers/sqlite).
		-- SQLite's NUMERIC affinity would turn the stored text "10.50" into a
		-- float and lose the trailing zero, so the exact text is kept as text.
		CREATE TABLE xprov_orders (id TEXT PRIMARY KEY, customer_id TEXT NOT NULL, status TEXT NOT NULL, amount TEXT, order_date TEXT);
		CREATE TABLE xprov_customers (id TEXT PRIMARY KEY, name TEXT NOT NULL);
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}
	for _, row := range rows {
		if _, err := sqliteDB.ExecContext(ctx,
			`INSERT INTO xprov_orders (id, customer_id, status, amount, order_date) VALUES (?, ?, ?, ?, ?)`,
			row[0], row[1], row[2], row[3], row[4]); err != nil {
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
		CREATE TABLE public.xprov_orders (id text PRIMARY KEY, customer_id text NOT NULL, status text NOT NULL, amount numeric(12,2), order_date date);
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
			`INSERT INTO public.xprov_orders (id, customer_id, status, amount, order_date) VALUES ($1, $2, $3, $4, $5)`,
			row[0], row[1], row[2], row[3], row[4]); err != nil {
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
	// Five active orders, and O6's parent does not exist: the LEFT JOIN keeps
	// it. A provider that dropped the unmatched row would answer 4.
	if len(pgRows) != 5 {
		t.Fatalf("rows=%d, want the 5 active orders including the one whose customer is absent", len(pgRows))
	}
	for i := range pgRows {
		if !sameCells(sqliteRows[i], pgRows[i]) {
			t.Fatalf("row %d: SQLite=%v PostgreSQL=%v after the canonical comparison (the two providers disagree on the business meaning)\nSQLite: %v\nPostgreSQL: %v",
				i, sqliteRows[i], pgRows[i], sqliteRows, pgRows)
		}
	}
	// The unmatched row is the FIRST of the page (id desc starts at O6) and its
	// name is NULL on both providers: the LEFT JOIN keeps the row and does not
	// invent a name.
	if sqliteRows[0][0] != "O6" {
		t.Fatalf("the page does not start at O6: %v", sqliteRows)
	}
	if sqliteRows[0][1] != "<nil>" || pgRows[0][1] != "<nil>" {
		t.Fatalf("the unmatched customer was not NULL on both providers: SQLite=%q PostgreSQL=%q", sqliteRows[0][1], pgRows[0][1])
	}
	t.Logf("the same relation query answered the same on SQLite and PostgreSQL (NULL name and decimal amount included): %v", sqliteRows)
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
					{ID: "sales.order.amount", TypeRef: "std.decimal"},
					{ID: "sales.order.order_date", TypeRef: "std.date"},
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
			Filters:  []query.Filter{{Expression: "xprov_orders.status = 'active'"}},
			Sorts:    []query.Sort{{Expression: "xprov_orders.id desc"}},
			PageSize: 5,
			ResultColumns: []query.ResultColumnMapping{
				{Column: "order_id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
				{Column: "amount", Attribute: "sales.order.amount"},
				{Column: "order_date", Attribute: "sales.order.order_date"},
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
			{Attribute: "sales.order.amount", Column: "amount", Storage: persistence.StorageDecimal},
			{Attribute: "sales.order.order_date", Column: "order_date", Storage: persistence.StorageDate},
		}},
		{SemanticData: "customer.customer", Table: "xprov_customers", Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: "id"},
			{Attribute: "customer.customer.name", Column: "name"},
		}},
	}
}

// mappedRows maps a provider's raw answer through the semantic mapping and
// returns each row as the value of each declared result column, in declaration
// order. Values are compared through the product's own canonical form for the
// declared storage type: a decimal is read as its canonical text and an
// integer as its digits, so a provider's own Go type does not decide whether
// the business meanings agree.
func mappedRows(t *testing.T, provider string, resolved query.ResolvedRelationQuery, raw queryresult.RawResult) [][]string {
	t.Helper()
	mapped, err := queryresult.MapRelationQuery(resolved, raw)
	if err != nil {
		t.Fatalf("%s answer could not be mapped: %v", provider, err)
	}
	out := make([][]string, 0, len(mapped.Rows))
	for _, row := range mapped.Rows {
		cells := make([]string, 0, len(row))
		for i, value := range row {
			column := resultColumnStorage(resolved.Query.ResultColumns[i].Attribute)
			if column == "" {
				cells = append(cells, fmt.Sprintf("%v", value))
				continue
			}
			canonical, err := detaildigest.CanonicalValue(detaildigest.Column{Attribute: string(resolved.Query.ResultColumns[i].Attribute), Storage: column}, value)
			if err != nil {
				t.Fatalf("%s value %v of %s has no canonical form: %v", provider, value, resolved.Query.ResultColumns[i].Attribute, err)
			}
			if canonical == nil {
				cells = append(cells, "<nil>")
				continue
			}
			cells = append(cells, *canonical)
		}
		out = append(out, cells)
	}
	return out
}

// sameCells reports whether two mapped rows carry the same cell texts.
func sameCells(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// resultColumnStorage names the declared storage type of the attribute a
// result column carries. The two columns whose provider types differ (a
// decimal and a NULL) are the ones the canonical form is needed for; the other
// columns are compared as the provider handed them over.
func resultColumnStorage(attribute core.CanonicalID) persistence.StorageType {
	switch attribute {
	case "sales.order.amount":
		return persistence.StorageDecimal
	case "customer.customer.name":
		return persistence.StorageVarchar
	case "sales.order.order_date":
		return persistence.StorageDate
	default:
		return ""
	}
}
