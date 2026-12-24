package migration_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/syntax"
)

// The three outcomes a verify step can produce are checked separately against
// a real PostgreSQL, in a database this test creates and drops: the check
// failing, the attempt being cancelled, and the apply succeeding. In each case
// the history row is read from the database itself, not from the call's
// report, so "the version was recorded" is an observation rather than a claim.
//
// The violation-rows declaration is written from the grammar on purpose: the
// expected answer is "a returned row is a violation", not a comparison against
// a count the test would have to guess.

// violationProbeSetup creates the table the probe query reads and returns the
// connection the test observes with.
func violationProbeSetup(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS public.violation_probe (id text PRIMARY KEY, note text)`); err != nil {
		t.Fatalf("create probe table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DROP TABLE IF EXISTS public.violation_probe`) })
}

// violationDefinition parses one declaration so the test exercises the grammar
// the CLI reads, not a hand-built Definition.
func violationDefinition(t *testing.T, id string) migration.Definition {
	t.Helper()
	src := `migration ` + id + ` {
    database sales_core
    recovery forward-fix
    verify sql postgres violations {
        SELECT id FROM public.violation_probe WHERE note IS NULL
    }
}`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse the declaration: %v", err)
	}
	return definition
}

// basedOnNow states the schema the database holds now, as plan-migration does.
func basedOnNow(t *testing.T, db *sql.DB, definition migration.Definition) migration.Definition {
	t.Helper()
	fingerprint, err := migration.ObservationFingerprintFromDatabase(t.Context(), db,
		environment.DatabaseInstance{Definition: definition.Database, Provider: environment.ProviderPostgres})
	if err != nil {
		t.Fatal(err)
	}
	definition.BasedOnActualFingerprint = fingerprint
	return definition
}

// recordedVersions reads the applied versions from the database.
func recordedVersions(t *testing.T, ctx context.Context, db *sql.DB) []string {
	t.Helper()
	history, err := migration.ReadHistoryFromDatabase(ctx, db, "sales_core")
	if err != nil {
		t.Fatalf("read the history: %v", err)
	}
	var ids []string
	for _, entry := range history.Entries {
		ids = append(ids, entry.ID)
	}
	return ids
}

// currentDatabaseName reads the physical database name the connection
// reached. The apply path compares it with what the caller names, so a test
// against a throwaway database names that database rather than the logical
// definition the declaration carries.
func currentDatabaseName(t *testing.T, db *sql.DB) string {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT current_database()`).Scan(&name); err != nil {
		t.Fatalf("read current_database(): %v", err)
	}
	return name
}

// A returned row is the violation: the apply fails and no history row is
// written. This is the "check failing" case.
func TestViolationRowsVerifyStepFailsWithoutRecordingHistory(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	violationProbeSetup(t, db)
	ctx := context.Background()

	if _, err := db.Exec(`INSERT INTO public.violation_probe (id, note) VALUES ('v1', NULL)`); err != nil {
		t.Fatalf("seed the violation: %v", err)
	}
	definition := basedOnNow(t, db, violationDefinition(t, "20261212_101"))
	err := migration.ApplyDeclaredStepsInLockedTransaction(ctx, definition, []migration.Definition{definition}, db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
	if err == nil {
		t.Fatal("a verify step that returned a violation row applied successfully")
	}
	if !strings.Contains(err.Error(), "violation") {
		t.Fatalf("the refusal does not say the check returned a violation: %v", err)
	}
	if ids := recordedVersions(t, ctx, db); len(ids) != 0 {
		t.Fatalf("history recorded %v after a failed check, want none", ids)
	}
}

// With no offending row the declaration holds, the version applies, and the
// history row is written exactly once.
func TestViolationRowsVerifyStepRecordsHistoryWhenClean(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	violationProbeSetup(t, db)
	ctx := context.Background()

	if _, err := db.Exec(`INSERT INTO public.violation_probe (id, note) VALUES ('v1', 'filled')`); err != nil {
		t.Fatalf("seed the clean row: %v", err)
	}
	definition := basedOnNow(t, db, violationDefinition(t, "20261212_102"))
	if err := migration.ApplyDeclaredStepsInLockedTransaction(ctx, definition, []migration.Definition{definition}, db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{}); err != nil {
		t.Fatalf("a clean violations check refused the apply: %v", err)
	}
	ids := recordedVersions(t, ctx, db)
	if len(ids) != 1 || ids[0] != "20261212_102" {
		t.Fatalf("history recorded %v, want one row for 20261212_102", ids)
	}
}

// A cancelled attempt records nothing: the cancellation is a "the attempt did
// not run" answer, not a failed check that could be mistaken for a verdict on
// the declaration.
func TestCancelledViolationCheckRecordsNothing(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	violationProbeSetup(t, db)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	definition := basedOnNow(t, db, violationDefinition(t, "20261212_103"))
	err := migration.ApplyDeclaredStepsInLockedTransaction(cancelled, definition, []migration.Definition{definition}, db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
	if err == nil {
		t.Fatal("a cancelled apply succeeded")
	}
	if ids := recordedVersions(t, context.Background(), db); len(ids) != 0 {
		t.Fatalf("history recorded %v after a cancelled attempt, want none", ids)
	}
}
