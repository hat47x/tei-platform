package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/driver"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/workspace"
	"tei/tools/internal/postgresdb"
)

// TestReferenceRuntimePreservesShippedOn exercises the actual reference query
// against PostgreSQL. It skips without TEI_TEST_POSTGRES_DSN and otherwise uses
// a throwaway database, leaving the configured database unchanged.
func TestReferenceRuntimePreservesShippedOn(t *testing.T) {
	db := newHeaderDetailTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if _, err := ensureDedicatedEmptyFixtureDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	marker, err := createOwnedFixtureTable(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if err := removeOwnedFixtureTable(cleanupCtx, db, marker); err != nil {
			t.Errorf("fixture cleanup: %v", err)
			return
		}
		if _, err := verifyFixtureDatabaseRestored(cleanupCtx, db); err != nil {
			t.Errorf("fixture database restoration: %v", err)
		}
	})
	if err := insertFixtureRows(ctx, db); err != nil {
		t.Fatal(err)
	}

	loaded, err := workspace.Load("../../reference/workspace")
	if err != nil {
		t.Fatal(err)
	}
	resolver := driver.NewResolver(loaded.World)
	executor := sqlquery.Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: loaded.World.ContractQuerySQLRealizations,
		Runner:       postgresquery.Runner{DB: db},
	}
	registry := driver.ContractQueryExecutorMap{
		{
			Environment: core.MustCanonicalID("development"),
			Instance:    core.MustCanonicalID("sales_core.dev"),
			Capability:  core.MustCanonicalID("database.query.postgres"),
		}: executor,
	}
	executed, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx,
		core.MustCanonicalID("development"),
		core.MustCanonicalID("order_entry"),
		core.MustCanonicalID("order_entry.order_lines"),
		mappedOrderID(1001),
		0,
		registry,
	)
	if err != nil {
		t.Fatal(err)
	}

	wantShippedOn := []string{"2026-03-31", "2026-04-01"}
	rows := executed.Execution.Result.Rows
	if len(rows) != len(wantShippedOn) {
		t.Fatalf("runtime row count=%d want=%d", len(rows), len(wantShippedOn))
	}
	for i, row := range rows {
		value, ok := row.Attributes["sales.order_line.shipped_on"].(time.Time)
		if !ok {
			t.Fatalf("OrderLine[%d].shipped_on type=%T want=time.Time", i, row.Attributes["sales.order_line.shipped_on"])
		}
		if got := value.Format("2006-01-02"); got != wantShippedOn[i] {
			t.Errorf("OrderLine[%d].shipped_on=%s want=%s", i, got, wantShippedOn[i])
		}
	}

	// Read the physical fixture independently of the runtime mapper. Both the
	// PostgreSQL type and the stored calendar day must match the declaration.
	physicalRows, err := db.QueryContext(ctx, `
		SELECT shipped_on::text, pg_typeof(shipped_on)::text
		FROM public.order_lines
		WHERE order_id = 1001
		ORDER BY line_number, order_line_id
	`)
	if err != nil {
		t.Fatal(err)
	}
	defer physicalRows.Close()
	physicalCount := 0
	for physicalRows.Next() {
		if physicalCount >= len(wantShippedOn) {
			t.Fatal("physical fixture returned too many rows")
		}
		var day, storageType string
		if err := physicalRows.Scan(&day, &storageType); err != nil {
			t.Fatal(err)
		}
		if day != wantShippedOn[physicalCount] {
			t.Errorf("physical shipped_on[%d]=%s want=%s", physicalCount, day, wantShippedOn[physicalCount])
		}
		if storageType != "date" {
			t.Errorf("physical shipped_on[%d] type=%s want=date", physicalCount, storageType)
		}
		physicalCount++
	}
	if err := physicalRows.Err(); err != nil {
		t.Fatal(err)
	}
	if physicalCount != len(wantShippedOn) {
		t.Fatalf("physical row count=%d want=%d", physicalCount, len(wantShippedOn))
	}

	var optionalShippedOn sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT shipped_on::text FROM public.order_lines WHERE order_line_id = 2101`).Scan(&optionalShippedOn); err != nil {
		t.Fatal(err)
	}
	if optionalShippedOn.Valid {
		t.Fatalf("optional shipped_on=%q want=NULL", optionalShippedOn.String)
	}
}

func newHeaderDetailTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is not set")
	}
	admin, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })

	name := fmt.Sprintf("tei_header_detail_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
		t.Fatalf("create throwaway database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`); err != nil {
			t.Errorf("drop throwaway database: %v", err)
		}
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid PostgreSQL DSN")
	}
	u.Path = "/" + name
	db, err := postgresdb.OpenSQL(u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
