package detaildigest

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// I02 read-boundary probe: which time.Time values does the existing canonical
// definition accept, and what does PostgreSQL's binary scan hand back for BC,
// year 10000 and infinity? No product code is changed.
func TestI02ReadBoundaryTimeValues(t *testing.T) {
	for _, year := range []int{0, -1, 10000, 1, 9999} {
		day := time.Date(year, 1, 2, 0, 0, 0, 0, time.UTC)
		gotDay, errDay := canonicalDay(day)
		moment := time.Date(year, 1, 2, 0, 0, 0, 0, time.UTC)
		gotMoment, errMoment := canonicalMoment(moment)
		t.Logf("year=%d time.Time day=(%v,%v) moment=(%v,%v)", year, deref(gotDay), errDay, deref(gotMoment), errMoment)
	}
	sub := time.Date(2026, 1, 2, 0, 0, 0, 123456789, time.UTC)
	gotSub, errSub := canonicalMoment(sub)
	t.Logf("submicrosecond moment=(%v,%v)", deref(gotSub), errSub)
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestI02ReadBoundaryPostgres(t *testing.T) {
	dsn := os.Getenv("I02_READ_PROBE_DSN")
	if dsn == "" {
		t.Skip("I02_READ_PROBE_DSN unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`DROP TABLE IF EXISTS public.i02_probe_dates`,
		`CREATE TABLE public.i02_probe_dates (label text PRIMARY KEY, d date, ts timestamptz)`,
		`INSERT INTO public.i02_probe_dates VALUES
			('normal', DATE '0001-01-02', TIMESTAMPTZ '0001-01-02 00:00:00+00'),
			('bc', '0001-12-31 BC'::date, '0001-12-31 00:00:00+00 BC'::timestamptz),
			('y10000', DATE '10000-01-02', TIMESTAMPTZ '10000-01-02 00:00:00+00'),
			('infinity', DATE 'infinity', TIMESTAMPTZ 'infinity'),
			('minusinfinity', DATE '-infinity', TIMESTAMPTZ '-infinity')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	rows, err := db.Query(`SELECT label, d, ts FROM public.i02_probe_dates ORDER BY label`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var label string
		var d, ts any
		scanErr := rows.Scan(&label, &d, &ts)
		if scanErr != nil {
			t.Logf("%s: Scan into any failed: %v", label, scanErr)
			continue
		}
		var dayGot, momentGot string
		dayRes, dayErr := canonicalDay(d)
		if dayErr == nil && dayRes != nil {
			dayGot = *dayRes
		}
		momentRes, momentErr := canonicalMoment(ts)
		if momentErr == nil && momentRes != nil {
			momentGot = *momentRes
		}
		t.Logf("%s: raw d=%T(%v) ts=%T(%v) => canonicalDay=(%q,%v) canonicalMoment=(%q,%v)",
			label, d, d, ts, ts, dayGot, dayErr, momentGot, momentErr)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	// Simple protocol with SQL,DMY is the C01 DateStyle read path. The same
	// connection is used for SET and SELECT so the setting is in effect.
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	sdb := stdlib.OpenDB(*cfg)
	defer sdb.Close()
	if _, err := sdb.Exec(`SET DateStyle TO 'SQL, DMY'`); err != nil {
		t.Fatal(err)
	}
	// database/sql may hand this to any connection in the pool; limit to one.
	sdb.SetMaxOpenConns(1)
	var label string
	var d, ts any
	err = sdb.QueryRow(`SELECT label, d, ts FROM public.i02_probe_dates WHERE label='normal'`).Scan(&label, &d, &ts)
	t.Logf("simple protocol DateStyle SQL,DMY scan: label=%s d=%T(%v) ts=%T(%v) err=%v", label, d, d, ts, ts, err)
	if err == nil {
		var tsGot string
		m, me := canonicalMoment(ts)
		if me == nil && m != nil {
			tsGot = *m
		}
		t.Logf("simple protocol moment canonical=(%q,%v)", tsGot, me)
	}
	_ = fmt.Sprintf
}
