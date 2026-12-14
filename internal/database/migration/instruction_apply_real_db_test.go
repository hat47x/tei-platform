package migration_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// A model-first plan ends with an instruction step. Applying it must run the
// schema statements and record the version, and must not treat the prose as a
// step the boundary executes.
func TestAnInstructionStepAppliesAlongsideSchema(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()
	if _, err := db.Exec(`DROP TABLE IF EXISTS public.instruction_probe`); err != nil {
		t.Fatalf("drop the probe table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP TABLE IF EXISTS public.instruction_probe`)
		_, _ = db.Exec(`DROP TABLE IF EXISTS public.` + migration.MigrationHistoryTable)
	})

	definition := migration.Definition{
		ID:       "20261213_020",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{Kind: migration.StepSchema, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres,
				Source:   `CREATE TABLE public.instruction_probe (id text PRIMARY KEY)`,
			}},
			{Kind: migration.StepInstruction, Description: "re-introspect database and compare with desired physical schema"},
		},
	}

	if err := migration.ApplyDeclaredStepsInLockedTransaction(
		ctx, definition, []migration.Definition{definition}, db,
		"", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{}); err != nil {
		t.Fatalf("an instruction step stopped the declared apply: %v", err)
	}

	// The schema statement ran exactly once.
	var tables int
	if err := db.QueryRow(`select count(*) from pg_tables
		where schemaname = 'public' and tablename = 'instruction_probe'`).Scan(&tables); err != nil {
		t.Fatalf("read the probe table: %v", err)
	}
	if tables != 1 {
		t.Fatalf("the probe table is present %d times, want 1", tables)
	}

	// The version is recorded once, and a second apply is refused as already
	// applied rather than re-running the prose as a statement.
	rows := recordedVersionCount(t, db, "20261213_020")
	if rows != 1 {
		t.Fatalf("history holds %d row(s) for the version, want 1", rows)
	}
	again := migration.ApplyDeclaredStepsInLockedTransaction(
		ctx, definition, []migration.Definition{definition}, db,
		"", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
	if again == nil {
		t.Fatal("a second apply of the same version succeeded")
	}
	if !strings.Contains(again.Error(), "already applied") {
		t.Fatalf("the second apply was not refused as already applied: %v", again)
	}
	if got := recordedVersionCount(t, db, "20261213_020"); got != 1 {
		t.Fatalf("history holds %d row(s) after the second apply, want 1", got)
	}
}

// recordedVersionCount reads how many rows the history holds for one version.
func recordedVersionCount(t *testing.T, db *sql.DB, version string) int {
	t.Helper()
	history, err := migration.ReadHistoryFromDatabase(context.Background(), db, "sales_core")
	if err != nil {
		t.Fatalf("read the history: %v", err)
	}
	count := 0
	for _, entry := range history.Entries {
		if entry.ID == version {
			count++
		}
	}
	return count
}
