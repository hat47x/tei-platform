//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). Where 400 TIMEOUT comes from. The first scene uses the
// Host as it is. The others put a deadline on the request, as a gateway inside the
// process could; deadline.sh wraps the Host's handler for them.

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var review03sLimit atomic.Int64

func review03sDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if limit := time.Duration(review03sLimit.Load()); limit > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

func TestReview03SWhereATimeoutComesFrom(t *testing.T) {
	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("the DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("connect_timeout", "2")
	dsn.RawQuery = query.Encode()
	t.Setenv("TEI_TEST_POSTGRES_DSN", dsn.String())
	var before atomic.Value
	before.Store(func() {})
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{hostEffect: func(context.Context, string, string) error {
			before.Load().(func())()
			return nil
		}})
	clear := func() {
		h.exec(t, `drop trigger if exists review03s_audit on public.order_lines`, `drop trigger if exists review03s_late on `+review03hReceipts,
			`drop function if exists public.review03s_audit()`, `drop function if exists public.review03s_late()`, `drop table if exists public.review03s_log`)
	}
	t.Cleanup(clear)
	setHold := func(gate chan struct{}) { h.wire.mu.Lock(); h.wire.hold = gate; h.wire.mu.Unlock() }
	lock := func(statement string, args ...any) func() {
		tx, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(statement, args...); err != nil {
			t.Fatal(err)
		}
		return func() { _ = tx.Rollback() }
	}
	const second = int64(time.Second)
	for i, c := range []struct {
		name   string
		limit  int64
		status int
		state  string
		code   string
		wrote  string // "": either, but the row, the receipt and the lookup agree
		update bool   // the UPDATE reached the wire
	}{
		{"no new database connection", 0, 400, "rejected", "TIMEOUT", "0", false},
		{"UPDATE waits for the row", second, 400, "rejected", "TIMEOUT", "0", true},
		{"the receipt waits", second, 400, "rejected", "TIMEOUT", "0", true},
		{"COMMIT never arrives", second, 502, "unknown", "COMMAND_EFFECT_UNKNOWN", "0", true},
		{"COMMIT is done, its answer never comes", second, 502, "unknown", "COMMAND_EFFECT_UNKNOWN", "1", true},
		{"COMMIT is still working", second, 502, "unknown", "COMMAND_EFFECT_UNKNOWN", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			clear()
			h.exec(t, `delete from `+review03hReceipts, `update public.order_lines set unit_price=0, row_version=1`,
				`create table public.review03s_log (id bigserial)`,
				`create function public.review03s_audit() returns trigger language plpgsql as $$ begin insert into public.review03s_log default values; return new; end $$`,
				`create trigger review03s_audit after update on public.order_lines for each row execute function public.review03s_audit()`)
			a, b := review03hAttempt(800+2*i), review03hAttempt(801+2*i)
			body := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
			gate, undo := make(chan struct{}), func() {}
			h.wire.arm("", false)
			switch i {
			case 0:
				before.Store(func() { h.wire.silence(gate) })
			case 1:
				undo = lock(`select 1 from public.order_lines where order_line_id=3 for update`)
			case 2:
				undo = lock(`insert into `+review03hReceipts+` (operation_id, owner, generation, application, pattern, applied) values ($1,'x',1,'x','x','[]')`, a)
			case 3, 4:
				setHold(gate)
				h.wire.arm("commit", i == 3)
			case 5:
				h.exec(t, `create function public.review03s_late() returns trigger language plpgsql as $$ begin perform pg_sleep(2); return new; end $$`,
					`create constraint trigger review03s_late after insert on `+review03hReceipts+` deferrable initially deferred for each row execute function public.review03s_late()`)
			}
			review03sLimit.Store(c.limit)
			started := time.Now()
			got := h.post(t, "editor", a, false, body)
			took := time.Since(started).Round(100 * time.Millisecond)
			review03sLimit.Store(0)
			before.Store(func() {})
			seen, cuts := h.wire.seen()
			close(gate)
			undo()
			setHold(nil)
			if i == 0 {
				h.wire.mu.Lock()
				h.wire.stall = nil
				h.wire.mu.Unlock()
			}
			h.wire.arm("", false)
			sent := false
			for _, statement := range seen {
				if _, text, _ := strings.Cut(statement, " "); strings.HasPrefix(text, "update ") {
					sent = true
				}
			}
			t.Logf("RESULT after %s | UPDATE sent=%v | held=%d | %s", took, sent, cuts, strings.TrimSpace(got.raw))
			review03hWant(t, "save", got, c.status, c.state, c.code)
			if sent != c.update {
				t.Errorf("UPDATE sent=%v, want %v", sent, c.update)
			}
			// The Host's session must be over before the rows are counted.
			for end := time.Now().Add(6 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if h.one(t, `select count(*)::text from pg_stat_activity where datname=current_database() and pid<>pg_backend_pid() and (state='active' or state like 'idle in transaction%')`) == "0" {
					break
				}
			}
			n, r := h.one(t, `select count(*)::text from public.review03s_log`), h.receipts(t)
			t.Logf("RESULT committed updates %s, receipts %s, row %s", n, r, h.line(t, "3"))
			if n != r || (c.wrote != "" && n != c.wrote) {
				t.Errorf("committed %s, receipts %s, want %q", n, r, c.wrote)
			}
			h.exec(t, `drop trigger if exists review03s_late on `+review03hReceipts)
			if n == "1" {
				review03hWant(t, "lookup", h.post(t, "editor", a, true, body), 200, "applied", "LOOKUP_CONFIRMED")
				review03hWant(t, "second save", h.post(t, "editor", b, false, body), 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
			} else {
				review03hWant(t, "lookup", h.post(t, "editor", a, true, body), 409, "unknown", "LOOKUP_NOT_RECORDED")
				review03hWant(t, "second save", h.post(t, "editor", b, false, body), 200, "applied", "")
				review03hWant(t, "the first again, late", h.post(t, "editor", a, false, body), 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
			}
			if n := h.one(t, `select count(*)::text from public.review03s_log`); n != "1" {
				t.Errorf("committed %s in all, want 1", n)
			}
		})
	}
}
