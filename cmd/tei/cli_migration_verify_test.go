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
			db := newMigrationGuardDB(t)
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
	// The released parent still parses. Its presence in Source cannot replace
	// a successful, matching entry in the history of this database.
	const child = "20261211_201"
	childDir := filepath.Join(root, "databases", "sales-core", "migrations", child)
	if err := os.MkdirAll(childDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(childDir, "migration.tei"), []byte(`migration 20261211_201 {
    database sales_core
    parent 20260826_001
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE public.child_evidence(id integer);
    }
    data sql postgres {
        UPDATE public.orders SET status = 'UNKNOWN' WHERE status IS NULL;
    }
    verify sql postgres expect 0 {
        SELECT COUNT(*) FROM public.orders WHERE status IS NULL;
    }
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	applyChild := func(wantRefusal bool) {
		t.Helper()
		code, env := runMigrationApply(t, "-workspace", root, "-version", child, "-allow-destructive", child, "-apply")
		var exists bool
		if err := db.QueryRow("SELECT to_regclass('public.child_evidence') IS NOT NULL").Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if wantRefusal {
			if code == 0 || exists || migrationErrorCode(env) != resultCodeMigrationScopeRefused || !strings.Contains(migrationErrorMessage(env), version) {
				t.Fatalf("unapplied parent: code=%d child_table=%v error=%s", code, exists, migrationErrorMessage(env))
			}
			return
		}
		if code != 0 || !exists {
			t.Fatalf("matching applied parent: code=%d child_table=%v error=%s", code, exists, migrationErrorMessage(env))
		}
	}
	if _, err := db.Exec("CREATE TABLE public.orders(customer_id integer, status text); INSERT INTO public.orders VALUES(1,NULL)"); err != nil {
		t.Fatal(err)
	}
	applyChild(true)
	var untouched bool
	if err := db.QueryRow("SELECT status IS NULL AND to_regclass('public.tei_migration_history') IS NULL FROM public.orders").Scan(&untouched); err != nil || !untouched {
		t.Fatalf("child changed data or history without its parent: %v", err)
	}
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
	applyChild(false)
	var recorded bool
	if err := db.QueryRow(`SELECT count(*)=2
 AND bool_or(id=$1 AND checksum=$2 AND state='applied')
 AND bool_or(id=$3 AND state='applied')
 AND (SELECT status='UNKNOWN' FROM public.orders)
 AND to_regclass('public.orders_customer_idx') IS NULL
 FROM public.tei_migration_history`, version, entry.Checksum, child).Scan(&recorded); err != nil || !recorded {
		t.Fatalf("expected unchanged parent and one successful child: %v", err)
	}
}
