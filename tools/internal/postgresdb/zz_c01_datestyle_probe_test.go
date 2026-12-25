package postgresdb_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/tools/internal/postgresdb"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func probeWorld() ir.World {
	w := ir.World{Semantics: []semantic.Namespace{{ID: "p", Data: []semantic.Data{
		{ID: "p.head", Attributes: []semantic.Attribute{{ID: "p.head.id", TypeRef: "std.identifier"}, {ID: "p.head.day", TypeRef: "std.date"}, {ID: "p.head.at", TypeRef: "std.datetime"}, {ID: "p.head.code", TypeRef: "std.text"}},
			Relations: []semantic.Relation{{ID: "p.head.lines", Symbol: "lines", Target: "p.line", Cardinality: "many", Keys: []semantic.RelationKey{{SourceAttribute: "p.head.id", TargetAttribute: "p.line.head"}}}}},
		{ID: "p.line", Attributes: []semantic.Attribute{{ID: "p.line.id", TypeRef: "std.identifier"}, {ID: "p.line.head", TypeRef: "std.identifier"}, {ID: "p.line.day", TypeRef: "std.date"}, {ID: "p.line.at", TypeRef: "std.datetime"}, {ID: "p.line.amount", TypeRef: "std.decimal"}, {ID: "p.line.code", TypeRef: "std.text"}}},
	}}}}
	col := func(a, c string, s persistence.StorageType, n persistence.Nullability) persistence.ColumnMapping {
		return persistence.ColumnMapping{Attribute: core.CanonicalID(a), Column: c, Storage: s, Nullability: n}
	}
	w.Persistence = []persistence.Mapping{
		{ID: "d.head", Database: "d", SemanticData: "p.head", Table: "public.zz_head", PrimaryKey: []core.CanonicalID{"p.head.id"}, Columns: []persistence.ColumnMapping{
			col("p.head.id", "id", persistence.StorageInt64, persistence.Required), col("p.head.day", "day", persistence.StorageDate, persistence.Optional), col("p.head.at", "at", persistence.StorageDateTimeTZ, persistence.Optional), col("p.head.code", "code", persistence.StorageVarchar, persistence.Optional)}},
		{ID: "d.line", Database: "d", SemanticData: "p.line", Table: "public.zz_line", PrimaryKey: []core.CanonicalID{"p.line.id"}, Columns: []persistence.ColumnMapping{
			col("p.line.id", "id", persistence.StorageInt64, persistence.Required), col("p.line.head", "head", persistence.StorageInt64, persistence.Required), col("p.line.day", "day", persistence.StorageDate, persistence.Optional), col("p.line.at", "at", persistence.StorageDateTimeTZ, persistence.Optional),
			col("p.line.amount", "amount", persistence.StorageDecimal, persistence.Optional), col("p.line.code", "code", persistence.StorageVarchar, persistence.Optional)}},
	}
	return w
}

func store(t *testing.T, db *sql.DB) *saveunit.PostgresStore {
	w := probeWorld()
	s, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: w}, []saveunit.PostgresStoreMapping{
		{Mapping: w.Persistence[0], Key: []saveunit.KeyPart{{Label: "id", Attribute: "p.head.id"}}},
		{Mapping: w.Persistence[1], Key: []saveunit.KeyPart{{Label: "id", Attribute: "p.line.id"}}},
	})
	must(t, err)
	return s
}

func key(id string) string { return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "p.head.id", Value: id}) }

func digest(s *saveunit.PostgresStore, head string) string {
	d, err := s.ReadDetailDigest(context.Background(), saveunit.DetailSetRef{Relation: "p.head.lines", Target: "p.line", Parent: "p.head", ParentKey: key(head)})
	if err != nil {
		return "ERR " + strings.SplitN(err.Error(), "\n", 2)[0]
	}
	return d
}

// Every line is its own set, so one unreadable value does not hide the others.
var rows = []struct{ name, day, at, amount, code string }{
	{"plain", "'2026-11-05'", "'2026-11-05 12:34:56.123456+00'", "10.50", "'ab'"},
	{"one microsecond later", "'2026-11-05'", "'2026-11-05 12:34:56.123457+00'", "10.50", "'ab'"},
	{"null", "null", "null", "null", "null"},
	{"year 1", "'0001-01-01'", "'0001-01-02 00:00:00+00'", "0", "''"},
	{"year 9999", "'9999-12-31'", "'9999-12-30 00:00:00+00'", "99999999.99", "'x'"},
	{"old zone with seconds", "'1880-01-01'", "'1880-01-01 00:00:00+00'", "1", "'x'"},
	{"summer time", "'2026-07-01'", "'2026-07-01 03:00:00+00'", "1", "'x'"},
	{"infinity", "'infinity'", "null", "1", "'x'"},
	{"infinite moment", "null", "'infinity'", "1", "'x'"},
	{"BC", "'0044-03-15 BC'", "null", "1", "'x'"},
	{"year 10000", "null", "'10000-01-02 00:00:00+00'", "1", "'x'"},
	{"day year 10000", "'10000-01-02'", "null", "1", "'x'"},
}

