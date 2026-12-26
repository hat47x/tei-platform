//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The list of a person's own unacknowledged saves:
// who sees what, what clearing the kept request does to it, and what it costs.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReview03XPendingList(t *testing.T) {
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{})
	const table = review03hReceipts
	h.exec(t, `alter table `+table+` add column resume_request bytea`)
	b := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
	reset := func() {
		h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+table)
	}
	save := func(id, mode string) review03hAnswer {
		h.headers = map[string]string{"X-Tei-Resume-Required": mode}
		defer func() { h.headers = nil }()
		return h.post(t, "editor", id, false, b)
	}
	list := func(person string) string {
		got := h.post(t, person, "", true, map[string]any{"pending": true})
		var answer struct{ Attempts []string }
		_ = json.Unmarshal([]byte(got.raw), &answer)
		if got.status != 200 {
			return got.String()
		}
		return strings.Join(answer.Attempts, ",")
	}
	is := func(what, got, want string) {
		t.Helper()
		t.Logf("RESULT %s: %q", what, got)
		if got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	resume, ack := map[string]any{"resume": true}, map[string]any{"acknowledge": true}
	id := review03hAttempt(1)

	for _, schema := range []struct{ name, sql string }{{"no pending column", ""}, {"pending column NOT NULL", `alter table ` + table + ` add column pending_owner text not null default ''`}} {
		reset()
		if schema.sql != "" {
			h.exec(t, schema.sql)
		}
		is(schema.name+", save", save(id, "2").String(), "503 rejected RECEIPT_UNAVAILABLE")
		is(schema.name+", row and receipts", h.line(t, "3")+" "+h.receipts(t), "0.00 v1 0")
	}
	h.exec(t, `alter table `+table+` drop column pending_owner`, `alter table `+table+` add column pending_owner text`)

	reset()
	is("list before a save", list("editor"), "")
	is("save", save(id, "2").String(), "200 applied ")
	is("list by the same person", list("editor"), id)
	is("list by another person with the same permission", list("editor2"), "")
	is("acknowledge by another person", h.post(t, "editor2", id, true, ack).String(), "409 unknown LOOKUP_NOT_RECORDED")
	is("list with a filter from the caller", h.post(t, "editor", "", true, map[string]any{"pending": true, "subject": "x"}).String(), "400 rejected INVALID_ATTEMPT")
	is("the list alone acknowledges nothing", h.one(t, `select count(pending_owner)::text from `+table), "1")
	h.exec(t, `update public.order_lines set unit_price=99, row_version=9 where order_line_id=3`)
	is("list after another change of the row", list("editor"), id)
	is("acknowledge", h.post(t, "editor", id, true, ack).String(), "200 acknowledged ")
	is("list after it", list("editor"), "")
	mark := h.one(t, `select xmin::text from `+table)
	is("acknowledge again", h.post(t, "editor", id, true, ack).String(), "200 acknowledged ")
	is("the second one writes nothing", h.one(t, `select xmin::text from `+table), mark)
	is("resume after the acknowledgement", h.post(t, "editor", id, true, resume).String(), "200 applied LOOKUP_CONFIRMED")

	reset()
	is("save as an older screen", save(id, "1").String(), "200 applied ")
	is("list", list("editor"), "")

	// The kept request is cleared after its time, as the retention proposal has it.
	reset()
	is("save", save(id, "2").String(), "200 applied ")
	h.exec(t, `update `+table+` set resume_request=null, pending_owner=null`)
	is("list after the kept request was cleared", list("editor"), "")
	is("acknowledge after it", h.post(t, "editor", id, true, ack).String(), "409 unknown LOOKUP_NOT_RECORDED")
	is("rows left in the private index", h.one(t, `select count(pending_owner)::text from `+table), "0")
	is("lookup with the original request", h.post(t, "editor", id, true, b).String(), "200 applied LOOKUP_CONFIRMED")

	// What such rows cost: each is checked again through the protected route on every search.
	timed := func(what string) {
		start := time.Now()
		got := list("editor")
		t.Logf("RESULT %s: %d ms, %d shown", what, time.Since(start).Milliseconds(), len(strings.Fields(strings.ReplaceAll(got, ",", " "))))
	}
	timed("one search, 1 cleared row")
	copies := func(from, to int) string {
		return `insert into ` + table + ` (operation_id, owner, generation, application, pattern, applied, pending_owner)
			select lpad(to_hex(n),32,'0'), owner, generation, application, pattern, applied, pending_owner from ` + table + `, generate_series(` +
			itoa03x(from) + `,` + itoa03x(to) + `) n where operation_id='` + id + `'`
	}
	h.exec(t, copies(100000, 100999))
	timed("one search, 1001 cleared rows")
	h.exec(t, copies(200000, 203999))
	timed("one search, 5001 cleared rows")
	statements, _ := h.wire.seen()
	t.Logf("RESULT database statements seen so far: %d", len(statements))
}

func itoa03x(n int) string { raw, _ := json.Marshal(n); return string(raw) }
