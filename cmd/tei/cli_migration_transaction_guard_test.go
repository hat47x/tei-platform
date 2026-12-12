package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/database/migration"
	"tei/internal/environment"
)

func TestMigrationStatementBoundaries(t *testing.T) {
	const pg = environment.ProviderPostgres
	for _, s := range []string{"COMMIT", "END WORK", "ABORT", "BEGIN", "ROLLBACK", "START TRANSACTION", "PREPARE/**/TRANSACTION 'a'", "RELEASE SAVEPOINT s", "SAVEPOINT s", "SELECT 1; /* a /* b */ c */ COMMIT/**/WORK", "SELECT 1; -- comment\rCOMMIT", "SELECT 'open", "SELECT $tag$unfinished"} {
		if _, err := migration.DestructiveStatements(pg, "v", []string{s}); err == nil {
			t.Errorf("must reject %q even with consent", s)
		}
	}
	for _, s := range []string{"ALTER TABLE t ADD a int,DROP COLUMN b", "ALTER TABLE t ADD a int, ALTER b TYPE text", "INSERT INTO t VALUES (1) ON CONFLICT(id) DO/**/UPDATE SET x=1", "CREATE OR REPLACE VIEW v AS SELECT 1", "WITH a AS (DELETE FROM t RETURNING *) SELECT * FROM a"} {
		if found, err := migration.DestructiveStatements(pg, "v", []string{s}); err != nil || len(found) != 1 {
			t.Errorf("missing destructive statement %q: %v", s, err)
		}
	}
	for _, s := range []string{"SELECT 'it''s; COMMIT', $$; END;$$", "SELECT $body$;ROLLBACK;$body$; -- done", "ALTER TABLE t ADD COLUMN \"drop\" text", "INSERT INTO t VALUES ('DO UPDATE') ON CONFLICT DO NOTHING"} {
		if found, err := migration.DestructiveStatements(pg, "v", []string{s}); err != nil || len(found) != 0 {
			t.Errorf("unexpected refusal for %q: %v", s, err)
		}
	}
}

func newMigrationGuardDB(t *testing.T) *sql.DB {
	t.Helper()
	return newNamedMigrationGuardDB(t, fmt.Sprintf("tei_guard_%d", time.Now().UnixNano()))
}

func newNamedMigrationGuardDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	admin := realMigrationApplyDatabase(t)
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE " + name + " WITH (FORCE)") })
	u, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("invalid test connection")
	}
	u.Path = "/" + name
	q := u.Query()
	q.Set("default_transaction_isolation", "repeatable read")
	u.RawQuery = q.Encode()
	t.Setenv("TEI_PROBE_CREDENTIAL", u.String())
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal("cannot open disposable database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("SELECT current_database()").Scan(&actual); err != nil || actual != name {
		t.Fatal("wrong database")
	}
	return db
}

func TestDeclaredMigrationTransactionBoundary(t *testing.T) {
	db := newMigrationGuardDB(t)
	args := func(sqlText string) []string {
		root := writeDeclarationProbeWorkspace(t, "migration 20261211_052 {\n    database sales_core\n    recovery forward-fix\n    schema sql postgres {\n        "+sqlText+"\n    }\n}\n")
		return []string{"-workspace", root, "-version", "20261211_052", "-apply"}
	}
	t.Run("explicit-commit", func(t *testing.T) {
		code, envelope := runMigrationApply(t, append(args("CREATE TABLE public.escaped(id int); COMMIT; SELECT 1/0;"), "-allow-destructive", "20261211_052")...)
		var escaped bool
		if e := db.QueryRow("SELECT to_regclass('public.escaped') IS NOT NULL").Scan(&escaped); e != nil || escaped {
			t.Fatal("authored COMMIT persisted a table outside the migration transaction")
		}
		if code == 0 || !strings.Contains(migrationErrorMessage(envelope), "transaction control") {
			t.Fatal("expected a transaction control refusal")
		}
	})
	t.Run("empty-before-lock", func(t *testing.T) {
		if _, err := db.Exec("DROP TABLE IF EXISTS public.escaped"); err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec("SELECT pg_advisory_xact_lock($1)", migration.HistoryLockKey()); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec("CREATE TABLE public.must_survive(id int)"); err != nil {
			t.Fatal(err)
		}
		input := args("DROP TABLE public.must_survive;")
		done := make(chan struct{})
		var out bytes.Buffer
		go func() { defer close(done); _, _ = runMigrationApplyCommand(input, &out) }()
		deadline := time.Now().Add(4 * time.Second)
		for {
			var waiting bool
			if err := db.QueryRow("SELECT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database() AND query LIKE 'SELECT pg_try_advisory_xact_lock%')").Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("apply did not reach the history lock")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("apply did not finish")
		}
		var survived bool
		if e := db.QueryRow("SELECT to_regclass('public.must_survive') IS NOT NULL").Scan(&survived); e != nil || !survived {
			t.Fatal("stale empty database exception allowed DROP")
		}
		var envelope map[string]any
		if json.Unmarshal(out.Bytes(), &envelope) != nil || migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
			t.Fatal("expected a refusal after the lock was acquired")
		}
	})
}
