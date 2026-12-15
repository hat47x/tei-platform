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

// MySQL has no decided code-point collation, so it refuses rather than order by default.
func TestTextOrderClauseIsRefusedWhereNoCollationIsDecided(t *testing.T) {
	_, err := mysql.NewDialect().Select(context.Background(), sqlgen.SelectOptions{
		Table: "t", Columns: []string{"id"}, OrderBy: []sqlgen.OrderClause{{Column: "name", Text: true}},
	})
	if err == nil {
		t.Fatal("expected a refusal")
	}
}
