package postgres_test

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/sqlgen/postgres"
	"tei/internal/failure"
)

// Throwaway observation for #9376. Do not merge.
func TestReproRestrictSQLState(t *testing.T) {
	want := os.Getenv("REPRO_RESTRICT_STATE")
	db, err := sql.Open("pgx", os.Getenv("REPRO_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	must := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var version string
	if err := db.QueryRow("show server_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"C", "ja_JP.UTF-8"} {
		must("set lc_messages = '" + lang + "'")
		must(`drop table if exists c, p`)
		must(`create table p (id int primary key)`)
		must(`create table c (id int primary key, r int references p on delete restrict on update restrict, n int references p)`)
		must(`insert into p values (1),(2)`)
		must(`insert into c values (1,1,2)`)
		for _, tc := range []struct{ name, q, state string }{
			{"delete restrict", `delete from p where id=1`, want},
			{"update restrict", `update p set id=9 where id=1`, want},
			{"delete no action", `delete from p where id=2`, "23503"},
			{"insert missing parent", `insert into c values (2,7,2)`, "23503"},
		} {
			_, err := db.Exec(tc.q)
			var pg *pgconn.PgError
			if !errors.As(err, &pg) {
				t.Fatalf("%s: %v", tc.name, err)
			}
			var f failure.Failure
			if !errors.As(postgres.FailureOf(err), &f) {
				t.Fatalf("%s: unclassified", tc.name)
			}
			t.Logf("OBS pg=%s lang=%s %-22s state=%s code=%s kind=%v retry=%v unknown=%v isFK=%v msg=%s", version, lang, tc.name, pg.Code, f.FailureCode(), f.Kind(), f.Retryable(), f.HasEffectUnknown(), postgres.NewDialect().IsForeignKeyViolation(err), pg.Message)
			if pg.Code != tc.state {
				t.Errorf("%s: state %s, want %s", tc.name, pg.Code, tc.state)
			}
			if f.FailureCode() != "POSTGRES_FOREIGN_KEY_VIOLATION" || f.Kind() != failure.BusinessRejection || f.Retryable() != failure.NotRetryable || f.HasEffectUnknown() {
				t.Errorf("%s: classified as %s %v %v", tc.name, f.FailureCode(), f.Kind(), f.Retryable())
			}
		}
		var p, c int
		if err := db.QueryRow(`select (select count(*) from p),(select count(*) from c)`).Scan(&p, &c); err != nil || p != 2 || c != 1 {
			t.Errorf("rows changed: p=%d c=%d err=%v", p, c, err)
		}
	}
}
