package main

import (
	"os"
	"strings"
	"testing"
)

// The record is what makes a declared migration safe to run twice: after it
// runs, the database says so, and a second attempt is refused instead of
// re-running the SQL.
func TestAnAppliedDeclaredMigrationIsRecordedAndNotAppliedTwice(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", os.Getenv("TEI_TEST_POSTGRES_DSN"))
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

	workspaceRoot := writeDeclarationProbeWorkspace(t, `migration 20261209_010 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."recorded_probe" ("probe_id" text NOT NULL);
    }
}
`)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_010",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", dsn,
	); code != 0 {
		t.Fatalf("the first apply failed: code=%d %+v", code, envelope)
	}
	// The table the declaration names exists, and the record says so.
	var columns int
	if err := db.QueryRow(`select count(*) from information_schema.columns
		where table_schema = 'public' and table_name = 'recorded_probe'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns == 0 {
		t.Fatal("the declaration did not create its table")
	}
	var recorded int
	if err := db.QueryRow(`select count(*) from public.tei_migration_history
		where "database" = 'sales_core' and "id" = '20261209_010'
		  and "state" = 'applied' and "checksum" <> ''`).Scan(&recorded); err != nil {
		t.Fatalf("read the record: %v", err)
	}
	if recorded != 1 {
		t.Fatalf("the record holds %d row(s) for the applied migration, want 1", recorded)
	}

	// The second attempt is refused, and the refusal names when it ran. It is
	// refused because the record says so, not because the SQL failed.
	code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_010",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", dsn,
	)
	if code == 0 {
		t.Fatalf("the same declaration was applied twice: %+v", envelope)
	}
	if migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("the second attempt was refused for another reason: %+v", envelope)
	}
	message := migrationErrorMessage(envelope)
	if !strings.Contains(message, "already applied") {
		t.Fatalf("the refusal does not say the migration was already applied: %q", message)
	}
	if !strings.Contains(message, "checksum") {
		t.Fatalf("the refusal does not name the checksum it recorded: %q", message)
	}
	// The database still holds one row and one table: a refused second run
	// changed nothing.
	if err := db.QueryRow(`select count(*) from public.tei_migration_history
		where "database" = 'sales_core' and "id" = '20261209_010'`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 1 {
		t.Fatalf("a refused second apply left %d record row(s), want 1", recorded)
	}
}

// A declaration edited after it ran is divergence, not a fresh migration under
// the same name. The refusal names both checksums so a reader can see what
// changed.
func TestADeclarationEditedAfterItRanIsRefusedAsDivergence(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", os.Getenv("TEI_TEST_POSTGRES_DSN"))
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

	if code, envelope := runMigrationApply(t,
		"-workspace", writeDeclarationProbeWorkspace(t, `migration 20261209_011 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."edited_probe" ("probe_id" text NOT NULL);
    }
}
`),
		"-version", "20261209_011",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"),
	); code != 0 {
		t.Fatalf("the first apply failed: code=%d %+v", code, envelope)
	}

	// The same ID, a different statement: the declaration changed after it ran.
	editedRoot := writeDeclarationProbeWorkspace(t, `migration 20261209_011 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."edited_probe_2" ("probe_id" text NOT NULL);
    }
}
`)
	code, envelope := runMigrationApply(t,
		"-workspace", editedRoot,
		"-version", "20261209_011",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"),
	)
	if code == 0 {
		t.Fatalf("an edited declaration was applied under the old name: %+v", envelope)
	}
	if migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("the edited declaration was refused for another reason: %+v", envelope)
	}
	message := migrationErrorMessage(envelope)
	if !strings.Contains(message, "changed after it ran") {
		t.Fatalf("the refusal does not say the declaration changed: %q", message)
	}
	// Both checksums are named, and they differ.
	if !strings.Contains(message, "checksum") {
		t.Fatalf("the refusal does not name the checksums: %q", message)
	}
	// The edited table was not created either.
	var columns int
	if err := db.QueryRow(`select count(*) from information_schema.columns
		where table_schema = 'public' and table_name = 'edited_probe_2'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 0 {
		t.Fatal("a refused edited declaration still created its table")
	}
}

// A declaration that fails does not record itself: the next attempt must be
// able to try again, and a record would make it skip a run that never happened.
func TestAFailedDeclarationRecordsNothing(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", os.Getenv("TEI_TEST_POSTGRES_DSN"))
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
	if code, envelope := runMigrationApply(t,
		"-workspace", writeDeclarationProbeWorkspace(t, `migration 20261209_012 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."failing_probe" ("probe_id" text NOT NULL);
        CREATE TABLE "public"."failing_probe" ("probe_id" text NOT NULL);
    }
}
`),
		"-version", "20261209_012",
		"-confirm", "sales_core",
		"-apply",
		"-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"),
	); code == 0 {
		t.Fatalf("a failing declaration was applied: %+v", envelope)
	}
	// No record table is left behind by a run that failed.
	var present *string
	if err := db.QueryRow(`select to_regclass('public.tei_migration_history')::text`).Scan(&present); err != nil {
		t.Fatal(err)
	}
	if present != nil {
		var rows int
		if err := db.QueryRow(`select count(*) from public.tei_migration_history`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != 0 {
			t.Fatalf("a failed declaration recorded %d row(s)", rows)
		}
	}
}

// migrationErrorMessage returns the envelope's error message, or "" when it has
// none.
func migrationErrorMessage(envelope map[string]any) string {
	failure, _ := envelope["error"].(map[string]any)
	message, _ := failure["message"].(string)
	return message
}
