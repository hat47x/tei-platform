//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"testing"
)

type probe62Log struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *probe62Log) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *probe62Log) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.b.String()
	l.b.Reset()
	return s
}

// Expected before the run: no scene puts the stored text into the log or the answer,
// and a failure still names its SQLSTATE in the log.
func TestProbe62(t *testing.T) {
	const secret = "secret-4711"
	out := &probe62Log{}
	before := log.Writer()
	log.SetOutput(out)
	defer log.SetOutput(before)
	g := &review03iGate{}
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", g.wiring())
	g.set(nil)
	h.exec(t, `create or replace function public.probe62() returns trigger language plpgsql as $$ begin raise exception 'row holds `+secret+`' using errcode = tg_argv[0], detail = 'Key (note)=(`+secret+`)'; end $$`)
	body := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
	n := 0
	for _, table := range []string{"public.order_lines", review03hReceipts} {
		for _, state := range []string{"P0001", "23514", "23505", "40001", "57014"} {
			for _, deferred := range []bool{false, true} {
				for _, attempt := range []bool{true, false} {
					if !attempt && table == review03hReceipts {
						continue
					}
					n++
					h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+review03hReceipts)
					kind := `create trigger probe62 before insert or update on ` + table + ` for each row execute function public.probe62('` + state + `')`
					if deferred {
						kind = `create constraint trigger probe62 after insert or update on ` + table + ` deferrable initially deferred for each row execute function public.probe62('` + state + `')`
					}
					h.exec(t, kind)
					id := ""
					if attempt {
						id = review03hAttempt(800 + n)
					}
					out.take()
					got := h.post(t, "editor", id, false, body)
					logged := out.take()
					h.exec(t, `drop trigger probe62 on `+table)
					raw, _ := json.Marshal(got.answer)
					row := h.one(t, `select unit_price||' v'||row_version from public.order_lines where order_line_id=3`)
					t.Logf("RESULT %s %s deferred=%t attempt=%t: %d %s row %s | log %q", table, state, deferred, attempt, got.status, got.answer.Code, row, strings.TrimSpace(logged))
					if strings.Contains(logged+string(raw), secret) {
						t.Errorf("stored text left the database: %s", raw)
					}
					if logged != "" && !strings.Contains(logged, state) {
						t.Errorf("the log does not name %s", state)
					}
				}
			}
		}
	}
	g.set(errorWithSecret{})
	out.take()
	got := h.post(t, "editor", review03hAttempt(900), false, body)
	logged := out.take()
	raw, _ := json.Marshal(got.answer)
	t.Logf("RESULT permission check fails: %d %s | log %q", got.status, got.answer.Code, strings.TrimSpace(logged))
	if strings.Contains(logged+string(raw), secret) {
		t.Errorf("the permission check's text left the Host")
	}
	h.exec(t, `alter table `+review03hReceipts+` rename to probe62_moved`)
	got = h.post(t, "editor", review03hAttempt(901), true, body)
	logged = out.take()
	h.exec(t, `alter table public.probe62_moved rename to `+review03hReceipts[strings.LastIndex(review03hReceipts, ".")+1:])
	t.Logf("RESULT lookup without the table: %d %s | log %q", got.status, got.answer.Code, strings.TrimSpace(logged))
	h.exec(t, `drop function public.probe62()`)
}

type errorWithSecret struct{}

func (errorWithSecret) Error() string { return "row holds secret-4711" }