func setup(t *testing.T, env string) (dsn string, admin *sql.DB) {
	dsn = os.Getenv(env)
	admin, err := sql.Open("pgx", dsn)
	must(t, err)
	t.Cleanup(func() { admin.Close() })
	stmts := []string{`set datestyle to iso, mdy`, `drop table if exists public.zz_line`, `drop table if exists public.zz_head`,
		`create table public.zz_head(id bigint primary key, day date, at timestamptz, code char(5))`,
		`create table public.zz_line(id bigint primary key, head bigint not null, day date, at timestamptz, amount numeric(12,2), code char(5))`}
	for i, r := range rows {
		stmts = append(stmts, fmt.Sprintf(`insert into public.zz_head values (%d,%s,%s,%s)`, i, r.day, r.at, r.code), fmt.Sprintf(`insert into public.zz_line values (%d,%d,%s,%s,%s,%s)`, i, i, r.day, r.at, r.amount, r.code))
	}
	c, err := admin.Conn(context.Background())
	must(t, err)
	defer c.Close()
	for _, q := range stmts {
		if _, err := c.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return dsn, admin
}

func TestZZHostReadsWhatTheScreenReads(t *testing.T) {
	dsn, admin := setup(t, "TEI_SAVEUNIT_PG_DSN")
	t.Cleanup(func() {
		admin.Exec(`alter database tei_saveunit_e2e reset datestyle`)
		admin.Exec(`alter database tei_saveunit_e2e reset timezone`)
	})
	var want []string
	for i := range rows {
		want = append(want, digest(store(t, admin), fmt.Sprint(i)))
		t.Logf("screen %-22s %s", rows[i].name, want[i])
	}
	if want[0] == want[1] {
		t.Error("one microsecond is not told apart")
	}
	for _, style := range []string{"ISO, MDY", "SQL, DMY", "SQL, MDY", "German, DMY", "Postgres, MDY", "ISO, YMD"} {
		for _, zone := range []string{"UTC", "Asia/Tokyo", "America/New_York", "Asia/Kathmandu"} {
			t.Run(style+" "+zone, func(t *testing.T) {
				for _, q := range []string{`alter database tei_saveunit_e2e set datestyle to ` + style, `alter database tei_saveunit_e2e set timezone to '` + zone + `'`} {
					_, err := admin.Exec(q)
					must(t, err)
				}
				host, err := postgresdb.OpenSQL(dsn)
				must(t, err)
				defer host.Close()
				screen, err := sql.Open("pgx", dsn)
				must(t, err)
				defer screen.Close()
				for i, r := range rows {
					got, seen := digest(store(t, host), fmt.Sprint(i)), digest(store(t, screen), fmt.Sprint(i))
					if seen != want[i] {
						t.Errorf("%s: screen %s, want %s", r.name, seen, want[i])
					}
					refused := strings.HasPrefix(want[i], "ERR")
					if refused != strings.HasPrefix(got, "ERR") || (!refused && got != want[i]) {
						t.Errorf("%s: host %s, screen %s", r.name, got, want[i])
					}
				}
				k := saveunit.EntityKey{Data: "p.head", Key: key("0")}
				snap, err := store(t, host).ReadSnapshot([]saveunit.EntityKey{k})
				if err != nil {
					t.Errorf("header row: %v", err)
				} else if day := snap[k]["p.head.day"]; day == nil || !strings.HasPrefix(*day, "2026-11-05") {
					t.Errorf("header day %v", day)
				}
				// The field order a typed date is read in stays the configured one.
				var a, b string
				must(t, host.QueryRow(`select current_setting('datestyle')`).Scan(&b))
				if err := host.QueryRow(`select to_char(date '05/11/2026','YYYY-MM-DD')`).Scan(&a); err != nil {
					a = "refused"
				}
				var c string
				if err := screen.QueryRow(`select to_char(date '05/11/2026','YYYY-MM-DD')`).Scan(&c); err != nil {
					c = "refused"
				}
				t.Logf("05/11/2026 host %s (%s), default %s", a, b, c)
				if a != c {
					t.Errorf("05/11/2026 is %s for the host (%s) and %s for the database default", a, b, c)
				}
			})
		}
	}
}

func TestZZANewConnectionIsSetAgain(t *testing.T) {
	dsn, admin := setup(t, "TEI_SAVEUNIT_PG_DSN")
	t.Cleanup(func() { admin.Exec(`alter database tei_saveunit_e2e reset datestyle`) })
	_, err := admin.Exec(`alter database tei_saveunit_e2e set datestyle to SQL, DMY`)
	must(t, err)
	host, err := postgresdb.OpenSQL(dsn)
	must(t, err)
	defer host.Close()
	var pid, next int
	must(t, host.QueryRow(`select pg_backend_pid()`).Scan(&pid))
	want := digest(store(t, host), "0")
	_, err = admin.Exec(`select pg_terminate_backend($1)`, pid)
	must(t, err)
	for i := 0; i < 5; i++ {
		if err = host.QueryRow(`select pg_backend_pid()`).Scan(&next); err == nil {
			break
		}
	}
	must(t, err)
	if got := digest(store(t, host), "0"); next == pid || got != want || strings.HasPrefix(got, "ERR") {
		t.Fatalf("after reconnect: pid %d -> %d, %s, want %s", pid, next, got, want)
	}
}

// One server connection serves both clients in transaction pooling.
func TestZZBehindPgBouncer(t *testing.T) {
	_, admin := setup(t, "ZZ_POOLED_DIRECT_DSN")
	pooled := os.Getenv("ZZ_PGBOUNCER_DSN")
	if pooled == "" {
		t.Skip("no pooler")
	}
	want := digest(store(t, admin), "0")
	host, err := postgresdb.OpenSQL(pooled)
	must(t, err)
	defer host.Close()
	host.SetMaxOpenConns(1)
	other, err := sql.Open("pgx", pooled+"&default_query_exec_mode=simple_protocol")
	must(t, err)
	defer other.Close()
	other.SetMaxOpenConns(1)
	for i := 0; i < 5; i++ {
		var style, pidA, pidB string
		must(t, other.QueryRow(`select current_setting('datestyle'), pg_backend_pid()::text`).Scan(&style, &pidB))
		must(t, host.QueryRow(`select pg_backend_pid()::text`).Scan(&pidA))
		got := digest(store(t, host), "0")
		t.Logf("round %d: same server connection %t, other client %s, host %s", i, pidA == pidB, style, got)
		if got != want || style != "SQL, DMY" || pidA != pidB {
			t.Errorf("round %d: %s want %s, other %s, pids %s %s", i, got, want, style, pidA, pidB)
		}
	}
}

// A read-only session or standby must still accept the SET, inside and outside
// a read-only transaction, and a transaction must not undo it.
func TestZZReadOnlySessions(t *testing.T) {
	dsn, admin := setup(t, "TEI_SAVEUNIT_PG_DSN")
	t.Cleanup(func() {
		admin.Exec(`alter database tei_saveunit_e2e reset datestyle`)
		admin.Exec(`alter database tei_saveunit_e2e reset default_transaction_read_only`)
	})
	want := digest(store(t, admin), "0")
	for _, q := range []string{`alter database tei_saveunit_e2e set datestyle to SQL, DMY`, `alter database tei_saveunit_e2e set default_transaction_read_only to on`} {
		_, err := admin.Exec(q)
		must(t, err)
	}
	host, err := postgresdb.OpenSQL(dsn)
	must(t, err)
	defer host.Close()
	host.SetMaxOpenConns(1)
	if got := digest(store(t, host), "0"); got != want {
		t.Errorf("read-only session: %s want %s", got, want)
	}
	if _, err := host.Exec(`insert into public.zz_head(id) values (999)`); err == nil {
		t.Error("the session is not read-only")
	}
	for _, level := range []sql.IsolationLevel{sql.LevelReadCommitted, sql.LevelRepeatableRead, sql.LevelSerializable} {
		tx, err := host.BeginTx(context.Background(), &sql.TxOptions{Isolation: level, ReadOnly: true})
		must(t, err)
		var day sql.NullTime
		must(t, tx.QueryRow(`select day from public.zz_head where id = 0`).Scan(&day))
		must(t, tx.Rollback())
		var style string
		must(t, host.QueryRow(`select current_setting('datestyle')`).Scan(&style))
		if !day.Valid || day.Time.Format("2006-01-02") != "2026-11-05" || style != "ISO, DMY" {
			t.Errorf("%v: %v %s", level, day, style)
		}
	}
	// Several connections at once: each one is set.
	host.SetMaxOpenConns(8)
	var conns []*sql.Conn
	for i := 0; i < 8; i++ {
		c, err := host.Conn(context.Background())
		must(t, err)
		conns = append(conns, c)
	}
	for _, c := range conns {
		var style string
		must(t, c.QueryRowContext(context.Background(), `select current_setting('datestyle')`).Scan(&style))
		if style != "ISO, DMY" {
			t.Errorf("a pooled connection has %s", style)
		}
		c.Close()
	}
}
