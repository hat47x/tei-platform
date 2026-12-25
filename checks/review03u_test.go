//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The normal Host saves a row while PostgreSQL itself
// reports a real fault (no RAISE): does the Host's log still say which kind? And a
// value used as the SQLSTATE, in the update and at COMMIT.

import (
	"bytes"
	"log"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestReview03URealFaultsInTheLog(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	shelfTables(t, db)
	root := shelfWorkspace(t, shelfShape{})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrf := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-1")
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	var version int
	if err := db.QueryRow(`select current_setting('server_version_num')::int`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		_, _ = db.Exec(`drop function if exists public.review03u() cascade`)
		_, _ = db.Exec(`drop table if exists public.review03u_child, public.review03u cascade`)
	}
	clean()
	t.Cleanup(clean)
	exec(`create table public.review03u (id int primary key, n int not null check (n > 0), s varchar(2), g int generated always as (n * 2) stored)`)
	exec(`create table public.review03u_child (id int references public.review03u (id) on delete restrict)`)
	exec(`insert into public.review03u values (1, 1, 'a')`)
	exec(`insert into public.review03u_child values (1)`)
	before := func() (v string) {
		if err := db.QueryRow(`select row_version::text from public.shelf_labels where label_code='SL-1'`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return
	}
	exec(`drop table if exists public.review03u_held`)
	exec(`create table public.review03u_held (id int)`)
	held, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.Exec(`lock table public.review03u_held in access exclusive mode`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Rollback(); _, _ = db.Exec(`drop table public.review03u_held`) })
	start := before()
	logState := regexp.MustCompile(`SQLSTATE ([0-9A-Z]{5}|not listed)`)
	for _, c := range []struct {
		name, act, want string // want: the code PostgreSQL reports
		commit          bool
		since           int
	}{
		{"unique", `insert into public.review03u values (1, 1, 'a');`, "23505", false, 0},
		{"not null", `insert into public.review03u values (2, null, 'a');`, "23502", false, 0},
		{"check", `insert into public.review03u values (2, 0, 'a');`, "23514", false, 0},
		{"foreign key", `insert into public.review03u_child values (9);`, "23503", false, 0},
		{"restrict", `delete from public.review03u where id = 1;`, "23503 23001", false, 0},
		{"text too long", `insert into public.review03u values (2, 1, 'abc');`, "22001", false, 0},
		{"number out of range", `perform 2147483647 + length('a');`, "22003", false, 0},
		{"division by zero", `perform 1 / (length('a') - 1);`, "22012", false, 0},
		{"not a number", `perform ('x' || length('a'))::int;`, "22P02", false, 0},
		{"no such table", `perform 1 from public.review03u_missing;`, "42P01", false, 0},
		{"one row expected, none", `declare n int; begin select id into strict n from public.review03u where id = 9; end;`, "P0002", false, 0},
		{"assertion", `assert false, 'ACME-secret';`, "P0004", false, 0},
		{"write to a generated column", `update public.review03u set g = 1;`, "428C9", false, 0},
		{"null where none is allowed", `execute null;`, "22004", false, 0},
		{"invalid regular expression", `perform 'a' ~ '(';`, "2201B", false, 0},
		{"stack of triggers", `update public.shelf_labels set row_version = row_version where label_code = new.label_code;`, "54001 27000", false, 0},
		{"read only", `perform set_config('transaction_read_only', 'on', true); insert into public.review03u values (2, 1, 'a');`, "25006", false, 0},
		{"cancelled statement", `perform pg_cancel_backend(pg_backend_pid()); perform pg_sleep(1);`, "57014", false, 0},
		{"lock timeout", `perform set_config('lock_timeout', '100', true); lock table public.review03u_held in share mode;`, "55P03", false, 0},
		{"transaction timeout", `perform set_config('transaction_timeout', '200ms', true); perform pg_sleep(2);`, "25P04", false, 170000},
		{"value as the code, update", `raise exception 'x' using errcode = 'ACME7';`, "", false, 0},
		{"value as the code, COMMIT", `raise exception 'x' using errcode = 'ACME7';`, "", true, 0},
		{"digits as the code, COMMIT", `raise exception 'x' using errcode = '10023';`, "", true, 0},
	} {
		if version < c.since {
			continue
		}
		exec(`drop function if exists public.review03u() cascade`)
		exec(`create function public.review03u() returns trigger language plpgsql as $$ begin ` + c.act + ` return new; end $$`)
		if c.commit {
			exec(`create constraint trigger review03u after update on public.shelf_labels deferrable initially deferred for each row execute function public.review03u()`)
		} else {
			exec(`create trigger review03u before update on public.shelf_labels for each row execute function public.review03u()`)
		}
		var logged bytes.Buffer
		log.SetOutput(&logged)
		got := shelfPost(t, server.URL+"/shelf-labels/approve", sessionKey, csrf, "editor", map[string]any{"workspaceRevision": sourceindex.ModelRevision(index), "label_code": "SL-1", "expectedVersion": start})
		log.SetOutput(os.Stderr)
		text := strings.TrimSpace(logged.String())
		shown := "none"
		if m := logState.FindStringSubmatch(text); m != nil {
			shown = m[1]
		}
		leak := strings.Contains(text, "ACME") || strings.Contains(text, "10023") || strings.Contains(got.raw, "ACME") || strings.Contains(got.raw, "10023")
		row := before()
		if row != start {
			exec(`drop function public.review03u() cascade`)
			exec(`update public.shelf_labels set status='draft', row_version=1 where label_code='SL-1'`)
		}
		t.Logf("RESULT %s | postgres %s | shown %s | %d %s | leak=%v lines=%d | version %s->%s | %s", c.name, c.want, shown, got.status, got.answer.Code, leak, strings.Count(text, "\n")+1, start, row, text)
		if got.status < 400 || leak || row != start {
			t.Errorf("%s: want a refusal, no value and no change: %s", c.name, got.raw)
		}
	}
}
