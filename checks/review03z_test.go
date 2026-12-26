//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). A record written by the real earlier Host
// (be2a676c24, which kept the whole request), read by the candidate; the
// documented cleanup on each state of the two columns; what a failing check of
// the embedding Host writes to the log.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

const review03zColumns = `alter table ` + review03hReceipts + ` add column if not exists resume_request bytea, add column if not exists pending_owner text`

func review03zStart(t *testing.T, wiring webHostWiring) *review03hHost {
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", wiring)
	h.exec(t, review03zColumns, `update public.order_lines set unit_price=4826.50, row_version=1`)
	return h
}

func review03zBody(line string) map[string]any {
	return map[string]any{"order_line_id": line, "unit_price": "7351.25", "expected": map[string]string{"unit_price": "4826.50"}, "expectedVersion": "1"}
}

func review03zSave(t *testing.T, h *review03hHost, id, line string) review03hAnswer {
	h.headers = map[string]string{"X-Tei-Resume-Required": "2"}
	defer func() { h.headers = nil }()
	return h.post(t, "editor", id, false, review03zBody(line))
}

func review03zList(t *testing.T, h *review03hHost) string {
	got := h.post(t, "editor", "", true, map[string]any{"pending": true})
	var answer struct{ Attempts []string }
	_ = json.Unmarshal([]byte(got.raw), &answer)
	if got.status != 200 {
		return got.String()
	}
	return "[" + strings.Join(answer.Attempts, ",") + "]"
}

func review03zIs(t *testing.T, what, got, want string) {
	t.Helper()
	t.Logf("RESULT %s: %s", what, got)
	if got != want {
		t.Errorf("%s: got %s, want %s", what, got, want)
	}
}

var review03zResume, review03zAck = map[string]any{"resume": true}, map[string]any{"acknowledge": true}

const review03zRow = `select to_jsonb(r)::text from ` + review03hReceipts + ` r where operation_id='%s'`

type review03zKept struct{ Row, Revision, Database string }

