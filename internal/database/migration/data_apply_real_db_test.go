package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schematosemantic"
	"tei/internal/environment"
)

// These tests run the data-apply boundary and the reverse-engineering coverage
// report against a real PostgreSQL. They are gated on TEI_TEST_POSTGRES_DSN and
// create a throwaway database, so a run against a shared database is not
// possible by accident.
//
// The expected values are written from the SQL the test itself runs, not from a
// recorded response.

func realDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is not set")
	}
	return dsn
}

// throwawayDB creates one empty database and returns a connection to it. The
// database is dropped on cleanup, so a failed test does not leave state behind
// for the next run.
func throwawayDB(t *testing.T, adminDSN string) *sql.DB {
	t.Helper()
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("admin connection: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	name := fmt.Sprintf("tei_roundtrip_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() { admin.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`) })

	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("invalid DSN: %v", err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("database connection: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("database ping: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// postgresExecutor adapts a *sql.DB to the data-step executor.
func postgresExecutor(db *sql.DB) migration.MigrationStatementExecutor {
	return func(ctx context.Context, statement string) (int64, error) {
		result, err := db.ExecContext(ctx, statement)
		if err != nil {
			return 0, err
		}
		return result.RowsAffected()
	}
}

// postgresQuery reads one integer from the database.
func postgresQuery(db *sql.DB) migration.MigrationQueryFunc {
	return func(ctx context.Context, query string) (int64, error) {
		var value int64
		if err := db.QueryRowContext(ctx, query).Scan(&value); err != nil {
			return 0, err
		}
		return value, nil
	}
}

// TestApplyDataStepsBackfillsAndVerifiesRealRows exercises the whole data half
// of the apply boundary: an existing table holds rows with a NULL that a
// declared backfill fills, and a verify step then measures zero remaining
// NULLs.
func TestApplyDataStepsBackfillsAndVerifiesRealRows(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()

	if _, err := db.Exec(`
		CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text);
		INSERT INTO public.orders (order_id, note) VALUES (1, NULL), (2, 'kept'), (3, NULL);
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	definition := migration.Definition{
		ID:       "20261203_001",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{
				Kind: migration.StepData,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   `UPDATE public.orders SET note = '' WHERE note IS NULL`,
				},
			},
			{
				Kind: migration.StepVerify,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   `SELECT count(*) FROM public.orders WHERE note IS NULL`,
				},
				// Two rows had a NULL; after the backfill none may remain.
				Description: migration.DeclarationFromExpectedRows(0),
			},
		},
	}

	report, err := migration.ApplyDataSteps(ctx, definition, environment.ProviderPostgres,
		postgresExecutor(db), postgresQuery(db))
	if err != nil {
		t.Fatalf("apply data steps: %v", err)
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 1 {
		t.Fatalf("report=%#v", report)
	}
	// The executor reports the row count PostgreSQL says it updated.
	if report.Outcomes[0].RowsAffected != 2 {
		t.Fatalf("rowsAffected=%d, want 2 (the two NULL rows)", report.Outcomes[0].RowsAffected)
	}
	if !report.Outcomes[1].Satisfied || report.Outcomes[1].Measured != 0 {
		t.Fatalf("verify outcome=%#v", report.Outcomes[1])
	}

	// The columns are read back independently of the migration code.
	var nulls, kept, filled int
	if err := db.QueryRow(`SELECT count(*) FROM public.orders WHERE note IS NULL`).Scan(&nulls); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.orders WHERE note = 'kept'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.orders WHERE note = ''`).Scan(&filled); err != nil {
		t.Fatal(err)
	}
	if nulls != 0 || kept != 1 || filled != 2 {
		t.Fatalf("nulls=%d kept=%d filled=%d, want 0/1/2", nulls, kept, filled)
	}
}

// A verify step whose measurement does not match its declared expectation stops
// the sequence and says both numbers. This is the case that catches a backfill
// that silently did nothing.
func TestApplyDataStepsVerifyFailureOnRealRows(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()

	if _, err := db.Exec(`
		CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text);
		INSERT INTO public.orders (order_id, note) VALUES (1, NULL), (2, NULL);
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	// The data step matches nothing (the column already holds NULL, not an
	// empty string), so the verify step must fail: two NULL rows remain.
	definition := migration.Definition{
		ID:       "20261203_002",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{
				Kind: migration.StepData,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   `UPDATE public.orders SET note = '' WHERE note = 'no-such-value'`,
				},
			},
			{
				Kind: migration.StepVerify,
				SQL: &migration.SQLStep{
					Provider: environment.ProviderPostgres,
					Source:   `SELECT count(*) FROM public.orders WHERE note IS NULL`,
				},
				Description: migration.DeclarationFromExpectedRows(0),
			},
		},
	}

	report, err := migration.ApplyDataSteps(ctx, definition, environment.ProviderPostgres,
		postgresExecutor(db), postgresQuery(db))
	if err == nil {
		t.Fatalf("a verify step measured 2 against `expect 0` and passed: %#v", report)
	}
	if report.DataStepsRun != 1 || report.VerifyStepsRun != 1 {
		t.Fatalf("report=%#v", report)
	}
	if report.Outcomes[1].Satisfied || report.Outcomes[1].Measured != 2 {
		t.Fatalf("verify outcome=%#v", report.Outcomes[1])
	}
}

