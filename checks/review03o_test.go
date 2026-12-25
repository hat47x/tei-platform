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

const review03oOperation = "order_entry.update.sales.shelf_label"

func review03oWorkspace(t *testing.T) string {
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

func TestReview03OTwoAttemptsFromOneScreen(t *testing.T) {
	for _, c := range []struct {
		name      string
		versioned bool
		caption   string
		want      string
	}{
		{"version, value changed", true, "new", "1"},
		{"version, value kept", true, "old", "1"},
		{"no version, value changed", false, "new", "1"},
		{"no version, value kept", false, "old", "2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := review03oWorkspace(t)
			if !c.versioned {
				path := filepath.Join(root, "databases", "sales-core", "persistence", "shelf-label.tei")
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				text := strings.Replace(string(raw), "    version sales.shelf_label.version\n", "", 1)
				if text == string(raw) {
					t.Fatal("no version to drop")
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			authz, next, reached, gate := "", make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
			h := review03hStart(t, root, review03oOperation, "order_entry.label_update_http", "/shelf-labels/caption",
				"development/sales/sales_core.shelf_label", webHostWiring{hostEffect: func(context.Context, string, string) error {
					select {
					case <-next:
						close(reached)
						<-gate
					default:
					}
					return nil
				}},
				func(config map[string]any, path string) { delete(config, "scopeOrderId"); authz = path })
			shelfTables(t, h.db)
			appendRule(t, authz, "ORDER_EDITOR", review03oOperation, "sales.shelf_label/label_code=SL-1")
			h.exec(t, `drop table if exists public.shelf_audit`, `create table public.shelf_audit (id bigserial, caption text)`,
				`create or replace function public.shelf_audit() returns trigger as $$ begin insert into public.shelf_audit(caption) values (new.caption); return new; end $$ language plpgsql`,
				`create trigger shelf_audit after update on public.shelf_labels for each row execute function public.shelf_audit()`)
			t.Cleanup(func() {
				_, _ = h.db.Exec(`drop table if exists public.shelf_labels, public.shelf_audit; drop function if exists public.shelf_audit()`)
			})
			body := map[string]any{"label_code": "SL-1", "caption": c.caption, "expected": map[string]string{"caption": "old"}}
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
			got := h.one(t, `select count(*)::text from public.shelf_audit`)
			t.Logf("RESULT committed updates: %s, receipts %s", got, h.receipts(t))
			if got != c.want {
				t.Errorf("committed %s, want %s", got, c.want)
			}
		})
	}
}
