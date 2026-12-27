package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// -exclusive replaces the names only in a run that starts from an empty
// database, and the history says so (ADR-0049, decision 3).
func TestL5MigrateExclusiveOmitsNamesOnlyFromAnEmptyDatabase(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	const first, second, third, fourth = l5MigrationID, "20261211_002", "20261211_003", "20261211_004"
	ws := l5SQLiteWorkspace(t)
	versions := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteMigration(t, versions, first, `CREATE TABLE orders (id TEXT PRIMARY KEY); DELETE FROM orders;`)
	l5WriteMigration(t, versions, second, `DELETE FROM orders;`)
	l5WriteMigration(t, versions, third, `CREATE TABLE note (id TEXT);`)
	l5WriteMigration(t, versions, fourth, `DROP TABLE note;`)
	binary := l5Build(t, ws)

	open := func(t *testing.T, statements ...string) (string, *sql.DB) {
		t.Helper()
		dsn := filepath.Join(t.TempDir(), "exclusive.db")
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		return dsn, db
	}
	text := func(t *testing.T, db *sql.DB, query string) string {
		t.Helper()
		var out string
		if err := db.QueryRow(query).Scan(&out); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return out
	}
	// One "version exclusive consent_omitted" for each row, ? for unknown.
	history := func(t *testing.T, db *sql.DB) string {
		t.Helper()
		return text(t, db, `SELECT coalesce(group_concat(substr(version, -1) || coalesce(exclusive, '?') || coalesce(consent_omitted, '?'), ' '), '') FROM (SELECT * FROM tei_migration_history ORDER BY version)`)
	}
	columns := func(t *testing.T, db *sql.DB) string {
		t.Helper()
		return text(t, db, `SELECT group_concat(name) FROM pragma_table_info('tei_migration_history')`)
	}
	refused := func(t *testing.T, dsn, want string, args ...string) {
		t.Helper()
		if out, err := l5Run(t, binary, dsn, append([]string{"migrate"}, args...)...); err == nil || !strings.Contains(out, want) {
			t.Fatalf("migrate %v: want a refusal that says %q: %v, %s", args, want, err, out)
		}
	}
	applied := func(t *testing.T, dsn string, args ...string) {
		t.Helper()
		if out, err := l5Run(t, binary, dsn, append([]string{"migrate"}, args...)...); err != nil {
			t.Fatalf("migrate %v: %v, %s", args, err, out)
		}
	}
	const (
		oldColumns = "version,checksum,applied_at,tool"
		newColumns = oldColumns + ",exclusive,consent_omitted"
		oldTable   = `CREATE TABLE tei_migration_history (version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL)`
	)
	names := []string{"-allow-destructive", second, "-allow-destructive", fourth}
	// before keeps the database one of these versions left, in an earlier
	// binary's table when old is true.
	before := func(t *testing.T, count string, old bool, statements ...string) (string, *sql.DB) {
		t.Helper()
		dsn, db := open(t)
		applied(t, dsn, names...)
		script := []string{`DELETE FROM tei_migration_history WHERE version > '` + count + `'`}
		if old {
			script = append(script, `ALTER TABLE tei_migration_history DROP COLUMN exclusive`, `ALTER TABLE tei_migration_history DROP COLUMN consent_omitted`)
		}
		for _, statement := range append(script, statements...) {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		return dsn, db
	}

	t.Run("declared, from an empty database", func(t *testing.T) {
		dsn, db := open(t)
		applied(t, dsn, "-exclusive")
		if got := history(t, db); got != "110 211 310 411" {
			t.Fatalf("history = %s", got)
		}
	})
	t.Run("declared, and one version named", func(t *testing.T) {
		dsn, db := open(t)
		applied(t, dsn, "-exclusive", "-allow-destructive", second)
		if got := history(t, db); got != "110 210 310 411" {
			t.Fatalf("history = %s", got)
		}
	})
	t.Run("not declared", func(t *testing.T) {
		dsn, db := open(t)
		refused(t, dsn, "-allow-destructive "+second)
		refused(t, dsn, "-allow-destructive "+second, "-exclusive=false")
		if got := text(t, db, `SELECT count(*) FROM sqlite_master`); got != "0" {
			t.Fatalf("the refused run left %s object(s)", got)
		}
		applied(t, dsn, names...)
		if got := history(t, db); got != "100 200 300 400" {
			t.Fatalf("history = %s", got)
		}
	})
	t.Run("declared, on a table without history", func(t *testing.T) {
		dsn, _ := open(t, `CREATE TABLE legacy (id TEXT)`)
		refused(t, dsn, "legacy", "-exclusive")
	})
	t.Run("declared, after a version is committed", func(t *testing.T) {
		dsn, db := before(t, first, true, `INSERT INTO orders VALUES ('o1')`)
		refused(t, dsn, "only in a run that starts from an empty database", "-exclusive")
		if got := columns(t, db); got != oldColumns {
			t.Fatalf("the refused run changed the history table: %s", got)
		}
		if got := text(t, db, `SELECT group_concat(id) FROM orders`); got != "o1" {
			t.Fatalf("orders = %s", got)
		}
		// Named, the declaration is recorded and omits nothing.
		applied(t, dsn, append([]string{"-exclusive"}, names...)...)
		if got := history(t, db); got != "1?? 210 310 410" {
			t.Fatalf("history = %s", got)
		}
	})
	t.Run("an earlier binary's table, and the first version to apply fails", func(t *testing.T) {
		dsn, db := before(t, second, true, `CREATE TABLE note (id TEXT)`)
		old := text(t, db, `SELECT group_concat(version || checksum || applied_at || tool) FROM tei_migration_history`)
		refused(t, dsn, "already exists", "-allow-destructive", fourth)
		if got := columns(t, db); got != oldColumns {
			t.Fatalf("the failed version changed the history table: %s", got)
		}
		if _, err := db.Exec(`DROP TABLE note`); err != nil {
			t.Fatal(err)
		}
		applied(t, dsn, "-allow-destructive", fourth)
		if got := columns(t, db); got != newColumns {
			t.Fatalf("columns = %s", got)
		}
		if got := history(t, db); got != "1?? 2?? 300 400" {
			t.Fatalf("history = %s", got)
		}
		if got := text(t, db, `SELECT group_concat(version || checksum || applied_at || tool) FROM tei_migration_history WHERE version <= '`+second+`'`); got != old {
			t.Fatalf("the earlier rows changed:\n%s\nwas\n%s", got, old)
		}
	})
	// The first version failed, so only an empty history table is there.
	for name, table := range map[string]string{"a new": strings.Replace(oldTable, ")", ", exclusive INTEGER, consent_omitted INTEGER)", 1), "an earlier binary's": oldTable} {
		t.Run("declared, on "+name+" empty history table", func(t *testing.T) {
			dsn, db := open(t, table)
			applied(t, dsn, "-exclusive")
			if got := history(t, db); got != "110 211 310 411" {
				t.Fatalf("history = %s", got)
			}
		})
	}
}
