package sqlite_test

import (
	"testing"

	"tei/internal/database/providers/sqlite"
)

func TestMigrationStatementsNamesWhatNeedsConsent(t *testing.T) {
	for _, tc := range []struct {
		sql string
		// want has one letter for a statement: a additive, d needs consent.
		want string
	}{
		{`CREATE TABLE t (id TEXT); CREATE INDEX i ON t (id);`, "aa"},
		{`ALTER TABLE t ADD COLUMN c TEXT REFERENCES p ON DELETE CASCADE;`, "a"},
		{`INSERT INTO t VALUES ('DROP TABLE t; it''s text');`, "a"},
		{`INSERT INTO [a;b] SELECT "x;y", ` + "`z;`" + ` FROM t; ANALYZE`, "aa"},
		{`DROP TABLE t`, "d"},
		{`create table u (id); drop table t;`, "ad"},
		{`ALTER TABLE t DROP COLUMN c;`, "d"},
		{`ALTER TABLE t RENAME TO u;`, "d"},
		{`UPDATE t SET c = 1; DELETE FROM t;`, "dd"},
		{`INSERT OR REPLACE INTO t VALUES (1); REPLACE INTO t VALUES (1);`, "dd"},
		{`INSERT INTO t VALUES (1) ON CONFLICT DO UPDATE SET c = 1;`, "d"},
		{`CREATE TABLE t (id UNIQUE ON CONFLICT REPLACE);`, "d"},
		{`WITH x AS (SELECT 1) DELETE FROM t; PRAGMA writable_schema = 1;`, "dd"},
		// SQLite ends a line comment at a line feed only and does not nest a block
		// comment. Read otherwise, each of these would hide its DROP.
		{"-- \r/*\nDROP TABLE t; --*/", "d"},
		{`/* /* */ DROP TABLE t; -- */`, "d"},
		{`CREATE TRIGGER g AFTER INSERT ON t BEGIN UPDATE t SET c = CASE WHEN 1 THEN 2 END; DELETE FROM u; END; DROP TABLE t;`, "dd"},
		{`CREATE TEMP TRIGGER g AFTER INSERT ON t BEGIN DELETE FROM t; END; INSERT INTO t VALUES (1);`, "da"},
		{`CREATE UNIQUE INDEX i ON t (id); CREATE TEMP TABLE u (id); CREATE VIEW v AS SELECT 1;`, "aaa"},
		{`CREATE VIRTUAL TABLE t USING fts5(a);`, "d"},
		// SQLite reads a byte order mark between words as space.
		{"INSERT OR \ufeffREPLACE INTO t VALUES (1); \ufeffDROP TABLE t;", "dd"},
		{`-- nothing`, ""},
	} {
		statements, err := sqlite.MigrationStatements(tc.sql)
		if err != nil {
			t.Errorf("%s: %v", tc.sql, err)
			continue
		}
		got := ""
		for _, one := range statements {
			if one.Reason == "" {
				got += "a"
			} else {
				got += "d"
			}
		}
		if got != tc.want {
			t.Errorf("%s\n got %q, want %q", tc.sql, got, tc.want)
		}
	}
	for _, sql := range []string{`DROP TABLE t; COMMIT;`, `end;`, `SAVEPOINT s`, "INSERT INTO t VALUES (1); \ufeffCOMMIT;", "INSERT INTO t VALUES (1); \vCOMMIT;", `SELECT 'open`, `INSERT INTO t VALUES (1); /* c */ attach 'o.db' AS o;`} {
		if _, err := sqlite.MigrationStatements(sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}
}
