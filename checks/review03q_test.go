//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). One save breaks at a different point each time. The
// answer, the rows an independent connection counts, the lookup, and a second save
// decided on the same version were written down before the run.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestReview03QWhichFailuresLeaveNothing(t *testing.T) {
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{hostEffect: func(context.Context, string, string) error { return nil }})
	clear := func() {
		h.exec(t, `drop trigger if exists review03q_fault on public.order_lines`, `drop trigger if exists review03q_fault on `+review03hReceipts,
			`drop trigger if exists review03q_audit on public.order_lines`, `drop function if exists public.review03q_fault()`,
			`drop function if exists public.review03q_audit()`, `drop table if exists public.review03q_log`)
	}
	t.Cleanup(clear)
	const failed, unknown = "COMMAND_EXECUTION_FAILED", "COMMAND_EFFECT_UNKNOWN"
	fault := func(on, when, act string) []string {
		return []string{`create function public.review03q_fault() returns trigger language plpgsql as $$ begin ` + act + ` return new; end $$`,
			`create ` + when + ` on ` + on + ` for each row execute function public.review03q_fault()`}
	}
	const lines = "public.order_lines"
	const atUpdate, atReceipt = "trigger review03q_fault before update", "trigger review03q_fault before insert"
	late := func(on, act string) []string {
		return []string{fault(on, "", act)[0], `create constraint trigger review03q_fault after insert on ` + on +
			` deferrable initially deferred for each row execute function public.review03q_fault()`}
	}
	raise := func(code string) string { return `raise exception 'x' using errcode = '` + code + `';` }
	const cancel, kill = `perform pg_cancel_backend(pg_backend_pid()); perform pg_sleep(1);`, `perform pg_terminate_backend(pg_backend_pid()); perform pg_sleep(1);`
	for i, c := range []struct {
		name      string
		faults    []string
		cut       string
		before    bool
		status    int
		state     string
		code      string
		committed string
	}{
		{"UPDATE raises P0001", fault(lines, atUpdate, raise("P0001")), "", false, 400, "rejected", failed, "0"},
		{"UPDATE raises 40001", fault(lines, atUpdate, raise("40001")), "", false, 400, "rejected", failed, "0"},
		{"UPDATE raises 08006", fault(lines, atUpdate, raise("08006")), "", false, 400, "rejected", failed, "0"},
		{"UPDATE is cancelled", fault(lines, atUpdate, cancel), "", false, 400, "rejected", failed, "0"},
		{"backend ends in UPDATE", fault(lines, atUpdate, kill), "", false, 400, "rejected", failed, "0"},
		{"connection cut before UPDATE", nil, "update ", true, 400, "rejected", failed, "0"},
		{"connection cut after UPDATE", nil, "update ", false, 400, "rejected", failed, "0"},
		{"receipt raises P0001", fault(review03hReceipts, atReceipt, raise("P0001")), "", false, 400, "rejected", failed, "0"},
		{"backend ends in the receipt", fault(review03hReceipts, atReceipt, kill), "", false, 400, "rejected", failed, "0"},
		{"connection cut after the receipt", nil, "insert into ", false, 400, "rejected", failed, "0"},
		{"COMMIT raises 23505", late(review03hReceipts, raise("23505")), "", false, 502, "unknown", unknown, "0"},
		{"COMMIT is cancelled", late(review03hReceipts, cancel), "", false, 502, "unknown", unknown, "0"},
		{"backend ends in COMMIT", late(review03hReceipts, kill), "", false, 502, "unknown", unknown, "0"},
		{"connection cut before COMMIT", nil, "commit", true, 502, "unknown", unknown, "0"},
		{"connection cut after COMMIT", nil, "commit", false, 502, "unknown", unknown, "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			clear()
			h.exec(t, `delete from `+review03hReceipts, `update public.order_lines set unit_price=0, row_version=1`,
				`create table public.review03q_log (id bigserial)`,
				`create function public.review03q_audit() returns trigger language plpgsql as $$ begin insert into public.review03q_log default values; return new; end $$`,
				`create trigger review03q_audit after update on public.order_lines for each row execute function public.review03q_audit()`)
			h.exec(t, c.faults...)
			body := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
			a, b := review03hAttempt(700+2*i), review03hAttempt(701+2*i)
			h.wire.arm(c.cut, c.before)
			got := h.post(t, "editor", a, false, body)
			if _, cuts := h.wire.seen(); c.cut != "" && cuts != 1 {
				t.Errorf("cut %d times", cuts)
			}
			h.wire.arm("", false)
			review03hWant(t, "save", got, c.status, c.state, c.code)
			count := func(want string) {
				t.Helper()
				n, r := h.one(t, `select count(*)::text from public.review03q_log`), h.receipts(t)
				t.Logf("RESULT committed updates %s, receipts %s, row %s", n, r, h.line(t, "3"))
				if n != want || r != want {
					t.Errorf("committed %s, receipts %s, want %s", n, r, want)
				}
			}
			count(c.committed)
			h.exec(t, `drop trigger if exists review03q_fault on public.order_lines`, `drop trigger if exists review03q_fault on `+review03hReceipts)
			if c.committed == "1" {
				review03hWant(t, "lookup", h.post(t, "editor", a, true, body), 200, "applied", "LOOKUP_CONFIRMED")
				review03hWant(t, "second save", h.post(t, "editor", b, false, body), 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
			} else {
				review03hWant(t, "lookup", h.post(t, "editor", a, true, body), 409, "unknown", "LOOKUP_NOT_RECORDED")
				review03hWant(t, "second save", h.post(t, "editor", b, false, body), 200, "applied", "")
				review03hWant(t, "the first again, late", h.post(t, "editor", a, false, body), 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
			}
			count("1")
		})
	}
}