func TestReview03ZOldWrites(t *testing.T) {
	h := review03zStart(t, webHostWiring{})
	id := review03hAttempt(1)
	review03hWant(t, "earlier Host, save", review03zSave(t, h, id, "3"), 200, "applied", "")
	t.Logf("RESULT earlier Host, kept: %s", h.one(t, `select convert_from(resume_request,'UTF8') from `+review03hReceipts))
	review03hWant(t, "earlier Host, resume", h.post(t, "editor", id, true, review03zResume), 200, "applied", "LOOKUP_CONFIRMED")
	review03zIs(t, "earlier Host, list", review03zList(t, h), "["+id+"]")
	raw, _ := json.Marshal(review03zKept{h.one(t, fmt.Sprintf(review03zRow, id)), h.revision, h.one(t, `select current_database()||system_identifier from pg_control_system()`)})
	if err := os.WriteFile(os.Getenv("REVIEW_OLD_ROW"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReview03ZNewReads(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("REVIEW_OLD_ROW"))
	if err != nil {
		t.Fatal(err)
	}
	var old review03zKept
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	h := review03zStart(t, webHostWiring{})
	review03zIs(t, "same generation and database as the earlier Host",
		fmt.Sprint(h.revision == old.Revision, h.one(t, `select current_database()||system_identifier from pg_control_system()`) == old.Database), "true true")
	if _, err := h.db.Exec(`insert into `+review03hReceipts+` select * from jsonb_populate_record(null::`+review03hReceipts+`,$1::jsonb)`, old.Row); err != nil {
		t.Fatal(err)
	}
	h.exec(t, `update public.order_lines set unit_price=7351.25, row_version=2 where order_line_id=3`)
	was, now := review03hAttempt(1), review03hAttempt(2)
	before := h.one(t, fmt.Sprintf(review03zRow, was))
	review03hWant(t, "new save of another row", review03zSave(t, h, now, "2"), 200, "applied", "")
	review03zIs(t, "list", review03zList(t, h), "["+now+"]")
	review03hWant(t, "earlier record, resume", h.post(t, "editor", was, true, review03zResume), 409, "unknown", "LOOKUP_NOT_RECORDED")
	review03hWant(t, "earlier record, original request", h.post(t, "editor", was, true, review03zBody("3")), 409, "unknown", "LOOKUP_NOT_RECORDED")
	review03hWant(t, "earlier record, acknowledge", h.post(t, "editor", was, true, review03zAck), 409, "unknown", "LOOKUP_NOT_RECORDED")
	review03zIs(t, "earlier record unchanged", fmt.Sprint(h.one(t, fmt.Sprintf(review03zRow, was)) == before), "true")
	review03zIs(t, "earlier record still holds the typed price", h.one(t, `select (position('7351.25' in convert_from(resume_request,'UTF8'))>0)::text from `+review03hReceipts+` where operation_id='`+was+`'`), "true")
	// The same attempt sent again must not write twice.
	again := review03zSave(t, h, was, "3")
	t.Logf("RESULT earlier attempt sent again: %s, row %s", again, h.line(t, "3"))
	if h.line(t, "3") != "7351.25 v2" {
		t.Error("written twice")
	}
	review03hWant(t, "new record, resume", h.post(t, "editor", now, true, review03zResume), 200, "applied", "LOOKUP_CONFIRMED")
}

func TestReview03ZCleanup(t *testing.T) {
	h := review03zStart(t, webHostWiring{})
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(readme), "~~~sql\nUPDATE public.tei_update_receipts SET resume_request")
	statement, _, ok := strings.Cut(rest, "~~~")
	if !ok {
		t.Fatal("no cleanup in README.md")
	}
	id := review03hAttempt(10)
	review03hWant(t, "save", review03zSave(t, h, id, "3"), 200, "applied", "")
	copyRow := func(n int, request, owner, age string) {
		h.exec(t, fmt.Sprintf(`insert into %[1]s select (jsonb_populate_record(r, jsonb_build_object('operation_id','%[2]s','recorded_at',now()-interval '%[5]s') || '%[3]s'::jsonb || '%[4]s'::jsonb)).* from %[1]s r where operation_id='%[6]s'`,
			review03hReceipts, review03hAttempt(n), request, owner, age, id))
	}
	keep, noRequest, noOwner := `{}`, `{"resume_request":null}`, `{"pending_owner":null}`
	copyRow(11, keep, keep, "31 days")
	copyRow(12, noRequest, keep, "31 days")
	copyRow(13, keep, noOwner, "31 days")
	copyRow(14, noRequest, noOwner, "31 days")
	copyRow(15, noRequest, keep, "1 day")
	state := `select string_agg(right(operation_id,1)||':'||(resume_request is not null)::int||(pending_owner is not null)::int, ' ' order by operation_id) from ` + review03hReceipts
	t.Logf("RESULT request/owner kept before: %s", h.one(t, state))
	for i := 1; i <= 2; i++ {
		done, err := h.db.Exec("UPDATE public.tei_update_receipts SET resume_request" + statement)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := done.RowsAffected()
		t.Logf("RESULT cleanup %d changed %d rows, request/owner kept: %s", i, n, h.one(t, state))
	}
	review03hWant(t, "recent record, resume", h.post(t, "editor", id, true, review03zResume), 200, "applied", "LOOKUP_CONFIRMED")
	review03hWant(t, "recent record, original request", h.post(t, "editor", id, true, review03zBody("3")), 200, "applied", "LOOKUP_CONFIRMED")
}

type review03zLog struct {
	sync.Mutex
	bytes.Buffer
}

func (l *review03zLog) Write(p []byte) (int, error) { l.Lock(); defer l.Unlock(); return l.Buffer.Write(p) }

func TestReview03ZLog(t *testing.T) {
	fail := func(context.Context, string, string) error {
		return fmt.Errorf("read limit: %w", &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type numeric: "STORED-VALUE-9911"`})
	}
	h := review03zStart(t, webHostWiring{hostEffect: fail, targetEffect: fail})
	var seen review03zLog
	log.SetOutput(&seen)
	defer log.SetOutput(os.Stderr)
	got := review03zSave(t, h, review03hAttempt(20), "3")
	log.SetOutput(os.Stderr)
	seen.Lock()
	defer seen.Unlock()
	t.Logf("RESULT the embedding Host's check fails: %s, row %s, receipts %s", got, h.line(t, "3"), h.receipts(t))
	for _, line := range strings.Split(strings.TrimSpace(seen.String()), "\n") {
		t.Logf("RESULT log: %s", line)
	}
	t.Logf("RESULT stored value in the answer %t, in the log %t", strings.Contains(got.raw, "9911"), strings.Contains(seen.String(), "9911"))
}
