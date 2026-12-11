package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// These tests run ApplyDataStepsWithHistory against a real PostgreSQL: the
// history record is written into the database, read back from it, and a re-run
// is judged by what the record says. The expectations are written from the SQL
// the test itself runs, not from a recorded response.
//
// The history table and the disposable database are created and dropped by
// these tests, so a shared database is never touched.

const historyTableDDLTest = `CREATE TABLE IF NOT EXISTS public.tei_migration_history (
	"database" text NOT NULL,
	"id" text NOT NULL,
	"state" text NOT NULL,
	"checksum" text NOT NULL DEFAULT '',
	"applied_at" text NOT NULL DEFAULT '',
	"tool" text NOT NULL,
	"description" text NOT NULL DEFAULT '',
	"server_identity" text NOT NULL DEFAULT '',
	PRIMARY KEY ("database", "id")
)`

func historyTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := historyTestDBWithDSN(t)
	return db
}

func historyTestDBWithDSN(t *testing.T) (*sql.DB, string) {
	t.Helper()
	adminDSN := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if adminDSN == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is not set")
	}
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("admin connection: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	name := fmt.Sprintf("tei_hist_%d", time.Now().UnixNano())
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
	return db, u.String()
}

func ensureHistoryTableTest(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, historyTableDDLTest)
	return err
}

// realGateway reads with main's own reader, so the exercised read shape is the
// one the product uses. Recording writes the same row main's recorder writes,
// through the test's own connection, because the recorder itself takes the
// caller's transaction and this test runs without one.
func realGateway(db *sql.DB) migration.HistoryGateway {
	return realHistoryGateway{db: db}
}

type realHistoryGateway struct {
	db *sql.DB
}

func (g realHistoryGateway) ReadMigrationHistory(ctx context.Context) (migration.HistorySnapshot, error) {
	return migration.ReadHistoryFromDatabase(ctx, g.db, core.MustCanonicalID("sales_core"))
}

func (g realHistoryGateway) RecordApplied(ctx context.Context, entry migration.AppliedMigration) error {
	if err := ensureHistoryTableTest(ctx, g.db); err != nil {
		return err
	}
	_, err := g.db.ExecContext(ctx, `INSERT INTO public.tei_migration_history
		("database", "id", "state", "checksum", "applied_at", "tool", "description")
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT ("database", "id") DO UPDATE
		SET "state" = EXCLUDED."state", "checksum" = EXCLUDED."checksum",
		    "applied_at" = EXCLUDED."applied_at"`,
		string(entry.Database), entry.ID, string(entry.State), entry.Checksum,
		entry.AppliedAt, string(entry.Tool), entry.Description)
	return err
}

