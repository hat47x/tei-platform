//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The receipt and its lookup on the route for a key that is
// neither an order nor an order line, where the permission is judged per target, and
// what a lookup answers when the session, the permission or the row is gone.

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const review03lOperation = "order_entry.update.sales.shelf_label"

func review03lWorkspace(t *testing.T) string {
	t.Helper()
	root := shelfWorkspace(t, shelfShape{caption: true})
	for _, path := range []string{"patterns/shelf-label-record.tei", "patterns/approve-shelf-label.tei", "realizations/approve-shelf-label.tei"} {
		if err := os.Remove(filepath.Join(root, "applications", "order-entry", filepath.FromSlash(path))); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		"semantic/sales/shelf.tei": `namespace sales

type LabelCode from std.code

data ShelfLabel {
    attribute labelCode type sales.label_code
    attribute status type sales.order_status
    attribute caption type std.text
    attribute version type std.integer
}

capability update_label {
    input label_code sales.label_code
    input caption std.text
    output sales.shelf_label
    effect update sales.shelf_label
}
`,
		"applications/order-entry/patterns/label-update.tei": `pattern order_entry.label_update record {
    data sales.shelf_label
    interaction {
        item sales.shelf_label.label_code
        item sales.shelf_label.caption
        command sales.update_label {
            input label_code sales.shelf_label.label_code
            input caption sales.shelf_label.caption
        }
    }
}
`,
		"applications/order-entry/patterns/label-update-http.tei": `pattern order_entry.label_update_http command {
    capability sales.update_label
    interaction {
        command sales.update_label {
            input label_code sales.shelf_label.label_code
            input caption sales.shelf_label.caption
            bind http-api {
                route "/shelf-labels/caption"
                method post
                body json
            }
        }
    }
}
`,
		"applications/order-entry/realizations/update-label.tei": "realize sales.update_label with custom go\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func review03lExpired(t *testing.T, key ed25519.PrivateKey) func(string) string {
	return func(person string) string {
		b64 := base64.RawURLEncoding.EncodeToString
		header, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1"})
		claims, _ := json.Marshal(map[string]any{"iss": normalStartHostIssuer, "sub": person, "aud": normalStartHostClientID,
			"exp": time.Now().Add(-5 * time.Minute).Unix(), "iat": time.Now().Add(-time.Hour).Unix()})
		signing := b64(header) + "." + b64(claims)
		return signing + "." + b64(ed25519.Sign(key, []byte(signing)))
	}
}

func TestReview03LReceiptOfAnotherKey(t *testing.T) {
	g := &review03iGate{}
	wiring := g.wiring()
	effect := func() error { return nil }
	wiring.hostEffect = func(context.Context, string, string) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		return effect()
	}
	setEffect := func(f func() error) { g.mu.Lock(); defer g.mu.Unlock(); effect = f }
	authz := ""
	h := review03hStart(t, review03lWorkspace(t), review03lOperation, "order_entry.label_update_http", "/shelf-labels/caption",
		"development/sales/sales_core.shelf_label", wiring, func(config map[string]any, path string) {
			delete(config, "scopeOrderId")
			authz = path
		})
	shelfTables(t, h.db)
	withoutTarget, err := os.ReadFile(authz)
	if err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"label_code=SL-1", "label_code=SL%2F3", "escaped/label_code=SL%2F3", "escaped/label_code=SL%252F3"} {
		appendRule(t, authz, "ORDER_EDITOR", review03lOperation, "sales.shelf_label/"+resource)
	}
	granted, err := os.ReadFile(authz)
	if err != nil {
		t.Fatal(err)
	}
	rules := func(raw []byte) {
		if err := os.WriteFile(authz, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	body := func(key string) map[string]any {
		return map[string]any{"label_code": key, "caption": "new", "expected": map[string]string{"caption": "old"}, "expectedVersion": "1"}
	}
	b := body("SL-1")
	reset := func(t *testing.T) {
		t.Helper()
		h.wire.arm("", false)
		h.token = nil
		rules(granted)
		setEffect(func() error { return nil })
		g.set(nil)
		h.exec(t, `delete from public.shelf_labels`, `insert into public.shelf_labels values ('SL-1','draft',1,'old'), ('SL-2','draft',1,'old'), ('SL/3','draft',1,'old'), ('SL%2F3','draft',1,'old')`, `delete from `+review03hReceipts)
	}
	row := func(t *testing.T, key string) string {
		return h.one(t, `select caption||' v'||row_version from public.shelf_labels where label_code='`+key+`'`)
	}
	save := func(t *testing.T, id string, b map[string]any) {
		t.Helper()
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
	}
	look := func(t *testing.T, id string, b map[string]any, status int, state, code string) {
		t.Helper()
		review03hWant(t, "lookup", h.post(t, "editor", id, true, b), status, state, code)
	}

	t.Run("the check, the row and the receipt are one transaction", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(301)
		save(t, id, b)
		receipt, written := h.one(t, `select xmin::text from `+review03hReceipts), h.one(t, `select xmin::text from public.shelf_labels where label_code='SL-1'`)
		t.Logf("RESULT check=%s receipt=%s row=%s asked=%d", g.xid, receipt, written, g.asked)
		if g.asked != 1 || g.xid != receipt || receipt != written {
			t.Error("not one transaction")
		}
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
	})
	t.Run("revoked inside the save", func(t *testing.T) {
		reset(t)
		g.set(errHostEffectDenied)
		id := review03hAttempt(302)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 403, "rejected", "COMMAND_UNAUTHORIZED")
		if row(t, "SL-1") != "old v1" || h.receipts(t) != "0" || g.asked != 1 {
			t.Errorf("row %s receipts %s asked %d", row(t, "SL-1"), h.receipts(t), g.asked)
		}
		g.set(nil)
		look(t, id, b, 409, "unknown", "LOOKUP_NOT_RECORDED")
	})
	t.Run("the COMMIT answer is lost", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(303)
		h.wire.arm("commit", false)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 502, "unknown", "COMMAND_EFFECT_UNKNOWN")
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
	})
	t.Run("keys that differ only by escaping", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(304)
		save(t, id, body("SL/3"))
		look(t, id, body("SL%2F3"), 409, "unknown", "LOOKUP_NOT_RECORDED")
		look(t, id, body("SL/3"), 200, "applied", "LOOKUP_CONFIRMED")
		second := h.post(t, "editor", id, false, body("SL%2F3"))
		t.Logf("RESULT the same attempt for the other key: %s", second)
		if second.status < 400 || row(t, "SL%2F3") != "old v1" || h.receipts(t) != "1" {
			t.Errorf("second %s row %s", second, row(t, "SL%2F3"))
		}
	})
	t.Run("a key without permission", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(305)
		save(t, id, b)
		look(t, id, body("SL-2"), 403, "rejected", "TARGET_PERMISSION_DENIED")
	})
	t.Run("the rule is removed after the save and comes back", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(306)
		save(t, id, b)
		rules(withoutTarget)
		look(t, id, b, 403, "rejected", "TARGET_PERMISSION_DENIED")
		rules([]byte("{"))
		look(t, id, b, 503, "rejected", "TARGET_PERMISSION_UNAVAILABLE")
		rules(granted)
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
	})
	t.Run("the rule is removed while the receipt is read", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(307)
		save(t, id, b)
		tx, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec(`lock table ` + review03hReceipts + ` in access exclusive mode`); err != nil {
			t.Fatal(err)
		}
		looked := make(chan review03hAnswer, 1)
		go func() { looked <- h.post(t, "editor", id, true, b) }()
		h.waitLocked(t, 1)
		rules(withoutTarget)
		_ = tx.Rollback()
		t.Logf("RESULT the lookup already past its check: %s", <-looked)
		look(t, id, b, 403, "rejected", "TARGET_PERMISSION_DENIED")
	})
	t.Run("the Host's own check cannot be read", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(308)
		save(t, id, b)
		setEffect(func() error { return errors.New("no answer") })
		t.Logf("RESULT save: %s", h.post(t, "editor", "", false, map[string]any{"label_code": "SL-1", "caption": "x", "expected": map[string]string{"caption": "new"}, "expectedVersion": "2"}))
		got := h.post(t, "editor", id, true, b)
		t.Logf("RESULT lookup: %s", got)
		if got.status < 400 || got.answer.Status == "applied" {
			t.Errorf("lookup %s", got)
		}
	})
	t.Run("the session has expired", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(309)
		save(t, id, b)
		h.token = review03lExpired(t, h.key)
		got := h.post(t, "editor", id, true, b)
		t.Logf("RESULT lookup with an expired session: %s", got)
		if got.status != 401 {
			t.Errorf("lookup %s", got)
		}
		h.token = nil
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
	})
	t.Run("the row is changed again, then deleted", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(310)
		save(t, id, b)
		h.exec(t, `update public.shelf_labels set caption='later', row_version=9 where label_code='SL-1'`)
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
		h.exec(t, `delete from public.shelf_labels where label_code='SL-1'`)
		look(t, id, b, 200, "applied", "LOOKUP_CONFIRMED")
	})
}

// The same end of a row on the order-line route, for comparison.
func TestReview03LADeletedOrderLine(t *testing.T) {
	effect := errors.New("no answer")
	broken := false
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{hostEffect: func(context.Context, string, string) error {
			if broken {
				return effect
			}
			return nil
		}})
	b := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
	id := review03hAttempt(401)
	review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
	broken = true
	t.Logf("RESULT lookup when the Host's own check cannot be read: %s", h.post(t, "editor", id, true, b))
	broken = false
	review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	h.exec(t, `delete from public.order_lines where order_line_id=3`)
	t.Logf("RESULT lookup after the line is deleted: %s", h.post(t, "editor", id, true, b))
}
