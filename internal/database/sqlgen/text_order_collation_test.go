package sqlgen_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/database/sqlgen"
	"tei/internal/database/sqlgen/mysql"
	"tei/internal/database/sqlgen/postgres"
	"tei/internal/database/sqlgen/sqlite"
)

// A text key names its collation in the SQL; a non-text key stays untouched.
func TestTextOrderClauseNamesTheCollation(t *testing.T) {
	order := []sqlgen.OrderClause{{Column: "name", Text: true, Desc: true, Nulls: "LAST"}, {Column: "id"}}
	for _, tc := range []struct {
		name    string
		dialect sqlgen.Dialect
		want    string
	}{
		{"postgres", postgres.NewDialect(), `ORDER BY name COLLATE "C" DESC NULLS LAST, id`},
		{"sqlite", sqlite.NewDialect(), `ORDER BY name COLLATE BINARY DESC NULLS LAST, id`},
	} {
		q, err := tc.dialect.Select(context.Background(), sqlgen.SelectOptions{Table: "t", Columns: []string{"id"}, OrderBy: order})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !strings.Contains(q.Statement, tc.want) {
			t.Errorf("%s: %q lacks %q", tc.name, q.Statement, tc.want)
		}
	}
}

// #5800 decides code-point ordering for PostgreSQL and SQLite only; MySQL keeps
// writing the key as is, so a text ordering that worked before still works.
func TestTextOrderClauseLeavesMySQLUnchanged(t *testing.T) {
	q, err := mysql.NewDialect().Select(context.Background(), sqlgen.SelectOptions{
		Table: "t", Columns: []string{"id"}, OrderBy: []sqlgen.OrderClause{{Column: "name", Text: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(q.Statement, "ORDER BY name") {
		t.Fatalf("statement = %q", q.Statement)
	}
}
