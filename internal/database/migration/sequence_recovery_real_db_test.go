package migration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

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

	desired := physical.SchemaSnapshot{Database: instance.Definition, Tables: []physical.Table{{
		Schema: "public", Name: "sequence_probe", PrimaryKey: []string{"id"},
		Columns: []physical.Column{
			{Name: "id", PhysicalType: "pg_catalog.int8", Ordinal: 1},
			{Name: "status", PhysicalType: "pg_catalog.varchar", Ordinal: 2},
			{Name: "note", PhysicalType: "pg_catalog.varchar", Nullable: true, Ordinal: 3},
		},
	}}}

	run := func(allowed ...string) (migration.DeclaredSequenceResult, error) {
		return migration.ApplyDeclaredSequence(ctx, db, dsn, physicalName, migration.DeclaredRun{
			Declarations: versions, Desired: desired, AllowDestructive: allowed, ExclusiveBootstrap: true,
		})
	}
	wantFirst := []string{"20261212_701", "20261212_702"}
	shared, sharedDSN := historyTestDBWithDSN(t)
	sharedRun, err := migration.ApplyDeclaredSequence(ctx, shared, sharedDSN, currentDatabaseName(t, shared), migration.DeclaredRun{
		Declarations: versions, Desired: desired,
	})
	if !errors.Is(err, migration.ErrDeclarationRefused) || sharedRun.Failed != versions[2].ID || !reflect.DeepEqual(sharedRun.Applied, wantFirst) {
		t.Fatalf("shared bootstrap must require consent after the first commit: %+v, %v", sharedRun, err)
	}

	first, err := run()
	var violation *pgconn.PgError
	if !errors.As(err, &violation) || violation.Code != "23502" || first.Failed != "20261212_703" || !reflect.DeepEqual(first.Applied, wantFirst) {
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
	refused, err := run()
	if !errors.Is(err, migration.ErrDeclarationRefused) || refused.Failed != versions[2].ID || !reflect.DeepEqual(refused.Skipped, wantFirst) {
		t.Fatalf("retry without fresh consent: %+v, %v", refused, err)
	}
	second, err := run(versions[2].ID)
	if err != nil || !reflect.DeepEqual(second.Skipped, wantFirst) ||
		!reflect.DeepEqual(second.Applied, []string{"20261212_703"}) {
		t.Fatalf("second run: %+v, %v", second, err)
	}
	third, err := run()
	if err != nil || len(third.Applied) != 0 ||
		!reflect.DeepEqual(third.Skipped, []string{"20261212_701", "20261212_702", "20261212_703"}) {
		t.Fatalf("third run: %+v, %v", third, err)
	}

	wrong := physical.SchemaSnapshot{Database: instance.Definition}
	checked, err := migration.ApplyDeclaredSequence(ctx, db, dsn, physicalName, migration.DeclaredRun{Declarations: versions, Desired: wrong})
	if err == nil || checked.Failed != "" || len(checked.Skipped) != 3 {
		t.Fatalf("schema mismatch after confirmed commits: %+v, %v", checked, err)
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
	diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderPostgres)
	if err != nil || len(diff.Changes) != 0 || len(diff.Undeclared) != 0 || len(diff.Unresolved) != 0 {
		t.Fatalf("the resumed run did not reach the expected application schema: %+v, %v", diff, err)
	}

	// A pending version must not run before detecting an undeclared later row.
	pending := version("20261212_700", "", migration.StepSchema, "CREATE TABLE public.unexpected(id bigint)")
	incomplete := []migration.Definition{pending, versions[0], versions[1]}
	rejected, err := migration.ApplyDeclaredSequence(ctx, db, dsn, physicalName, migration.DeclaredRun{Declarations: incomplete, Desired: desired})
	if !errors.Is(err, migration.ErrDeclarationRefused) || len(rejected.Applied) != 0 {
		t.Fatalf("undeclared history: %+v, %v", rejected, err)
	}
	var untouched bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.unexpected') IS NULL AND count(*)=3 FROM public.tei_migration_history").Scan(&untouched); err != nil || !untouched {
		t.Fatalf("wrote before checking the entire history: %v", err)
	}
}

func TestDeclaredConcurrentApplyObservesCommittedVersionUnderLock(t *testing.T) {
	db, dsn := historyTestDBWithDSN(t)
	physicalName := currentDatabaseName(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	const gate int64 = 71548572
	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", gate); err != nil {
		t.Fatal(err)
	}
	definition := migration.Definition{
		ID: "20261212_704", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres,
			Source:   fmt.Sprintf("SELECT pg_advisory_xact_lock(%d); CREATE TABLE public.concurrent_probe(id bigint); INSERT INTO public.concurrent_probe VALUES (1)", gate),
		}}},
	}
	apply := func(pool *sql.DB, version migration.Definition) error {
		return migration.ApplyDeclaredStepsInLockedTransaction(ctx, version, []migration.Definition{version}, pool, dsn, physicalName, migration.DeclaredApplyPolicy{})
	}
	start := func(name string) <-chan error {
		t.Helper()
		config, err := pgx.ParseConfig(dsn)
		if err != nil {
			t.Fatal("parse the disposable connection")
		}
		config.RuntimeParams["application_name"] = name
		pool := stdlib.OpenDB(*config)
		t.Cleanup(func() { pool.Close() })
		result := make(chan error, 1)
		go func() { result <- apply(pool, definition) }()
		return result
	}
	waitForQuery := func(name, prefix string) {
		t.Helper()
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		for {
			var seen bool
			err := db.QueryRowContext(ctx, `SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE datname=current_database() AND application_name=$1 AND strpos(query,$2)=1
			)`, name, prefix).Scan(&seen)
			if err != nil {
				t.Fatal(err)
			}
			if seen {
				return
			}
			select {
			case <-deadline.C:
				t.Fatalf("%s never attempted %s", name, prefix)
			case <-time.After(15 * time.Millisecond):
			}
		}
	}

	first := start("tei-sequence-first")
	waitForQuery("tei-sequence-first", "SELECT pg_advisory_xact_lock(")
	second := start("tei-sequence-second")
	waitForQuery("tei-sequence-second", "SELECT pg_try_advisory_xact_lock(")
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatalf("first apply: %v", err)
	}
	var already *migration.DeclarationAlreadyAppliedError
	if err := <-second; !errors.As(err, &already) || !errors.Is(err, migration.ErrDeclarationRefused) || already.Entry.ID != definition.ID || already.Entry.AppliedChecksum == "" {
		t.Fatalf("the second apply did not see a matching committed version: %v", err)
	}
	var once bool
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*)=1 FROM public.concurrent_probe)
		AND (SELECT count(*)=1 FROM public.tei_migration_history WHERE id=$1 AND state='applied')`, definition.ID).Scan(&once); err != nil || !once {
		t.Fatalf("expected one execution and one successful history entry: %v", err)
	}

	for _, identity := range []string{"", "different-server"} {
		if _, err := db.ExecContext(ctx, "UPDATE public.tei_migration_history SET server_identity=$1", identity); err != nil {
			t.Fatal(err)
		}
		if err := apply(db, definition); err == nil || errors.As(err, &already) {
			t.Fatalf("an unconfirmed server was treated as a skip: %v", err)
		}
	}
}
