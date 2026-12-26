//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The four new log lines and the table of record
// states, on order lines through the normal Host.

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func review03uLogged(f func()) []string {
	var seen review03zLog
	log.SetOutput(&seen)
	f()
	log.SetOutput(os.Stderr)
	seen.Lock()
	defer seen.Unlock()
	out := []string{}
	for _, line := range strings.Split(seen.String(), "\n") {
		if len(line) > 20 {
			out = append(out, line[20:]) // without the time
		}
	}
	return out
}

func TestReview03UStatesAndLogs(t *testing.T) {
	var effect error
	h := review03zStart(t, webHostWiring{hostEffect: func(context.Context, string, string) error { return effect }})
	const table = review03hReceipts
	stored := fmt.Errorf("read limit: %w", &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type numeric: "STORED-VALUE-9911"`})
	saveMode := func(id, mode string) {
		h.exec(t, `delete from `+table, `update public.order_lines set unit_price=4826.50, row_version=1`)
		if mode != "" {
			h.headers = map[string]string{"X-Tei-Resume-Required": mode}
		}
		got := h.post(t, "editor", id, false, review03zBody("3"))
		h.headers = nil
		if got.status != 200 {
			t.Fatalf("save with header %q: %s", mode, got)
		}
	}
	id := review03hAttempt(1)
	columns := `select coalesce((select (resume_request is not null)::int||''||(pending_owner is not null)::int from ` + table + `),'none')`
	for _, c := range []struct{ name, mode, change, want string }{
		{"no record", "2", `delete from ` + table, "none: list no, tab 409, original 409, notice 409 -> none"},
		{"header 2", "2", ``, "11: list yes, tab 200, original 200, notice 200 -> 10"},
		{"header 1", "1", ``, "10: list no, tab 200, original 200, notice 200 -> 10"},
		{"no header", "", ``, "00: list no, tab 409, original 200, notice 409 -> 00"},
		{"cleared", "2", `update ` + table + ` set resume_request=null, pending_owner=null`, "00: list no, tab 409, original 200, notice 409 -> 00"},
		{"pending_owner alone", "2", `update ` + table + ` set resume_request=null`, "01: list no, tab 409, original 200, notice 409 -> 01"},
	} {
		saveMode(id, c.mode)
		if c.change != "" {
			h.exec(t, c.change)
		}
		before := h.one(t, columns)
		listed := "no"
		if strings.Contains(review03zList(t, h), id) {
			listed = "yes"
		}
		tab := h.post(t, "editor", id, true, review03zResume)
		original := h.post(t, "editor", id, true, review03zBody("3"))
		notice := h.post(t, "editor", id, true, review03zAck)
		review03zIs(t, c.name, fmt.Sprintf("%s: list %s, tab %d, original %d, notice %d -> %s", before, listed, tab.status, original.status, notice.status, h.one(t, columns)), c.want)
	}

	// The kept request says the same with other bytes: the notice finds no row, and no error.
	saveMode(id, "2")
	h.exec(t, `update `+table+` set resume_request=convert_to(replace(convert_from(resume_request,'UTF8'),'":','": '),'UTF8')`)
	var got review03hAnswer
	lines := review03uLogged(func() { got = h.post(t, "editor", id, true, review03zAck) })
	t.Logf("RESULT notice that matches no row: %s, log %q", got, lines)

	saveMode(id, "2")
	for _, c := range []struct {
		name string
		err  error
	}{{"denied", errHostEffectDenied}, {"database error", stored}, {"canceled", context.Canceled}} {
		effect = c.err
		for _, ask := range []struct {
			name string
			f    func() review03hAnswer
		}{
			{"save", func() review03hAnswer { return h.post(t, "editor", review03hAttempt(2), false, review03zBody("2")) }},
			{"lookup", func() review03hAnswer { return h.post(t, "editor", id, true, review03zResume) }},
			{"list", func() review03hAnswer { return h.post(t, "editor", "", true, map[string]any{"pending": true}) }},
		} {
			lines := review03uLogged(func() { got = ask.f() })
			t.Logf("RESULT check %s, %s: %s, log %q", c.name, ask.name, strings.TrimSpace(got.raw), lines)
			if len(lines) == 0 || strings.Contains(strings.Join(lines, ""), "9911") {
				t.Errorf("%s, %s: no reason, or a stored value", c.name, ask.name)
			}
		}
	}

	// One search while the permission is denied: the lines it writes. Real saves, not copies.
	effect = nil
	h.exec(t, `delete from `+table)
	const saves = 300
	for n := range saves {
		h.exec(t, `update public.order_lines set unit_price=4826.50, row_version=1`)
		if got := review03zSave(t, h, review03hAttempt(1000+n), "3"); got.status != 200 {
			t.Fatal(got)
		}
	}
	for _, c := range []struct {
		name string
		err  error
	}{{"allowed", nil}, {"denied", errHostEffectDenied}, {"database error", stored}} {
		effect = c.err
		start := time.Now()
		lines := review03uLogged(func() { got = h.post(t, "editor", "", true, map[string]any{"pending": true}) })
		t.Logf("RESULT one search over %d own saves, %s: http %d, %d log lines, %d ms", saves, c.name, got.status, len(lines), time.Since(start).Milliseconds())
	}
}
