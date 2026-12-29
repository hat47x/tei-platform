package targetgen_test

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// How PostgreSQL types a parameter that may be NULL, through the same driver a
// generated reader uses. $1 is the omitted-or-stated upper bound.
func TestZZProbeOptionalParameter(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const from = "(values (date '2031-03-14', 'a'), (date '2031-03-15', 'b'), (date '2031-03-16', 'c')) as o(d, s)"
	for _, c := range []struct{ name, where, value string }{
		{"date null-test-first", "($1 IS NULL OR o.d < $1)", "2031-03-16"},
		{"date compare-first", "(o.d < $1 OR $1 IS NULL)", "2031-03-16"},
		{"date cast", "($1::date IS NULL OR o.d < $1::date)", "2031-03-16"},
		{"date coalesce", "o.d < coalesce($1, 'infinity'::date)", "2031-03-16"},
		{"text null-test-first", "($1 IS NULL OR o.s = $1)", "b"},
		{"text cast", "($1::text IS NULL OR o.s = $1::text)", "b"},
	} {
		for _, argument := range []any{nil, c.value, ""} {
			var count int
			err := db.QueryRow("select count(*) from "+from+" where "+c.where, argument).Scan(&count)
			t.Logf("PROBE %-22s arg=%#v count=%d err=%v", c.name, argument, count, err)
		}
	}
}
