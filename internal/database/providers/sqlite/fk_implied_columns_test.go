package sqlite_test

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/database/providers/sqlite"
)

// REFERENCES parent without columns means the parent's primary key, in the key's
// own order. SQLite reports the columns as NULL.
func TestForeignKeyWithoutReferencedColumnsMeansThePrimaryKey(t *testing.T) {
	const composite = `CREATE TABLE o(a TEXT, b TEXT, PRIMARY KEY(b, a));`
	for name, tc := range map[string]struct {
		ddl     string
		columns []string
		refusal string
	}{
		"single":             {ddl: `CREATE TABLE o(id TEXT PRIMARY KEY); CREATE TABLE c(o TEXT REFERENCES O)`, columns: []string{"id"}},
		"composite":          {ddl: composite + `CREATE TABLE c(x TEXT, y TEXT, FOREIGN KEY(x, y) REFERENCES o)`, columns: []string{"b", "a"}},
		"no parent":          {ddl: `CREATE TABLE c(o TEXT REFERENCES gone)`, refusal: "c (o) references gone"},
		"attached database":  {ddl: `CREATE TABLE o(id TEXT PRIMARY KEY); CREATE TABLE c(o TEXT REFERENCES o); ATTACH ':memory:' AS other; CREATE TABLE other.o(x TEXT, y TEXT, PRIMARY KEY(x, y))`, columns: []string{"id"}},
		"attached only":      {ddl: `CREATE TABLE c(o TEXT REFERENCES o); ATTACH ':memory:' AS other; CREATE TABLE other.o(id TEXT PRIMARY KEY)`, refusal: "c (o) references o"},
		"no primary key":     {ddl: `CREATE TABLE o(id TEXT UNIQUE); CREATE TABLE c(o TEXT REFERENCES o)`, refusal: "c (o) references o"},
		"other column count": {ddl: composite + `CREATE TABLE c(o TEXT REFERENCES o)`, refusal: "c (o) references o"},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if _, err := db.Exec(tc.ddl); err != nil {
				t.Fatal(err)
			}
			keys, err := sqlite.SQLCatalogReader{DB: db}.ForeignKeys(context.Background())
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Fatalf("keys=%+v err=%v", keys, err)
				}
				return
			}
			if err != nil || len(keys) != 1 || !reflect.DeepEqual(keys[0].ReferencedColumns, tc.columns) {
				t.Fatalf("keys=%+v err=%v", keys, err)
			}
		})
	}
}
