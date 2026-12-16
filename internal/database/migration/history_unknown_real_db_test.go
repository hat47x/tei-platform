package migration_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// HIST-01 on a real PostgreSQL: a history row whose applied state does not say
// success or failure is refused both by the read the reconcile path uses and by
// the apply boundary, which must run no SQL and leave the row as it was.
func TestHistoryRowWithUnknownStateIsRefusedOnRealPostgreSQL(t *testing.T) {
	definition := migration.Definition{
		ID: "20261216_001", Database: core.MustCanonicalID("sales_core"), Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.unknown_state_probe (id bigint)",
		}}},
	}
	checksum, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	// The matching checksum is what made an unknown row read as applied; the
	// other ID has no declaration, which must not turn it into an orphan.
	for name, row := range map[string]struct{ id, state string }{
		"unknown":          {definition.ID, "unknown"},
		"empty":            {definition.ID, ""},
		"unrecognized":     {definition.ID, "succeeded"},
		"unknown-other-id": {"20261215_001", "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			db, dsn := historyTestDBWithDSN(t)
			if err := ensureHistoryTableTest(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO public.tei_migration_history
				("database", "id", "state", "checksum", "tool") VALUES ($1, $2, $3, $4, 'native')`,
				"sales_core", row.id, row.state, checksum); err != nil {
				t.Fatal(err)
			}

			history, err := migration.ReadHistoryFromDatabase(t.Context(), db, definition.Database)
			if err != nil || len(history.Entries) != 1 {
				t.Fatalf("read: entries=%d err=%v", len(history.Entries), err)
			}
			got, err := migration.CompareHistory(definition.Database, []migration.Definition{definition}, history)
			if err == nil || !strings.Contains(err.Error(), "unqualified applied state") || len(got.Entries) != 0 {
				t.Fatalf("compare: result=%#v err=%v", got, err)
			}

			err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn,
				currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
			if err == nil || !strings.Contains(err.Error(), "unqualified applied state") {
				t.Fatalf("apply: %v", err)
			}
			var untouched bool
			if err := db.QueryRow(`SELECT to_regclass('public.unknown_state_probe') IS NULL
				AND count(*) = 1 AND bool_and("state" = $1) FROM public.tei_migration_history`, row.state).Scan(&untouched); err != nil || !untouched {
				t.Fatalf("refusal changed the database: untouched=%v err=%v", untouched, err)
			}
		})
	}
}
