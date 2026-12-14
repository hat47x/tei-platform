package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The declaration a person maintains is applied by the CLI, not only a plan
// file. The expected end state comes from the declaration's SQL and is checked
// against the database afterwards.
func TestTheDeclaredMigrationIsAppliedFromTheWorkspace(t *testing.T) {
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

	// A declaration written by the test, so the expectation is this test's and
	// not something the product produced.
	const declaration = `migration 20261209_001 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."declared_probe" (
            "probe_id" text NOT NULL
        );
    }
}
`
	workspaceRoot := writeDeclarationProbeWorkspace(t, declaration)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")

	// A report-only run says what it would run and changes nothing.
	code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_001",
	)
	if code != 0 {
		t.Fatalf("the declared report failed: code=%d envelope=%+v", code, envelope)
	}
	result, _ := envelope["result"].(map[string]any)
	if applied, _ := result["applied"].(bool); applied {
		t.Fatal("a report-only run claimed to have applied the declaration")
	}

	// Applying the declaration creates the table its SQL names.
	code, envelope = runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_001",

		"-apply",
		"-dsn", dsn,
	)
	if code != 0 {
		t.Fatalf("the declared apply failed: code=%d envelope=%+v", code, envelope)
	}
	result, _ = envelope["result"].(map[string]any)
	if applied, _ := result["applied"].(bool); !applied {
		t.Fatal("the command did not report that it applied the declaration")
	}
	var columns int
	if err := db.QueryRow(`select count(*) from information_schema.columns
		where table_schema = 'public' and table_name = 'declared_probe'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns == 0 {
		t.Fatal("the declaration says it creates table declared_probe; the database holds no such column")
	}
}

// A declaration whose statement fails leaves nothing behind: the whole
// declaration lands in one transaction or none of it does.
func TestADeclaredMigrationThatFailsChangesNothing(t *testing.T) {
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

	// The first statement is valid and the second is not: if the declaration
	// were applied statement by statement, the first table would survive a
	// failure of the second.
	const declaration = `migration 20261209_002 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."tx_probe" ("probe_id" text NOT NULL);
        CREATE TABLE "public"."tx_probe" ("probe_id" text NOT NULL);
    }
}
`
	workspaceRoot := writeDeclarationProbeWorkspace(t, declaration)
	code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_002",

		"-apply",
	)
	if code == 0 {
		t.Fatalf("a declaration whose second statement fails was applied: %+v", envelope)
	}
	// Nothing from the declaration is in the database.
	var tables int
	if err := db.QueryRow(`select count(*) from information_schema.tables
		where table_schema = 'public' and table_name = 'tx_probe'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatal("a failed declaration left its first statement applied")
	}
}

