package main

import (
	"os"
	"strings"
	"testing"
)

// A destructive version applied from an empty database — no history and no
// table — does not require the version to be named: nothing pre-existed the
// run, so the statements cannot destroy anything that was there before
// (ADR-0049, decision 3).
//
// The database is checked, not assumed: the same declaration on a database
// that holds a table IS refused, which its own test covers.
func TestADestructiveVersionFromAnEmptyDatabaseNeedsNoNaming(t *testing.T) {
	db := realMigrationApplyDatabase(t)
	if _, err := db.Exec(`drop schema public cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create schema public`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop schema public cascade`)
		_, _ = db.Exec(`create schema public`)
	})

	// The version both creates a table and drops it: destructive by kind, and
	// harmless on an empty database.
	declaration := `migration 20261209_050 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."scratch_probe" ("probe_id" text NOT NULL);
        DROP TABLE "public"."scratch_probe";
    }
}
`
	workspaceRoot := writeDeclarationProbeWorkspace(t, declaration)
	code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_050",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"),
	)
	if code != 0 {
		t.Fatalf("a destructive version on an empty database was refused: %+v", envelope)
	}
	// The version's own effect holds: the scratch table it dropped is gone,
	// and the record says the version ran.
	var tables int
	if err := db.QueryRow(`select count(*) from pg_tables
		where schemaname = 'public' and tablename = 'scratch_probe'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatal("the version's DROP did not run: the table it dropped is still there")
	}
	var recorded int
	if err := db.QueryRow(`select count(*) from public.tei_migration_history
		where "database" = 'sales_core' and "id" = '20261209_050'`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 1 {
		t.Fatalf("the record holds %d row(s) for the version, want 1", recorded)
	}

	// The same version on the now non-empty database is refused without the
	// naming: the database no longer is empty, and the version drops a table.
	code, envelope = runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_050",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"),
	)
	if code == 0 {
		t.Fatal("the same version was applied twice")
	}
	if migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("the second attempt was refused for another reason: %+v", envelope)
	}
	// The already-applied check answers before the naming gate, so the message
	// is about the record, not about naming — the version ran once, and the
	// record is what proves it.
	if message := migrationErrorMessage(envelope); !strings.Contains(message, "already applied") {
		t.Fatalf("the second attempt's refusal does not say the version was already applied: %q", message)
	}
}
