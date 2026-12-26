package postgresquery_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/query"
)

func blankPaddedRunnerDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_RELATION_QUERY_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_RELATION_QUERY_PG_DSN unset")
	}
	if os.Getenv("TEI_RELATION_QUERY_PG_CONFIRM_ISOLATED") != "tei_relation_query_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, s := range []string{
		`drop table if exists public.bp_rn_row`,
		`drop domain if exists public.bp_rn_code`,
		`create domain public.bp_rn_code as char(7)`,
		`create table public.bp_rn_row (id bigint primary key, c char(7), d public.bp_rn_code, v varchar(7), t text)`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return db
}

func blankPaddedValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return fmt.Sprintf("%q", x)
	case []byte:
		return fmt.Sprintf("%q", string(x))
	}
	return fmt.Sprintf("%T:%v", v, v)
}

type blankPaddedRead func(db *sql.DB, source string, parameters map[string]any) ([][]any, error)

func blankPaddedByRunner(db *sql.DB, source string, parameters map[string]any) ([][]any, error) {
	raw, err := postgresquery.Runner{DB: db}.ExecuteSQL(context.Background(), source, parameters)
	return raw.Result.Rows, err
}

// The browse view reads through the Executor, not the Runner.
func blankPaddedByExecutor(db *sql.DB, source string, parameters map[string]any) ([][]any, error) {
	raw, err := postgresquery.Executor{DB: db, Database: "probe"}.ExecuteBrowseQuery(context.Background(),
		query.EmbeddedSQL{ID: "probe.rows", Dialect: environment.ProviderPostgres, Source: source},
		application.DatabaseRequirement{Alias: "probe", TargetDatabase: "probe"}, parameters)
	return raw.Raw.Rows, err
}

func blankPaddedText(t *testing.T, read blankPaddedRead) {
	db := blankPaddedRunnerDB(t)
	cases := []struct {
		name            string
		stored          any
		ch, vc, txtWant string
	}{
		{"plain", "AB", `"AB"`, `"AB"`, `"AB"`},
		{"trailing_space", "AB ", `"AB"`, `"AB "`, `"AB "`},
		{"empty", "", `""`, `""`, `""`},
		{"blanks", "   ", `""`, `"   "`, `"   "`},
		{"null", nil, "NULL", "NULL", "NULL"},
		{"ideographic", "AB\u3000", `"AB\u3000"`, `"AB\u3000"`, `"AB\u3000"`},
		{"tab", "AB\t", `"AB\t"`, `"AB\t"`, `"AB\t"`},
		{"leading", " AB", `" AB"`, `" AB"`, `" AB"`},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := db.Exec(`insert into public.bp_rn_row values ($1,$2::text,$2::text,$2::text,$2::text)`, i+1, c.stored); err != nil {
				t.Fatal(err)
			}
			rows, err := read(db, `select c, d, v, t from public.bp_rn_row where id = :id`, map[string]any{"id": i + 1})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 {
				t.Fatalf("rows=%d", len(rows))
			}
			for j, w := range []struct{ name, want string }{{"char", c.ch}, {"domain", c.ch}, {"control_varchar", c.vc}, {"control_text", c.txtWant}} {
				t.Run(w.name, func(t *testing.T) {
					if got := blankPaddedValue(rows[0][j]); got != blankPaddedQuoted(w.want) {
						t.Errorf("got %s, want %s", got, blankPaddedQuoted(w.want))
					}
				})
			}
		})
	}
}

// the table above writes \u3000 inside a raw string; render it the way %q does.
func blankPaddedQuoted(s string) string {
	if s == `"AB\u3000"` {
		return fmt.Sprintf("%q", "AB\u3000")
	}
	return s
}

func blankPaddedRunnerOtherTypes(t *testing.T) {
	db := blankPaddedRunnerDB(t)
	raw, err := postgresquery.Runner{DB: db}.ExecuteSQL(context.Background(),
		`select date '2026-03-31', 12.50::numeric(10,2), 42::int4, 43::int8, timestamptz '2026-03-31 12:34:56.5+00', true, '{"a": "x  "}'::jsonb, null::date`, nil)
	if err != nil {
		t.Fatal(err)
	}
	row := raw.Result.Rows[0]
	for i, want := range map[int]string{0: `"2026-03-31"`, 1: `"12.50"`, 2: "int64:42", 3: "int64:43", 5: "bool:true", 7: "NULL"} {
		if got := blankPaddedValue(row[i]); got != want {
			t.Errorf("column %d = %s, want %s", i, got, want)
		}
	}
	at, ok := row[4].(time.Time)
	if !ok || !at.Equal(time.Date(2026, 3, 31, 12, 34, 56, 500000000, time.UTC)) {
		t.Errorf("timestamptz = %s", blankPaddedValue(row[4]))
	}
	if got := blankPaddedValue(row[6]); got != fmt.Sprintf("%q", `{"a": "x  "}`) {
		t.Errorf("jsonb = %s", got)
	}
}

// TestTheRunnerReadsABlankPaddedColumnWithoutItsPadding covers #9324: a char(n) result column loses its
// padding when it is read, and varchar and text keep their trailing blanks.
func TestTheRunnerReadsABlankPaddedColumnWithoutItsPadding(t *testing.T) {
	t.Run("RunnerText", func(t *testing.T) { blankPaddedText(t, blankPaddedByRunner) })
	t.Run("ExecutorText", func(t *testing.T) { blankPaddedText(t, blankPaddedByExecutor) })
	t.Run("RunnerOtherTypes", blankPaddedRunnerOtherTypes)
}
