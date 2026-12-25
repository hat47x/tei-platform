//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The normal Host saves a row whose trigger fails with a
// stored value in different places of the error; what its log then holds.

import (
	"bytes"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestReview03TWhatAFailedSaveLeavesInTheLog(t *testing.T) {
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
	names := os.Getenv("REVIEW_NAMES") == "1" // the tree logs the names of real constraints
	const secret, short = "ACME-secret", "ACME7"
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop function if exists public.review03t() cascade`) })
	history := `drop table if exists public.review03t_history`
	t.Cleanup(func() { _, _ = db.Exec(history) })
	exec(history)
	exec(`create table public.review03t_history (customer text, n int, primary key (customer, n)) partition by list (customer)`)
	exec(`create table public."history_` + secret + `" partition of public.review03t_history for values in ('` + secret + `')`)
	exec(`insert into public.review03t_history values ('` + secret + `', 1)`)
	for _, c := range []struct {
		name, act, keep string
		leak            bool
	}{
		{"message", `raise exception '` + secret + `' using errcode='23505', detail='` + secret + `', hint='` + secret + `';`, "SQLSTATE 23505", false},
		{"raised names", `raise exception 'x' using errcode='23505', constraint='` + secret + `', table='` + secret + `', column='` + secret + `', schema='` + secret + `';`, "SQLSTATE 23505", false},
		{"a temporary table named after the value", `execute format('create temp table %I (n int constraint %I check (n > 0)) on commit drop', '` + secret + `', '` + secret + `'); execute format('insert into %I values (0)', '` + secret + `');`, "SQLSTATE 23514", names},
		{"a partition named after the value", `insert into public.review03t_history values ('` + secret + `', 1);`, "SQLSTATE 23505", names},
		{"a real constraint", `insert into public.order_lines select * from public.order_lines limit 1;`, "SQLSTATE 23505", false},
	} {
		exec(`drop function if exists public.review03t() cascade`)
		exec(`create function public.review03t() returns trigger language plpgsql as $$ begin ` + c.act + ` return new; end $$`)
		exec(`create trigger review03t before update on public.shelf_labels for each row execute function public.review03t()`)
		var logged bytes.Buffer
		log.SetOutput(&logged)
		got := shelfPost(t, server.URL+"/shelf-labels/approve", sessionKey, csrf, "editor", map[string]any{"workspaceRevision": sourceindex.ModelRevision(index), "label_code": "SL-1", "expectedVersion": "1"})
		log.SetOutput(os.Stderr)
		leak := strings.Contains(logged.String(), secret)
		t.Logf("RESULT log %s | %d %s | leak=%v | %s", c.name, got.status, got.answer.Code, leak, strings.TrimSpace(logged.String()))
		if got.status != 400 || leak != c.leak || !strings.Contains(logged.String(), c.keep) || strings.Contains(got.raw, secret) {
			t.Errorf("%s: want 400, leak=%v and %q: %s", c.name, c.leak, c.keep, got.raw)
		}
	}
	// RAISE also chooses the SQLSTATE itself: five letters or digits.
	exec(`drop function if exists public.review03t() cascade`)
	exec(`create function public.review03t() returns trigger language plpgsql as $$ begin raise exception 'x' using errcode='` + short + `'; end $$`)
	exec(`create trigger review03t before update on public.shelf_labels for each row execute function public.review03t()`)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	got := shelfPost(t, server.URL+"/shelf-labels/approve", sessionKey, csrf, "editor", map[string]any{"workspaceRevision": sourceindex.ModelRevision(index), "label_code": "SL-1", "expectedVersion": "1"})
	log.SetOutput(os.Stderr)
	if strings.Contains(logged.String(), short) || !strings.Contains(logged.String(), "SQLSTATE not listed") {
		t.Errorf("the value used as the SQLSTATE is logged")
	}
	t.Logf("RESULT log five characters as the SQLSTATE | %d | leak=%v | %s", got.status, strings.Contains(logged.String(), short), strings.TrimSpace(logged.String()))
}
