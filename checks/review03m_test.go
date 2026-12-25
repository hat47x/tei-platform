//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The receipt and its lookup for a row named by two
// attributes, on the route that judges the permission per target.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func review03mWorkspace(t *testing.T) string {
	t.Helper()
	root := review03lWorkspace(t)
	for path, pairs := range map[string][]string{
		"semantic/sales/shelf.tei": {
			"    attribute status", "    attribute shelfCode type sales.label_code\n    attribute status",
			"    input caption", "    input shelf_code sales.label_code\n    input caption"},
		"databases/sales-core/persistence/shelf-label.tei": {
			"    column sales.shelf_label.status", "    column sales.shelf_label.shelf_code -> shelf_code storage varchar required\n    column sales.shelf_label.status",
			"    primary-key sales.shelf_label.label_code\n", "    primary-key sales.shelf_label.label_code\n    primary-key sales.shelf_label.shelf_code\n"},
		"applications/order-entry/patterns/label-update.tei": {
			"        item sales.shelf_label.caption", "        item sales.shelf_label.shelf_code\n        item sales.shelf_label.caption",
			"            input caption", "            input shelf_code sales.shelf_label.shelf_code\n            input caption"},
		"applications/order-entry/patterns/label-update-http.tei": {
			"            input caption", "            input shelf_code sales.shelf_label.shelf_code\n            input caption"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(pairs); i += 2 {
			if strings.Count(text, pairs[i]) != 1 {
				t.Fatalf("%s holds %q %d times", path, pairs[i], strings.Count(text, pairs[i]))
			}
			text = strings.Replace(text, pairs[i], pairs[i+1], 1)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestReview03MReceiptOfATwoPartKey(t *testing.T) {
	g := &review03iGate{}
	wiring := g.wiring()
	resources := []string{}
	wiring.hostEffect = func(_ context.Context, _, resource string) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		resources = append(resources, resource)
		return nil
	}
	authz := ""
	h := review03hStart(t, review03mWorkspace(t), review03lOperation, "order_entry.label_update_http", "/shelf-labels/caption",
		"development/sales/sales_core.shelf_label", wiring, func(config map[string]any, path string) {
			delete(config, "scopeOrderId")
			authz = path
		})
	t.Cleanup(func() { _, _ = h.db.Exec(`drop table if exists public.shelf_labels`) })
	const trickA, trickB = `A/shelf_code=B`, `B/shelf_code=C`
	h.exec(t, `drop table if exists public.shelf_labels`,
		`create table public.shelf_labels (label_code varchar, shelf_code varchar, status varchar not null, row_version bigint not null, caption varchar, primary key (label_code, shelf_code))`)
	for _, resource := range []string{
		"label_code=A/shelf_code=B", "label_code=B/shelf_code=A",
		"escaped/label_code=A%2Fshelf_code=B/shelf_code=C", "escaped/label_code=A/shelf_code=B%2Fshelf_code=C",
	} {
		appendRule(t, authz, "ORDER_EDITOR", review03lOperation, "sales.shelf_label/"+resource)
	}
	body := func(label, shelf string) map[string]any {
		return map[string]any{"label_code": label, "shelf_code": shelf, "caption": "new", "expected": map[string]string{"caption": "old"}, "expectedVersion": "1"}
	}
	reset := func(t *testing.T) {
		t.Helper()
		h.wire.arm("", false)
		g.set(nil)
		h.exec(t, `delete from public.shelf_labels`, `insert into public.shelf_labels values ('A','B','draft',1,'old'), ('B','A','draft',1,'old'), ('A','A','draft',1,'old'), ('`+trickA+`','C','draft',1,'old'), ('A','`+trickB+`','draft',1,'old')`, `delete from `+review03hReceipts)
	}
	changed := func(t *testing.T) string {
		return h.one(t, `select coalesce(string_agg(label_code||'|'||shelf_code, ';' order by label_code, shelf_code), '') from public.shelf_labels where row_version<>1`)
	}
	for i, c := range []struct{ name, a, b, otherA, otherB, row string }{
		{"the two values swapped", "A", "B", "B", "A", "A|B"},
		{"a value that spells the other pair", trickA, "C", "A", trickB, trickA + "|C"},
	} {
		t.Run(c.name, func(t *testing.T) {
			reset(t)
			id := review03hAttempt(501 + i)
			h.wire.arm("commit", false)
			review03hWant(t, "save", h.post(t, "editor", id, false, body(c.a, c.b)), 502, "unknown", "COMMAND_EFFECT_UNKNOWN")
			if got := changed(t); got != c.row || h.receipts(t) != "1" {
				t.Errorf("changed %q receipts %s", got, h.receipts(t))
			}
			receipt := h.one(t, `select xmin::text from `+review03hReceipts)
			row := h.one(t, `select xmin::text from public.shelf_labels where row_version<>1`)
			t.Logf("RESULT check=%s receipt=%s row=%s", g.xid, receipt, row)
			if receipt != row || g.xid != row {
				t.Error("not one transaction")
			}
			review03hWant(t, "lookup of the other row", h.post(t, "editor", id, true, body(c.otherA, c.otherB)), 409, "unknown", "LOOKUP_NOT_RECORDED")
			review03hWant(t, "lookup", h.post(t, "editor", id, true, body(c.a, c.b)), 200, "applied", "LOOKUP_CONFIRMED")
			second := h.post(t, "editor", id, false, body(c.otherA, c.otherB))
			t.Logf("RESULT the same attempt for the other row: %s", second)
			if second.status < 400 || changed(t) != c.row || h.receipts(t) != "1" {
				t.Errorf("second %s changed %q", second, changed(t))
			}
		})
	}
	t.Run("half a key", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(511)
		review03hWant(t, "save", h.post(t, "editor", id, false, body("A", "B")), 200, "applied", "")
		half := body("A", "B")
		delete(half, "shelf_code")
		got := h.post(t, "editor", id, true, half)
		t.Logf("RESULT lookup with half a key: %s", got)
		if got.status < 400 || got.answer.Status == "applied" {
			t.Errorf("lookup %s", got)
		}
	})
	t.Run("one part has permission, the pair does not", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(512)
		review03hWant(t, "save", h.post(t, "editor", id, false, body("A", "A")), 403, "rejected", "TARGET_PERMISSION_DENIED")
		review03hWant(t, "lookup", h.post(t, "editor", id, true, body("A", "A")), 403, "rejected", "TARGET_PERMISSION_DENIED")
		if changed(t) != "" || h.receipts(t) != "0" {
			t.Errorf("changed %q", changed(t))
		}
	})
	t.Logf("RESULT resources asked: %q", resources)
}
