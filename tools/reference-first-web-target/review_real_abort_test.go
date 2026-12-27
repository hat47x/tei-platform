//go:build !tei_order_only && !tei_repair_only

package main

import (
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// Review only: real deadlocks through the normally started Host.
func TestReviewRealDeadlocks(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	chain := build.start(t, detailGuardWorkspace(t, true, false))
	const drop = `drop table if exists public.touches cascade`
	const dropFn = `drop function if exists public.touch() cascade`
	t.Cleanup(func() { _, _ = db.Exec(drop); _, _ = db.Exec(dropFn) })
	for _, scene := range []struct {
		name  string
		setup []string
		hold  string
	}{
		{"write: the UPDATE waits for a row the other transaction holds", []string{drop, dropFn,
			`create table public.touches (n int)`, `insert into public.touches values (0)`,
			`create function public.touch() returns trigger language plpgsql as $$ begin update public.touches set n = n + 1; return new; end $$`,
			`create trigger touch after update on public.orders for each row execute function public.touch()`},
			`update public.touches set n = 100`},
		{"read: the comparison waits for the detail table", []string{drop, dropFn}, `lock table public.order_lines in access exclusive mode`},
	} {
		t.Run(scene.name, func(t *testing.T) {
			detailGuardReset(t, db)
			detailGuardExec(t, db, scene.setup...)
			body := chain.guardedBody(t)
			before := guardRows(t, independent)
			writer, err := independent.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = writer.Rollback() }()
			// The Host's session looks for the cycle first, so it is the one ended.
			if _, err := writer.Exec(`set local deadlock_timeout = '20s'`); err != nil {
				t.Fatal(err)
			}
			var pid int
			if err := writer.QueryRow(`select pg_backend_pid()`).Scan(&pid); err != nil {
				t.Fatal(err)
			}
			if _, err := writer.Exec(scene.hold); err != nil {
				t.Fatal(err)
			}
			var (
				code   int
				answer webcomposition.DeclaredUpdateAnswer
				sent   error
			)
			done := make(chan struct{})
			go func() {
				defer close(done)
				code, answer, sent = chain.post(t, chain.appURL, body)
			}()
			waitBlockedBy(t, db, pid, done)
			started := time.Now()
			_, lockErr := writer.Exec(`select 1 from public.orders where order_id = 1001 for update`)
			waited := time.Since(started).Round(100 * time.Millisecond)
			if lockErr == nil {
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
			}
			_ = writer.Rollback()
			<-done
			t.Logf("RESULT %s: other transaction waited %s err=%v; Host answered %d %+v (%v)", scene.name, waited, lockErr, code, answer, sent)
			detailGuardUnchanged(t, independent, before)
			detailGuardExec(t, db, drop, dropFn)
			code, answer = chain.submit(t, chain.appURL, body)
			detailGuardApplied(t, independent, before, code, answer)
		})
	}
}
