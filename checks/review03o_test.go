//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). Two attempts decided on the same screen, the first one
// held before its UPDATE until the second one has finished. A trigger counts the
// committed updates on another connection.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReview03OTwoAttemptsFromOneScreen(t *testing.T) {
	for _, c := range []struct {
		name      string
		versioned bool
		price     string
		want      string
	}{
		{"version, value changed", true, "25", "1"},
		{"version, value kept", true, "0", "1"},
		{"no version, value changed", false, "25", "1"},
		{"no version, value kept", false, "0", "2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := normalStartWorkspace(t)
			if !c.versioned {
				path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				text := strings.Replace(string(raw), "    version sales.order_line.version\n", "", 1)
				if text == string(raw) {
					t.Fatal("no version to drop")
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			next, reached, gate := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
			h := review03hStart(t, root, normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
				"development/sales/sales_core.order_line", webHostWiring{hostEffect: func(context.Context, string, string) error {
					select {
					case <-next:
						close(reached)
						<-gate
					default:
					}
					return nil
				}})
			h.exec(t, `drop table if exists public.review03o_audit`, `create table public.review03o_audit (id bigserial, caption text)`,
				`create or replace function public.review03o_audit() returns trigger as $$ begin insert into public.review03o_audit(caption) values (new.unit_price::text); return new; end $$ language plpgsql`,
				`create trigger review03o_audit after update on public.order_lines for each row execute function public.review03o_audit()`)
			t.Cleanup(func() {
				_, _ = h.db.Exec(`drop trigger if exists review03o_audit on public.order_lines; drop table if exists public.review03o_audit; drop function if exists public.review03o_audit()`)
			})
			body := map[string]any{"order_line_id": "3", "unit_price": c.price, "expected": map[string]string{"unit_price": "0"}}
			if c.versioned {
				body["expectedVersion"] = "1"
			}
			first := make(chan review03hAnswer, 1)
			a, b := review03hAttempt(601), review03hAttempt(602)
			next <- struct{}{}
			go func() { first <- h.post(t, "editor", a, false, body) }()
			select {
			case <-reached:
			case <-time.After(10 * time.Second):
				t.Fatal("the first save never reached the Host")
			}
			review03hWant(t, "lookup of the first", h.post(t, "editor", a, true, body), 409, "unknown", "LOOKUP_NOT_RECORDED")
			t.Logf("RESULT second save: %s", h.post(t, "editor", b, false, body))
			close(gate)
			select {
			case got := <-first:
				t.Logf("RESULT first save: %s", got)
			case <-time.After(15 * time.Second):
				t.Fatal("the first save never answered")
			}
			got := h.one(t, `select count(*)::text from public.review03o_audit`)
			t.Logf("RESULT committed updates: %s, receipts %s", got, h.receipts(t))
			if got != c.want {
				t.Errorf("committed %s, want %s", got, c.want)
			}
		})
	}
}
