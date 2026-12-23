//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/saveunit"
	"tei/internal/workspace"
)

var errProposalRevoked = errors.New("the permission this request was granted is no longer current")

// The order-line save re-checks the granted authority version inside its own transaction, through
// the row lock internal/security/effectcommit/postgres already requires (lock_authority). Expected
// answers and rows are written by hand. "off" is today's path: no check inside the transaction.
func TestProposalAuthorityIsConfirmedInTheSaveTransaction(t *testing.T) {
	ctx := context.Background()
	db := normalStartDB(t)
	loaded, err := workspace.Load(normalStartWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop schema if exists proposal_authority cascade`) })
	reset := func() {
		normalStartLineTables(t, db)
		exec(`drop schema if exists proposal_authority cascade; create schema proposal_authority;
create table proposal_authority.authority(subject text, resource text, policy bigint not null, enabled boolean not null, primary key(subject,resource));
insert into proposal_authority.authority values ('editor','order/1001',1,true);
create function proposal_authority.lock_authority(p_subject text,p_resource text,p_policy bigint) returns boolean language plpgsql as $$
declare v_policy bigint; v_enabled boolean; begin
select policy,enabled into v_policy,v_enabled from proposal_authority.authority where subject=p_subject and resource=p_resource for update;
if not found then return false; end if; return v_enabled and v_policy=p_policy; end $$;`)
	}
	const revoke = `update proposal_authority.authority set policy=policy+1, enabled=false where subject='editor'`
	confirm := func(ctx context.Context, tx *sql.Tx) error {
		var allowed bool
		if err := tx.QueryRowContext(ctx, `select proposal_authority.lock_authority('editor','order/1001',1)`).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return errProposalRevoked
		}
		return nil
	}
	save := func(on bool) string {
		executor := command.PostgresDataExecutor{World: loaded.World, Store: store,
			ScopeValues: map[core.CanonicalID]string{"sales.order.order_id": "1001"}}
		if on {
			executor.ConfirmInTransaction = confirm
		}
		invoker := command.Invoker{World: loaded.World, Executor: executor, Authorizer: command.ReferenceAuthorizer{}, DurableStore: true}
		_, err := invoker.Invoke(ctx, command.Request{
			Application: "order_entry", Pattern: "order_entry.line_update", Capability: "sales.update_line",
			Inputs: map[string]string{"order_line_id": "3", "unit_price": "25",
				"expected:sales.order_line.unit_price": "0", "expected_version": "1"},
		})
		var conflict *saveunit.ExpectedStateConflict
		switch {
		case err == nil:
			return "applied"
		case errors.Is(err, errProposalRevoked):
			return "revoked"
		case errors.As(err, &conflict):
			return "conflict"
		}
		return "error: " + err.Error()
	}
	const before, after = "3|1001|2|C-300|5.00|0.00||v1", "3|1001|2|C-300|5.00|25.00||v2"
	want := func(t *testing.T, got, answer, row string) {
		t.Helper()
		stored := normalStartSnapshot(t, db)[2]
		t.Logf("%s row=%s", got, stored)
		if got != answer || stored != row {
			t.Errorf("got %s %s; want %s %s", got, stored, answer, row)
		}
	}
	// waiting returns once a backend that runs pattern is blocked by the given backend.
	waiting := func(t *testing.T, blocker int, pattern string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			var n int
			if err := db.QueryRow(`select count(*) from pg_stat_activity where $1 = any(pg_blocking_pids(pid)) and query ilike $2`, blocker, pattern).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				return
			}
		}
		t.Fatalf("nothing matching %s waits for backend %d", pattern, blocker)
	}
	begin := func(t *testing.T) (*sql.Tx, int) {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		var pid int
		if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return tx, pid
	}

	t.Run("control_current_permission", func(t *testing.T) { reset(); want(t, save(true), "applied", after) })
	t.Run("off_revoked_after_the_decision", func(t *testing.T) { reset(); exec(revoke); want(t, save(false), "applied", after) })
	t.Run("revoked_after_the_decision", func(t *testing.T) { reset(); exec(revoke); want(t, save(true), "revoked", before) })
	for _, commit := range []bool{true, false} {
		name, answer, row := "revoker_first_commits", "revoked", before
		if !commit {
			name, answer, row = "revoker_first_rolls_back", "applied", after
		}
		t.Run(name, func(t *testing.T) {
			reset()
			tx, pid := begin(t)
			defer tx.Rollback()
			if _, err := tx.Exec(revoke); err != nil {
				t.Fatal(err)
			}
			done := make(chan string, 1)
			go func() { done <- save(true) }()
			waiting(t, pid, "%lock_authority%")
			if commit {
				err = tx.Commit()
			} else {
				err = tx.Rollback()
			}
			if err != nil {
				t.Fatal(err)
			}
			want(t, <-done, answer, row)
		})
	}
	t.Run("save_first_the_revocation_waits", func(t *testing.T) {
		reset()
		tx, pid := begin(t)
		defer tx.Rollback()
		if _, err := tx.Exec(`select 1 from public.order_lines where order_line_id=3 for update`); err != nil {
			t.Fatal(err)
		}
		saved := make(chan string, 1)
		go func() { saved <- save(true) }()
		waiting(t, pid, "update%order_lines%")
		var savePid int
		if err := db.QueryRow(`select pid from pg_stat_activity where $1 = any(pg_blocking_pids(pid)) limit 1`, pid).Scan(&savePid); err != nil {
			t.Fatal(err)
		}
		revoked := make(chan error, 1)
		start := time.Now()
		go func() { _, err := db.Exec(revoke); revoked <- err }()
		waiting(t, savePid, "update proposal_authority%")
		// The business row lock now also delays the revocation.
		time.Sleep(700 * time.Millisecond)
		select {
		case <-revoked:
			t.Fatal("the revocation did not wait")
		default:
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		want(t, <-saved, "applied", after)
		if err := <-revoked; err != nil {
			t.Fatal(err)
		}
		t.Logf("the revocation waited %v, as long as the save waited for its row", time.Since(start).Round(100*time.Millisecond))
		want(t, save(true), "revoked", after)
	})
	t.Run("scope_condition_still_applies", func(t *testing.T) {
		reset()
		exec(`update public.order_lines set order_id=1002 where order_line_id=3`)
		want(t, save(true), "conflict", "3|1002|2|C-300|5.00|0.00||v1")
	})
}
