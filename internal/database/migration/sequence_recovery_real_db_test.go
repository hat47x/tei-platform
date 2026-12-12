package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
)

func TestDeclaredSequenceCanResumeAfterFailedVersion(t *testing.T) {
	db, dsn := historyTestDBWithDSN(t)
	physicalName := currentDatabaseName(t, db)
	ctx := t.Context()
	instance := environment.DatabaseInstance{Definition: "sales_core", Provider: environment.ProviderPostgres}
	version := func(id, parent string, kind migration.StepKind, statement string) migration.Definition {
		definition := migration.Definition{
			ID: id, Database: instance.Definition, Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{{Kind: kind, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: statement}}},
		}
		if parent != "" {
			definition.Parents = []string{parent}
		}
		return definition
	}
	versions := []migration.Definition{
		version("20261212_701", "", migration.StepSchema,
			"CREATE TABLE public.sequence_probe (id bigint PRIMARY KEY, status varchar)"),
		version("20261212_702", "20261212_701", migration.StepData,
			"INSERT INTO public.sequence_probe(id) VALUES (1001)"),
		version("20261212_703", "20261212_702", migration.StepSchema,
			"ALTER TABLE public.sequence_probe ADD COLUMN note varchar; ALTER TABLE public.sequence_probe ALTER COLUMN status SET NOT NULL"),
	}

	// Establish the third version's expected starting schema independently of
	// its SQL. Operational history is part of the starting observation.
	stage, _ := historyTestDBWithDSN(t)
	if _, err := stage.Exec("CREATE TABLE public.sequence_probe (id bigint PRIMARY KEY, status varchar)"); err != nil {
		t.Fatal(err)
	}
	tx, err := stage.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := migration.EnsureHistoryTable(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	versions[2].BasedOnActualFingerprint, err = migration.ObservationFingerprintFromDatabase(ctx, stage, instance)
	if err != nil {
		t.Fatal(err)
	}

	// This test driver models the generated command's requested contract. The
	// transaction boundary and read-back checks are the real PostgreSQL paths.
	first, err := runDeclaredSequence(ctx, db, dsn, physicalName, versions)
	wantFirst := []string{"20261212_701", "20261212_702"}
	if err == nil || first.failed != "20261212_703" || !reflect.DeepEqual(first.applied, wantFirst) {
		t.Fatalf("first run: %+v, %v", first, err)
	}
	var rolledBack bool
	if err := db.QueryRowContext(ctx, `SELECT
		NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='sequence_probe' AND column_name='note')
		AND (SELECT count(*) = 1 AND bool_and(status IS NULL) FROM public.sequence_probe)
		AND (SELECT count(*) = 2 AND bool_and(id IN ('20261212_701','20261212_702') AND state='applied') FROM public.tei_migration_history)`).Scan(&rolledBack); err != nil || !rolledBack {
		t.Fatalf("expected the first two commits and no effect from the third: %v", err)
	}

	// Repair the fixture's data without changing any version or its fingerprint.
	if _, err := db.ExecContext(ctx, "UPDATE public.sequence_probe SET status='ready' WHERE id=1001"); err != nil {
		t.Fatal(err)
	}
	second, err := runDeclaredSequence(ctx, db, dsn, physicalName, versions)
	if err != nil || !reflect.DeepEqual(second.skipped, wantFirst) ||
		!reflect.DeepEqual(second.applied, []string{"20261212_703"}) {
		t.Fatalf("second run: %+v, %v", second, err)
	}
	third, err := runDeclaredSequence(ctx, db, dsn, physicalName, versions)
	if err != nil || len(third.applied) != 0 ||
		!reflect.DeepEqual(third.skipped, []string{"20261212_701", "20261212_702", "20261212_703"}) {
		t.Fatalf("third run: %+v, %v", third, err)
	}

	var preserved bool
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) = 1 AND bool_and(id=1001 AND status='ready' AND note IS NULL) FROM public.sequence_probe)
		AND (SELECT count(*) = 3 AND bool_and(state='applied') FROM public.tei_migration_history)`).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("retry lost data or duplicated version history: %v", err)
	}
	observer := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: db}}
	actual, err := observer.Introspect(ctx, instance)
	if err != nil {
		t.Fatal(err)
	}
	desired := physical.SchemaSnapshot{Database: instance.Definition, Tables: []physical.Table{{
		Schema: "public", Name: "sequence_probe", PrimaryKey: []string{"id"},
		Columns: []physical.Column{
			{Name: "id", PhysicalType: "pg_catalog.int8", Ordinal: 1},
			{Name: "status", PhysicalType: "pg_catalog.varchar", Ordinal: 2},
			{Name: "note", PhysicalType: "pg_catalog.varchar", Nullable: true, Ordinal: 3},
		},
	}}}
	diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderPostgres)
	if err != nil || len(diff.Changes) != 0 || len(diff.Undeclared) != 0 || len(diff.Unresolved) != 0 {
		t.Fatalf("the resumed run did not reach the expected application schema: %+v, %v", diff, err)
	}
}

type declaredSequenceRun struct {
	applied []string
	skipped []string
	failed  string
}

func runDeclaredSequence(ctx context.Context, db *sql.DB, dsn, physicalName string, versions []migration.Definition) (declaredSequenceRun, error) {
	var run declaredSequenceRun
	history, err := migration.ReadHistoryFromDatabase(ctx, db, versions[0].Database)
	if err != nil {
		return run, err
	}
	comparison, err := migration.CompareHistory(versions[0].Database, versions, history)
	if err != nil {
		return run, err
	}
	applied := map[string]bool{}
	for _, entry := range comparison.Entries {
		switch {
		case entry.State == migration.RepoPending:
		case entry.State == migration.RepoApplied && entry.AppliedChecksum != "" && entry.AppliedChecksum == entry.RepositoryChecksum:
			applied[entry.ID] = true
		default:
			return run, fmt.Errorf("cannot proceed with history for %s in state %s", entry.ID, entry.State)
		}
	}
	for _, version := range versions {
		if applied[version.ID] {
			run.skipped = append(run.skipped, version.ID)
			continue
		}
		policy := migration.DeclaredApplyPolicy{AllowDestructive: version.ID == "20261212_703"}
		if err := migration.ApplyDeclaredStepsInLockedTransaction(ctx, version, versions, db, dsn, physicalName, policy); err != nil {
			run.failed = version.ID
			return run, err
		}
		run.applied = append(run.applied, version.ID)
	}
	return run, nil
}
