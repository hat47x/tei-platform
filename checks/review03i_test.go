//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The receipt together with the permission check and the
// detail comparison inside the save: one transaction, one isolation, one refusal.

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"

	"tei/internal/command"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/workspace"
)

type review03iGate struct {
	mu     sync.Mutex
	answer error
	asked  int
	level  string
	xid    string
}

func (g *review03iGate) set(answer error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.answer, g.asked, g.level, g.xid = answer, 0, "", ""
}

func (g *review03iGate) confirm(ctx context.Context, tx *sql.Tx, _, _ string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked++
	if err := tx.QueryRowContext(ctx, `select current_setting('transaction_isolation'), pg_current_xact_id()::text`).Scan(&g.level, &g.xid); err != nil {
		return err
	}
	return g.answer
}

func (g *review03iGate) wiring() webHostWiring {
	return webHostWiring{
		hostEffect:    func(context.Context, string, string) error { return nil },
		confirmEffect: g.confirm,
	}
}

func review03iScenes(t *testing.T, h *review03hHost, g *review03iGate, level, row string, reset func(), body func(*testing.T) map[string]any) {
	state := func() string { return h.one(t, row) }
	for i, attempt := range []string{"", review03hAttempt(100)} {
		name := []string{"without an attempt", "with an attempt"}[i]
		t.Run("revoked inside the save, "+name, func(t *testing.T) {
			reset()
			g.set(errHostEffectDenied)
			before := state()
			got := h.post(t, "editor", attempt, false, body(t))
			t.Logf("RESULT %s: %s, asked %d at %q, row %s -> %s, receipts %s", name, got, g.asked, g.level, before, state(), h.receipts(t))
			if got.status != 403 || got.answer.Code != "COMMAND_UNAUTHORIZED" || g.asked != 1 || g.level != level || state() != before || h.receipts(t) != "0" {
				t.Errorf("want 403 COMMAND_UNAUTHORIZED, asked once at %q, nothing written", level)
			}
		})
	}
	t.Run("allowed: the check, the row and the receipt are one transaction", func(t *testing.T) {
		reset()
		g.set(nil)
		b, id := body(t), review03hAttempt(101)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
		receipt := h.one(t, `select xmin::text from `+review03hReceipts)
		written := h.one(t, strings.Replace(row, "select ", "select xmin::text||' '||", 1))
		t.Logf("RESULT check xid=%s receipt xmin=%s row=%s asked=%d level=%q", g.xid, receipt, written, g.asked, g.level)
		if g.asked != 1 || g.level != level || g.xid != receipt || !strings.HasPrefix(written, receipt+" ") {
			t.Error("not one transaction, or asked at another isolation")
		}
		review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
		g.set(errHostEffectDenied)
		got := h.post(t, "editor", id, true, b)
		t.Logf("RESULT lookup when only the check inside the save would refuse: %s, asked %d", got, g.asked)
	})
}

func TestReview03IReceiptAndPermissionOfAnOrderLine(t *testing.T) {
	g := &review03iGate{}
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", g.wiring())
	review03iScenes(t, h, g, "read committed", `select unit_price||' v'||row_version from public.order_lines where order_line_id=3`,
		func() {
			h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+review03hReceipts)
		},
		func(*testing.T) map[string]any {
			return map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
		})
}

func TestReview03IReceiptAndDetailDigestOfAnOrder(t *testing.T) {
	root := review03hHeaderWorkspace(t)
	g := &review03iGate{}
	h := review03hStart(t, root, "order_entry.update.sales.order", "order_entry.header_update_http", "/orders/status",
		"development/sales/sales_core.order", g.wiring())
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if update.DetailRelation == "" {
		t.Fatal("the fixture's standard update compares no detail rows")
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(h.db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	reset := func() {
		detailGuardReset(t, h.db)
		h.exec(t, `delete from `+review03hReceipts)
	}
	body := func(t *testing.T) map[string]any {
		t.Helper()
		digest, err := store.ReadDetailDigest(context.Background(), saveunit.DetailSetRef{
			Relation: update.DetailRelation, Target: "sales.order_line", Parent: "sales.order", 
			ParentKey: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order.order_id", Value: "1001"}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return map[string]any{"order_id": "1001", "status": "approved", "expected": map[string]string{"status": "draft"},
			"expectedVersion": "1", "detail_digest": digest}
	}
	review03iScenes(t, h, g, "read committed", `select status||' v'||row_version from public.orders where order_id=1001`, reset, body)

	t.Run("the shown digest is part of the attempt", func(t *testing.T) {
		reset()
		g.set(nil)
		b, id := body(t), review03hAttempt(110)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
		other := map[string]any{}
		for k, v := range b {
			other[k] = v
		}
		other["detail_digest"] = "sha256:" + strings.Repeat("0", 64)
		review03hWant(t, "lookup with another digest", h.post(t, "editor", id, true, other), 409, "unknown", "LOOKUP_NOT_RECORDED")
		review03hWant(t, "lookup with the shown digest", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	})

	t.Run("a changed line refuses the save and leaves no receipt", func(t *testing.T) {
		reset()
		g.set(nil)
		b, id := body(t), review03hAttempt(120)
		h.exec(t, `delete from public.order_lines where order_line_id=1`)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 409, "rejected", "SAVE_DETAIL_DIGEST_CONFLICT")
		if h.receipts(t) != "0" {
			t.Error("a refused save left a receipt")
		}
		review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 409, "unknown", "LOOKUP_NOT_RECORDED")
	})
}