func TestHistoryRecordsTheApplicationAndJudgesTheReRun(t *testing.T) {
	db := historyTestDB(t)
	ctx := context.Background()

	if _, err := db.Exec(`
		CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text);
		INSERT INTO public.orders (order_id, note) VALUES (1, NULL), (2, 'kept'), (3, NULL);
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	definition := migration.Definition{
		ID:       "20261210_100",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{
			Kind: migration.StepData,
			SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
			},
			Declarations: &migration.DataStepDeclarations{Idempotent: true, Reversible: true},
		}},
	}

	gateway := realGateway(db)

	// First run: pending history, the backfill runs and the application is
	// recorded.
	report, err := migration.ApplyDataStepsWithHistory(ctx, definition, environment.ProviderPostgres,
		gateway, postgresExecutor(db), postgresQuery(db))
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if report.AlreadyApplied {
		t.Fatal("the first run reported already applied")
	}
	if report.DataStepsRun != 1 || report.Outcomes[0].RowsAffected != 2 {
		t.Fatalf("first run report=%#v", report)
	}

	// The record is readable from the database with main's own reader, and it
	// carries the checksum the repository computes.
	snapshot, err := migration.ReadHistoryFromDatabase(ctx, db, core.MustCanonicalID("sales_core"))
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	if len(snapshot.Entries) != 1 || snapshot.Entries[0].ID != definition.ID || snapshot.Entries[0].State != migration.AppliedSucceeded {
		t.Fatalf("snapshot=%#v", snapshot)
	}
	wantChecksum, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Entries[0].Checksum != wantChecksum {
		t.Fatalf("checksum=%q, want %q", snapshot.Entries[0].Checksum, wantChecksum)
	}

	// Second run: the history says applied and the data step declares
	// idempotent, so the run is skipped instead of repeating the write.
	state, err := migration.DeclaredMigrationState(definition.Database,
		[]migration.Definition{definition}, snapshot, definition.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.State != migration.RepoApplied {
		t.Fatalf("state=%q", state.State)
	}

	secondRan := false
	report2, err := migration.ApplyDataStepsWithHistory(ctx, definition, environment.ProviderPostgres,
		gateway,
		func(_ context.Context, statement string) (int64, error) {
			secondRan = true
			return 0, nil
		},
		func(context.Context, string) (int64, error) { return 0, nil })
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if !report2.AlreadyApplied {
		t.Fatalf("second run report=%#v", report2)
	}
	if secondRan {
		t.Fatal("the second run executed its statement")
	}

	// The rows were written once, by the first run: 2 filled, 1 kept.
	var nulls, kept int
	if err := db.QueryRow(`SELECT count(*) FROM public.orders WHERE note IS NULL`).Scan(&nulls); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.orders WHERE note = 'kept'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if nulls != 0 || kept != 1 {
		t.Fatalf("nulls=%d kept=%d, want 0/1 after one write", nulls, kept)
	}
}

func TestDivergedRecordRefusesTheRunOnRealDatabase(t *testing.T) {
	db := historyTestDB(t)
	ctx := context.Background()

	if _, err := db.Exec(`CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text)`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	// The same ID, a different content: the record that exists in the database
	// was written for a checksum this Definition no longer computes.
	applied := migration.Definition{
		ID:       "20261210_101",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{
			Kind: migration.StepData,
			SQL:  &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "UPDATE public.orders SET note = 'old'"},
		}},
	}
	entry, err := migration.NewAppliedEntry(applied.Database, applied, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureHistoryTableTest(ctx, db); err != nil {
		t.Fatalf("ensure history table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO public.tei_migration_history
		("database", "id", "state", "checksum", "applied_at", "tool")
		VALUES ($1, $2, $3, $4, $5, $6)`,
		string(entry.Database), entry.ID, string(entry.State), entry.Checksum,
		entry.AppliedAt, string(entry.Tool)); err != nil {
		t.Fatalf("seed history: %v", err)
	}

	changed := applied
	changed.Steps = []migration.Step{{
		Kind:         migration.StepData,
		SQL:          &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "UPDATE public.orders SET note = 'new'"},
		Declarations: &migration.DataStepDeclarations{Idempotent: true, Reversible: true},
	}}

	gateway := realGateway(db)
	report, err := migration.ApplyDataStepsWithHistory(ctx, changed, environment.ProviderPostgres,
		gateway, postgresExecutor(db), postgresQuery(db))
	if err == nil {
		t.Fatalf("a diverged record was applied: %#v", report)
	}
	if !strings.Contains(err.Error(), "different checksum") {
		t.Fatalf("the refusal does not name the divergence: %v", err)
	}
	if len(report.Outcomes) != 0 {
		t.Fatalf("outcomes=%#v: nothing may run on a diverged record", report.Outcomes)
	}
}

func TestNonIdempotentReRunIsRefusedOnRealDatabase(t *testing.T) {
	db := historyTestDB(t)
	ctx := context.Background()

	if _, err := db.Exec(`
		CREATE TABLE public.orders (order_id bigint PRIMARY KEY, note text);
		INSERT INTO public.orders (order_id, note) VALUES (1, NULL);
	`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	// The data step declares no idempotent: repeating it would write the same
	// rows again with no statement that says the second write is harmless.
	definition := migration.Definition{
		ID:       "20261210_102",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{
			Kind: migration.StepData,
			SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   "UPDATE public.orders SET note = '' WHERE note IS NULL",
			},
		}},
	}
	gateway := realGateway(db)

	if _, err := migration.ApplyDataStepsWithHistory(ctx, definition, environment.ProviderPostgres,
		gateway, postgresExecutor(db), postgresQuery(db)); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	report, err := migration.ApplyDataStepsWithHistory(ctx, definition, environment.ProviderPostgres,
		gateway, postgresExecutor(db), postgresQuery(db))
	if err == nil {
		t.Fatalf("a re-run without an idempotent declaration passed: %#v", report)
	}
	if !strings.Contains(err.Error(), "idempotent") {
		t.Fatalf("the refusal does not name the missing declaration: %v", err)
	}
}
