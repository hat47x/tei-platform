package postgres_test

import (
	"testing"

	"tei/internal/database/providers/postgres"
)

func TestMigrationStatementsAsksForTheNameOfACreateThatMayRemoveRows(t *testing.T) {
	for sql, named := range map[string]bool{
		`CREATE TABLE t (id text)`:                                                false,
		`CREATE UNLOGGED TABLE t (id text)`:                                       false,
		`CREATE LOCAL TEMPORARY TABLE t (id text)`:                                false,
		`CREATE UNIQUE INDEX i ON t (id)`:                                         false,
		`CREATE MATERIALIZED VIEW v AS SELECT 1`:                                  false,
		`CREATE SEQUENCE s`:                                                       false,
		`CREATE TYPE e AS ENUM ('a')`:                                             false,
		`CREATE SCHEMA s`:                                                         false,
		`CREATE OR REPLACE VIEW v AS SELECT 1`:                                    true,
		`CREATE TRIGGER g AFTER INSERT ON t EXECUTE FUNCTION f()`:                 true,
		`CREATE CONSTRAINT TRIGGER g AFTER INSERT ON t EXECUTE FUNCTION f()`:      true,
		`CREATE EVENT TRIGGER g ON ddl_command_end EXECUTE FUNCTION f()`:          true,
		`CREATE SCHEMA s CREATE TRIGGER g AFTER INSERT ON t EXECUTE FUNCTION f()`: true,
		`CREATE RULE r AS ON INSERT TO t DO ALSO DELETE FROM u`:                   true,
		`CREATE FUNCTION f() RETURNS void LANGUAGE sql AS 'DELETE FROM t'`:        true,
		`CREATE EXTENSION x`:                                                      true,
	} {
		statements, err := postgres.MigrationStatements(sql)
		if err != nil || len(statements) != 1 {
			t.Errorf("%s: %d statement(s), %v", sql, len(statements), err)
			continue
		}
		if got := statements[0].Reason != ""; got != named {
			t.Errorf("%s: needs its name = %v, want %v", sql, got, named)
		}
	}
}