// A declared migration is guarded like a plan: the database has to be the one
// -confirm names, and a destructive declaration needs -allow-destructive.
func TestDeclaredMigrationRefusals(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	workspaceRoot := writeDeclarationProbeWorkspace(t, `migration 20261209_003 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."refuse_probe" ("probe_id" text NOT NULL);
    }
}
`)
	// The version's database decides the target now: the resolver picks the
	// connection from the environment that instances the definition the
	// declaration names. The probe declares sales_core only, so the
	// wrong-database case is covered by the two-instance refusal in the
	// resolver tests.
	// A version the Workspace does not declare.
	code, envelope := runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "no_such_migration",
	)
	if code == 0 || migrationErrorCode(envelope) != resultCodeInputLoadFailed {
		t.Fatalf("an undeclared version was not reported: %+v", envelope)
	}

	// A destructive declaration is refused unless this execution names the
	// version. The refusal happens with the database open, because the
	// exception — starting from an empty database — can only be granted by
	// looking at the database; this target holds a table, so it is not empty
	// and the naming is required (ADR-0049, decision 3).
	destructiveRoot := writeDeclarationProbeWorkspace(t, `migration 20261209_004 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        DROP TABLE "public"."refuse_probe";
    }
}
`)
	probe := realMigrationApplyDatabase(t)
	if _, err := probe.Exec(`create table if not exists "public"."held_probe" ("probe_id" text)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = probe.Exec(`drop table if exists "public"."held_probe"`) })
	code, envelope = runMigrationApply(t,
		"-workspace", destructiveRoot,
		"-version", "20261209_004",

		"-apply",
	)
	if code == 0 || migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("a destructive declaration was not refused: %+v", envelope)
	}
	if message := migrationErrorMessage(envelope); !strings.Contains(message, "20261209_004") || !strings.Contains(message, "DROP") {
		t.Fatalf("the refusal does not name the version and the statement: %q", message)
	}

	// -plan and -workspace are exclusive: a caller never wonders which ran.
	code, envelope = runMigrationApply(t,
		"-workspace", workspaceRoot,
		"-version", "20261209_003",
		"-plan", "some.json",
	)
	if code != 2 || migrationErrorCode(envelope) != resultCodeInvalidArgument {
		t.Fatalf("both inputs were accepted: code=%d %+v", code, envelope)
	}
	// -workspace without -version is an argument problem.
	code, envelope = runMigrationApply(t,
		"-workspace", workspaceRoot,
	)
	if code != 2 || migrationErrorCode(envelope) != resultCodeInvalidArgument {
		t.Fatalf("-workspace without -version was accepted: code=%d %+v", code, envelope)
	}
}

// writeDeclarationProbeWorkspace writes one declaration into a Workspace with
// the database unit a migration hangs off.
func writeDeclarationProbeWorkspace(t *testing.T, declaration string) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "tei.workspace.yaml"),
		"workspace: declared_apply_probe\nformatVersion: 1\nsources:\n  - plugins\n  - bundles\n  - databases\n  - environments\n")
	write(filepath.Join(root, "databases", "sales-core", "database.tei"),
		"database sales_core {\n    kind relational\n    ownership managed-here\n}\n")
	write(filepath.Join(root, "environments", "development", "environment.tei"),
		"environment development {\n    bundle tei.reference.providers ^1\n    database-instance sales_core.dev {\n        definition sales_core\n        provider postgres\n    }\n\n    resource secret database-credential -> development.sales_core.migration_credential inject environment \"TEI_PROBE_CREDENTIAL\" refresh live\n}\n")
	shipped := filepath.Join("..", "..", "reference", "workspace")
	for _, dir := range []string{"plugins", "bundles"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(shipped, dir))); err != nil {
			t.Fatalf("copy the shipped %s: %v", dir, err)
		}
	}
	// The migration directory name is what the loader lists; the declaration's
	// own ID is what -version names.
	id := declarationMigrationID(t, declaration)
	write(filepath.Join(root, "databases", "sales-core", "migrations", id, "migration.tei"), declaration)
	return root
}

// declarationMigrationID reads the ID out of the declaration text.
func declarationMigrationID(t *testing.T, declaration string) string {
	t.Helper()
	const marker = "migration "
	index := strings.Index(declaration, marker)
	if index < 0 {
		t.Fatal("the declaration carries no migration ID")
	}
	rest := declaration[index+len(marker):]
	end := strings.IndexAny(rest, " \n{")
	if end < 0 {
		t.Fatal("the declaration's ID is not terminated")
	}
	return rest[:end]
}

func TestDeclaredInvalidCredentialIsPrivate(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", "postgres://hidden_marker:private_marker@127.0.0.1:badport/target")
	root := writeDeclarationProbeWorkspace(t, `migration 20261211_003 {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE public.credential_probe(id integer);
    }
}
`)
	code, env := runMigrationApply(t, "-workspace", root, "-version", "20261211_003", "-apply")
	msg := migrationErrorMessage(env)
	if code == 0 || migrationErrorCode(env) != resultCodeMigrationApplyFailed || strings.Contains(msg, "marker") || !strings.Contains(msg, "connect") {
		t.Fatal("invalid credential must fail at connection without exposing user or password")
	}
}
