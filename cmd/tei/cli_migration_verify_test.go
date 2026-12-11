package main

import (
	"fmt"
	"strings"
	"testing"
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
