package saveunit

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"tei/internal/failure"
)

// Measurement for #9501: the same SQLSTATE from the request's own value and
// from an expression inside the database.
func TestMeasure9501SameSQLState(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("M9501_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range []string{
		`create table audit (note varchar(3), total numeric(5,2))`,
		`create table plain (id int primary key, amount numeric(5,2), code varchar(3), n int)`,
		`create table trg (id int primary key, note text)`,
		`create function f() returns trigger language plpgsql as $$ begin
		   if new.note = 'long' then insert into audit (note) values ('audit text'); end if;
		   if new.note = 'sum' then insert into audit (total) values (999999); end if;
		   if new.note = 'cast' then perform 'not a number'::int + length(new.note); end if;
		   return new; end $$`,
		`create trigger t before insert on trg for each row execute function f()`,
		`create function g(v int) returns int language sql as 'select v * 1000000'`,
		`create table gen (id int primary key, n int, m int generated always as (n * 1000000) stored)`,
		`create table def (id int primary key, note varchar(3) default 'too long default')`,
		`create table chk (id int primary key, n int check (g(n) > 0))`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	for _, c := range []struct {
		name, query string
		args        []any
	}{
		{"input 22003 numeric", `insert into plain (id, amount) values ($1, $2)`, []any{1, "999999"}},
		{"input 22001", `insert into plain (id, code) values ($1, $2)`, []any{2, "abcdef"}},
		{"input 22P02", `insert into plain (id, n) values ($1, $2)`, []any{3, "x"}},
		{"trigger 22001", `insert into trg values ($1, $2)`, []any{1, "long"}},
		{"trigger 22003", `insert into trg values ($1, $2)`, []any{2, "sum"}},
		{"trigger 22P02", `insert into trg values ($1, $2)`, []any{3, "cast"}},
		{"generated 22003", `insert into gen (id, n) values ($1, $2)`, []any{1, 100000}},
		{"default 22001", `insert into def (id) values ($1)`, []any{1}},
		{"check function 22003", `insert into chk values ($1, $2)`, []any{1, 100000}},
	} {
		_, err := db.Exec(c.query, c.args...)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("MEASURE %s: code=%s rejection=%v column=%q where=%q internal=%q", c.name, pg.Code,
			failure.IsBusinessRejection(classifyPostgresWriteError(err, EntityChange{})), pg.ColumnName, pg.Where, pg.InternalQuery)
	}
}
