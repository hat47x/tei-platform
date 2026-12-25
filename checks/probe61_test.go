//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Expectations written before the run: with a version the second save of the same
// shown row is refused; without one, a save that keeps the value does not consume it.
func TestProbe61(t *testing.T) {
	for _, versioned := range []bool{true, false} {
		name := "with a version"
		if !versioned {
			name = "without a version"
		}
		t.Run(name, func(t *testing.T) {
			root := normalStartWorkspace(t)
			if !versioned {
				path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				const line = "    version sales.order_line.version\n"
				if strings.Count(string(raw), line) != 1 {
					t.Fatal("shape")
				}
				if err := os.WriteFile(path, []byte(strings.Replace(string(raw), line, "", 1)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			g := &review03iGate{}
			h := review03hStart(t, root, normalStartOperationID, normalStartHostAction, "/order-lines/unit-price", "development/sales/sales_core.order_line", g.wiring())
			h.exec(t, `drop table if exists public.probe61_log`, `create table public.probe61_log(id bigserial, old_price numeric, new_price numeric)`,
				`create or replace function public.probe61() returns trigger language plpgsql as $$ begin insert into public.probe61_log(old_price,new_price) values(old.unit_price,new.unit_price); return new; end $$`,
				`drop trigger if exists probe61 on public.order_lines`, `create trigger probe61 after update on public.order_lines for each row execute function public.probe61()`)
			defer h.exec(t, `drop trigger if exists probe61 on public.order_lines`, `drop table if exists public.probe61_log`, `drop function if exists public.probe61()`)
			body := func(price string) map[string]any {
				b := map[string]any{"order_line_id": "3", "unit_price": price, "expected": map[string]string{"unit_price": "0"}}
				if versioned {
					b["expectedVersion"] = "1"
				}
				return b
			}
			reset := func() {
				h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+review03hReceipts, `delete from public.probe61_log`)
				g.set(nil)
			}
			for i, price := range []string{"25", "0"} {
				kind := []string{"value changed", "value kept"}[i]
				t.Run(kind, func(t *testing.T) {
					reset()
					a := h.post(t, "editor", review03hAttempt(700+10*i), false, body(price))
					b := h.post(t, "editor", review03hAttempt(701+10*i), false, body(price))
					t.Logf("RESULT %s / %s: first %s, second %s, updates %s, receipts %s", name, kind, a, b, h.one(t, `select count(*)::text from public.probe61_log`), h.receipts(t))
				})
				t.Run(kind+", first delayed past the release", func(t *testing.T) {
					reset()
					tx, err := h.db.Begin()
					if err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(`select 1 from public.order_lines where order_line_id=3 for update`); err != nil {
						t.Fatal(err)
					}
					first := make(chan review03hAnswer, 1)
					id := review03hAttempt(702 + 10*i)
					go func() { first <- h.post(t, "editor", id, false, body(price)) }()
					h.waitLocked(t, 1)
					look := h.post(t, "editor", id, true, body(price))
					second := make(chan review03hAnswer, 1)
					go func() { second <- h.post(t, "editor", review03hAttempt(703+10*i), false, body(price)) }()
					h.waitLocked(t, 2)
					time.Sleep(50 * time.Millisecond)
					_ = tx.Rollback()
					t.Logf("RESULT %s / %s delayed: lookup %s, first %s, second %s, updates %s, receipts %s", name, kind, look, <-first, <-second, h.one(t, `select count(*)::text from public.probe61_log`), h.receipts(t))
				})
			}
		})
	}
}