// RAISE can fill the object names. It cannot choose the source file that
// PostgreSQL reports, so the file tells a real constraint from a raised one.
func TestReview03QWhereTheNamesComeFrom(t *testing.T) {
	db := normalStartDB(t)
	exec := func(statement string) error { _, err := db.Exec(statement); return err }
	drop := `drop table if exists review03q_child, review03q_parent; drop domain if exists review03q_domain`
	t.Cleanup(func() { _ = exec(drop) })
	for _, statement := range []string{drop, `create domain review03q_domain as int constraint review03q_positive check (value > 0)`,
		`create table review03q_parent (k int primary key, n int not null check (n > 0), d review03q_domain, r int4range, exclude using gist (r with &&))`,
		`create table review03q_child (k int references review03q_parent)`, `insert into review03q_parent values (1, 1, 1, '[1,5)')`} {
		if err := exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	real := map[string]bool{"nbtinsert.c": true, "execMain.c": true, "execIndexing.c": true, "ri_triggers.c": true, "execExprInterp.c": true, "domains.c": true}
	raised := func(code string) string {
		return `do $$ begin raise exception 'x' using errcode = '` + code + `', constraint = 'ACME-secret', column = 'ACME-secret', table = 'ACME-secret', schema = 'ACME-secret'; end $$`
	}
	for _, c := range []struct {
		name, statement string
		want            bool
	}{
		{"unique", `insert into review03q_parent values (1, 1, 1, '[7,8)')`, true},
		{"not null", `insert into review03q_parent values (2, null, 1, '[7,8)')`, true},
		{"check", `insert into review03q_parent values (2, 0, 1, '[7,8)')`, true},
		{"domain", `insert into review03q_parent values (2, 1, 0, '[7,8)')`, true},
		{"exclusion", `insert into review03q_parent values (2, 1, 1, '[2,3)')`, true},
		{"foreign key", `insert into review03q_child values (9)`, true},
		{"raised P0001", raised("P0001"), false},
		{"raised 23505", raised("23505"), false},
		{"raised 23514", raised("23514"), false},
	} {
		var e *pgconn.PgError
		if !errors.As(exec(c.statement), &e) {
			t.Errorf("%s: no database error", c.name)
			continue
		}
		t.Logf("RESULT names %s | %s file=%s routine=%s | table=%s column=%s constraint=%s", c.name, e.Code, e.File, e.Routine, e.TableName, e.ColumnName, e.ConstraintName)
		if real[e.File] != c.want {
			t.Errorf("%s: %s", c.name, e.File)
		}
	}
}
