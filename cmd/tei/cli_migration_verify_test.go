package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/database/migration"
	"tei/internal/workspace"
)

func TestDeclaredVerifyBeforeRecording(t *testing.T) {
	db := newMigrationGuardDB(t)
	for i, tc := range []struct {
		name, expect, query string
		ok                  bool
	}{
		{"known-good", "expect 1", "SELECT count(*) FROM %s", true},
		{"mismatch", "expect 0", "SELECT count(*) FROM %s", false},
		{"empty", "expect 0", "SELECT id FROM %s WHERE false", false},
		{"two-rows", "expect 1", "SELECT id FROM %s UNION ALL SELECT 1", false},
		{"two-columns", "expect 1", "SELECT id,id FROM %s", false},
		{"null", "expect 0", "SELECT NULL::bigint FROM %s", false},
		{"missing-expect", "", "SELECT count(*) FROM %s", false},
		{"two-statements", "expect 1", "SELECT 0; SELECT count(*) FROM %s", false},
		{"write-returning", "expect 1", "DELETE FROM %s RETURNING id", false},
		{"write-cte", "expect 1", "WITH removed AS (DELETE FROM %s RETURNING id) SELECT count(*) FROM removed", false},
		{"text", "expect 1", "SELECT '1'::text FROM %s", false},
		{"integer", "expect 1", "SELECT id FROM %s", true},
		{"zero", "expect 0", "SELECT count(*) FROM %s WHERE false", true},
		{"match", "expect 1", "WITH counts AS (SELECT count(*) AS n FROM %s) SELECT n FROM counts", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			version := fmt.Sprintf("20261211_%03d", 100+i)
			table := fmt.Sprintf("public.verify_probe_%d", i)
			source := fmt.Sprintf(`migration %s {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE %s(id integer);
        INSERT INTO %s VALUES (1);
    }
    verify sql postgres %s {
        %s;
    }
}
`, version, table, table, tc.expect, fmt.Sprintf(tc.query, table))
			root := writeDeclarationProbeWorkspace(t, source)
			args := []string{"-workspace", root, "-version", version, "-allow-destructive", version}
			code, envelope := runMigrationApply(t, append(args, "-apply")...)
			var exists, hasHistory bool
			if err := db.QueryRow("SELECT to_regclass($1) IS NOT NULL, to_regclass('public.tei_migration_history') IS NOT NULL", table).Scan(&exists, &hasHistory); err != nil {
				t.Fatal(err)
			}
			var records int
			if hasHistory {
				if err := db.QueryRow("SELECT count(*) FROM public.tei_migration_history WHERE id=$1", version).Scan(&records); err != nil {
					t.Fatal(err)
				}
			}
			if tc.ok {
				if code != 0 || !exists || records != 1 {
					t.Fatalf("matching count: code=%d table=%v history=%d", code, exists, records)
				}
				return
			}
			if code == 0 || exists || records != 0 {
				t.Fatalf("invalid verify accepted: code=%d table=%v history=%d", code, exists, records)
			}
			message := migrationErrorMessage(envelope)
			if !strings.Contains(message, "verify") {
				t.Fatalf("wrong failure: %s", message)
			}
			if tc.name == "mismatch" && !strings.Contains(message, "measured 1, expected 0") {
				t.Fatalf("missing measurements: %s", message)
			}
		})
	}
}

func TestDeclaredVerifyPreviewRejectsMissingExpectation(t *testing.T) {
	root := writeDeclarationProbeWorkspace(t, `migration 20261211_099 {
    database sales_core
    recovery forward-fix
    verify sql postgres {
        SELECT COUNT(*) FROM public.orders;
    }
}
`)
	code, envelope := runMigrationApply(t, "-workspace", root, "-version", "20261211_099")
	if code == 0 || !strings.Contains(migrationErrorMessage(envelope), "expect <count>") {
		t.Fatal("preview must explain the missing expectation without executing SQL")
	}
}

// Use the released declaration unchanged. Adding expect to it changes its fingerprint.
func TestDeclaredVerifyLegacyHistory(t *testing.T) {
	db := newMigrationGuardDB(t)
	const version = "20260826_001"
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "workspace", "databases", "sales-core", "migrations", version, "migration.tei"))
	if err != nil {
		t.Fatal(err)
	}
	root := writeDeclarationProbeWorkspace(t, string(raw))
	refuse := func(dir, reason string) {
		t.Helper()
		code, env := runMigrationApply(t, "-workspace", dir, "-version", version, "-allow-destructive", version, "-apply")
		if code == 0 || migrationErrorCode(env) != resultCodeMigrationScopeRefused || !strings.Contains(migrationErrorMessage(env), reason) {
			t.Fatalf("want refusal %q, got %d: %s", reason, code, migrationErrorMessage(env))
		}
	}
	refuse(root, "expect <count>")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	def, ok := declaredMigration(loaded, version)
	if !ok {
		t.Fatal("missing released migration")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("CREATE TABLE public.orders(customer_id integer, status text); INSERT INTO public.orders VALUES(1,NULL)"); err != nil {
		t.Fatal(err)
	}
	// Reproduce the previous executor, which executed verify without comparing its result.
	for _, step := range def.Steps {
		if _, err := tx.Exec(step.SQL.Source); err != nil {
			t.Fatal(err)
		}
	}
	if err := migration.EnsureHistoryTable(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	entry, err := migration.NewAppliedEntry(def.Database, def, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := migration.RecordAppliedMigration(t.Context(), tx, entry); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE public.orders SET status=NULL; DROP INDEX public.orders_customer_idx"); err != nil {
		t.Fatal(err)
	}
	refuse(root, "already applied")
	edited := strings.Replace(string(raw), "verify sql postgres {", "verify sql postgres expect 0 {", 1)
	refuse(writeDeclarationProbeWorkspace(t, edited), "changed after it ran")
	var unchanged bool
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM public.orders WHERE status IS NULL)=1
 AND to_regclass('public.orders_customer_idx') IS NULL
 AND (SELECT count(*) FROM public.tei_migration_history)=1
 AND EXISTS (SELECT 1 FROM public.tei_migration_history WHERE id=$1 AND checksum=$2 AND state='applied')`, version, entry.Checksum).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("legacy data or history changed: %v", err)
	}
}
