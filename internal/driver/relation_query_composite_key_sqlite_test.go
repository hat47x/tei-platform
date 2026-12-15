package driver_test

import (
	"context"
	"database/sql"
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

// TestACompositeKeyRelationQueryReadsOnSQLite reads a relation whose keys are
// COMPOSITE (tenant + id) on real SQLite.
//
// The choice of answer is what makes this test able to tell a two-condition
// join from a one-condition join: both customers of the fixture exist and
// BOTH share customer_id "C1", so a join on customer_id alone would match
// a customer of another tenant. Only the row with the same tenant is the
// order's customer.
//
// The PostgreSQL arm of this question is
// TestCompositeKeyRelationQueryPostgresIntegration. Reading the same declaration
// on the other provider is the cross-provider half: the composite key must
// mean the same thing on both.
func TestACompositeKeyRelationQueryReadsOnSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE composite_orders (tenant_id TEXT NOT NULL, order_id TEXT NOT NULL, customer_id TEXT NOT NULL);
		CREATE TABLE composite_customers (tenant_id TEXT NOT NULL, customer_id TEXT NOT NULL, name TEXT NOT NULL);
		INSERT INTO composite_orders VALUES ('T1', 'O1', 'C1');
		-- The same customer_id lives in two tenants; only T1 is this order's
		-- customer.
		INSERT INTO composite_customers VALUES ('T1', 'C1', 'Alice');
		INSERT INTO composite_customers VALUES ('T2', 'C1', 'Bob');
	`); err != nil {
		t.Fatalf("create the fixture: %v", err)
	}

	resolved := compositeKeyAgreementQuery(t)
	executor := sqlitequery.Executor{DB: db, Database: "master_data", Mappings: compositeKeyAgreementMappings()}
	result, err := executor.ExecuteRelationQuery(ctx, resolved,
		application.DatabaseRequirement{TargetDatabase: "master_data"}, nil)
	if err != nil {
		t.Fatalf("SQLite composite-key relation query: %v", err)
	}
	if len(result.Raw.Rows) != 1 {
		t.Fatalf("rows=%v, want exactly 1 row (a join on customer_id alone would answer 2)", result.Raw.Rows)
	}
	row := result.Raw.Rows[0]
	if len(row) != 3 {
		t.Fatalf("row width=%d, want 3", len(row))
	}
	// The declared result columns are answered under their DECLARED names.
	if got := result.Raw.Columns; len(got) != 3 || got[0] != "tenant_id" || got[1] != "order_id" || got[2] != "name" {
		t.Fatalf("columns=%v, want the declared names [tenant_id order_id name]", got)
	}
	if row[0] != "T1" || row[2] != "Alice" {
		t.Fatalf("row=%v, want tenant T1 and Alice: the composite key did not join on BOTH conditions", row)
	}
	t.Logf("a composite-key relation query read %v on SQLite", row)
}

// compositeKeyAgreementQuery declares the tenant-composite relation query both
// provider tests read.
func compositeKeyAgreementQuery(t *testing.T) query.ResolvedRelationQuery {
	t.Helper()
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
		t.Fatalf("resolve the composite-key query: %v", err)
	}
	if len(resolved.Steps) != 1 || len(resolved.Steps[0].Relation.Keys) != 2 {
		t.Fatalf("the resolved query does not carry two keys: %+v", resolved.Steps)
	}
	return resolved
}

// compositeKeyAgreementMappings maps the declared Data to the fixture tables.
func compositeKeyAgreementMappings() []persistence.Mapping {
	return []persistence.Mapping{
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
}