// A data step that PostgreSQL refuses (a malformed statement) stops at that
// statement; the boundary does not retry it.
func TestApplyDataStepsStopsOnRealExecutionError(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()

	if _, err := db.Exec(`CREATE TABLE public.orders (order_id bigint PRIMARY KEY)`); err != nil {
		t.Fatalf("setup: %v", err)
	}
	definition := migration.Definition{
		ID:       "20261203_003",
		Database: core.MustCanonicalID("sales_core"),
		Steps: []migration.Step{{
			Kind: migration.StepData,
			SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   `UPDATE public.no_such_table SET note = ''`,
			},
		}},
	}
	report, err := migration.ApplyDataSteps(ctx, definition, environment.ProviderPostgres,
		postgresExecutor(db), postgresQuery(db))
	if err == nil {
		t.Fatalf("a statement against a missing table succeeded: %#v", report)
	}
	if len(report.Refused) != 1 {
		t.Fatalf("refused=%#v", report.Refused)
	}
}

// TestReverseEngineeringReadsRealPostgresColumns is the case the coverage
// report exists for: a real catalog reports namespace-qualified types, and the
// report must read them and say whether the provider would rebuild the same
// column.
func TestReverseEngineeringReadsRealPostgresColumns(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()

	if _, err := db.Exec(`
		CREATE TABLE public.customers (
			customer_id bigint NOT NULL PRIMARY KEY,
			name varchar(120) NOT NULL,
			created_at timestamptz NOT NULL,
			active boolean NOT NULL,
			balance numeric(12,3)
		);
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(string(environment.ProviderPostgres)),
		Definition: core.MustCanonicalID(string(environment.ProviderPostgres)),
		Provider:   environment.ProviderPostgres,
	}
	provider := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: db}}
	snapshot, err := provider.Introspect(ctx, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}

	// The catalog really does qualify the types; if it ever stopped, the
	// coverage report would be checking nothing, so the fixture states it.
	var qualified bool
	for _, table := range snapshot.Tables {
		for _, column := range table.Columns {
			if column.Name == "customer_id" {
				if column.PhysicalType != "pg_catalog.int8" {
					t.Fatalf("customer_id physical type=%q, want pg_catalog.int8", column.PhysicalType)
				}
				qualified = true
			}
		}
	}
	if !qualified {
		t.Fatal("the fixture did not observe customer_id")
	}

	report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	if report.TablesObserved != 1 || report.ColumnsObserved != 5 {
		t.Fatalf("tables=%d columns=%d", report.TablesObserved, report.ColumnsObserved)
	}
	byColumn := map[string]schematosemantic.ColumnTypeMapping{}
	for _, mapping := range report.ColumnTypes {
		byColumn[mapping.Column] = mapping
	}
	// The decimal width is carried, so the provider rebuilds numeric(12,3)
	// rather than numeric. That is the difference the round-trip check exists
	// to catch.
	balance, ok := byColumn["balance"]
	if !ok {
		t.Fatalf("balance was not mapped: %#v", report.ColumnTypes)
	}
	if balance.Precision == nil || *balance.Precision != 12 || balance.Scale == nil || *balance.Scale != 3 {
		t.Fatalf("balance width=%v,%v", balance.Precision, balance.Scale)
	}
	if !balance.RoundTrips {
		t.Fatalf("numeric(12,3) did not round-trip: %s", balance.Reason)
	}
	// bigint, varchar and timestamptz round-trip.
	for _, column := range []string{"customer_id", "name", "created_at"} {
		mapping := byColumn[column]
		if !mapping.RoundTrips {
			t.Errorf("%s did not round-trip: %s", column, mapping.Reason)
		}
	}
	// boolean has no declared persistence storage type, so the report says so
	// instead of calling it mapped.
	active := byColumn["active"]
	if active.RoundTrips || active.Storage != "" {
		t.Fatalf("boolean column=%#v", active)
	}
}

// The staged boundary's violation check runs against real rows: the wrapper
// counts the offending rows through the same scalar query function the count
// form uses, so one row in the table stops the sequence and none lets it pass.
func TestApplyDataStepsViolationRowsOnRealRows(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()
	if _, err := db.Exec(`
		CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text);
		INSERT INTO public.orders (order_id, note) VALUES (1, NULL), (2, 'filled');
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}
	definition := migration.Definition{
		ID:       "20261203_012",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{
			Kind: migration.StepVerify,
			SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   `SELECT order_id FROM public.orders WHERE note IS NULL`,
			},
			Description: migration.ViolationRowsDeclaration,
		}},
	}
	report, err := migration.ApplyDataSteps(ctx, definition, environment.ProviderPostgres,
		postgresExecutor(db), postgresQuery(db))
	if err == nil {
		t.Fatalf("a violations check with one offending row passed: %#v", report)
	}
	if len(report.Outcomes) != 1 || report.Outcomes[0].Measured != 1 || report.Outcomes[0].Satisfied {
		t.Fatalf("report=%#v", report)
	}

	// The same declaration holds once the offending row is filled.
	if _, err := db.Exec(`UPDATE public.orders SET note = 'filled' WHERE note IS NULL`); err != nil {
		t.Fatalf("fix the row: %v", err)
	}
	report, err = migration.ApplyDataSteps(ctx, definition, environment.ProviderPostgres,
		postgresExecutor(db), postgresQuery(db))
	if err != nil {
		t.Fatalf("a violations check with no offending row failed: %v", err)
	}
	if len(report.Outcomes) != 1 || report.Outcomes[0].Measured != 0 || !report.Outcomes[0].Satisfied {
		t.Fatalf("report=%#v", report)
	}
}
