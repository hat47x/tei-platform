//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). An update whose Capability needs an input that the
// Database Contract does not let the update write.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

const review09Operation = "order_entry.update.sales.shelf_label"

func review09Workspace(t *testing.T, input09, facet string, bound, writes bool) string {
	t.Helper()
	root := shelfWorkspace(t, shelfShape{caption: true})
	app := "applications/order-entry/"
	for _, path := range []string{"patterns/shelf-label-record.tei", "patterns/approve-shelf-label.tei", "realizations/approve-shelf-label.tei"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(app+path))); err != nil {
			t.Fatal(err)
		}
	}
	input, item, bind := "", "", ""
	if input09 != "" {
		input = "    input origin std.text\n"
		item = "        item sales.shelf_label.origin\n"
		bind = "            input origin sales.shelf_label.origin\n"
	}
	binds := "            input label_code sales.shelf_label.label_code\n            input bin_no sales.shelf_label.bin_no\n            input caption sales.shelf_label.caption\n" + bind
	if !bound {
		binds = ""
	}
	if writes {
		review09WriteOrigin(t, root)
	}
	for path, content := range map[string]string{
		"semantic/sales/shelf.tei": `namespace sales

type LabelCode from std.code

data ShelfLabel {
    attribute labelCode type sales.label_code
    attribute binNo type std.integer
    attribute status type sales.order_status
    attribute caption type std.text
    attribute origin type std.text` + facet + `
    attribute version type std.integer
}

capability update_label {
    input label_code sales.label_code
    input bin_no std.integer
    input caption std.text
` + input + `    output sales.shelf_label
    effect update sales.shelf_label
}
`,
		"databases/sales-core/persistence/shelf-label.tei": `persist sales_core.shelf_label {
    database sales_core
    semantic sales.shelf_label
    table public.shelf_labels

    column sales.shelf_label.label_code -> label_code storage varchar required
    column sales.shelf_label.bin_no -> bin_no storage int64 required
    column sales.shelf_label.status -> status storage varchar required
    column sales.shelf_label.caption -> caption storage varchar optional
    column sales.shelf_label.origin -> origin storage varchar optional
    column sales.shelf_label.version -> row_version storage int64 required

    primary-key sales.shelf_label.label_code
    primary-key sales.shelf_label.bin_no
    version sales.shelf_label.version
}
`,
		app + "patterns/label-update.tei": `pattern order_entry.label_update record {
    data sales.shelf_label
    interaction {
        item sales.shelf_label.label_code
        item sales.shelf_label.bin_no
        item sales.shelf_label.caption
` + item + `        command sales.update_label {
` + binds + `        }
    }
}
`,
		app + "patterns/label-update-http.tei": `pattern order_entry.label_update_http command {
    capability sales.update_label
    interaction {
        command sales.update_label {
` + binds + `            bind http-api {
                route "/shelf-labels/caption"
                method post
                body json
            }
        }
    }
}
`,
		app + "realizations/update-label.tei": "realize sales.update_label with custom go\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func review09WriteOrigin(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "contracts", "shelf-label.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "}", "    write sales.shelf_label.origin\n}", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReview09InputOutsideTheContractWrites(t *testing.T) {
	for _, c := range []struct {
		name, input, facet string
		bound, writes      bool
	}{
		{"control, no such input", "", "", true, false},
		{"control, input in the writes", "origin", "", true, true},
		{"mutable input not in the writes", "origin", "", true, false},
		{"immutable input not in the writes", "origin", " immutable", true, false},
		{"immutable input in the writes", "origin", " immutable", true, true},
		{"no bindings, control", "", "", false, false},
		{"no bindings, control in the writes", "origin", "", false, true},
		{"no bindings, input not in the writes", "origin", "", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := review09Workspace(t, c.input, c.facet, c.bound, c.writes)
			loaded, err := workspace.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", review09Operation)
			if err != nil {
				t.Logf("RESULT %s | derive refused: %v", c.name, err)
				return
			}
			h := review03hStart(t, root, review09Operation, "order_entry.label_update_http", "/shelf-labels/caption",
				"development/sales/sales_core.shelf_label",
				webHostWiring{hostEffect: func(context.Context, string, string) error { return nil }},
				func(config map[string]any, path string) {
					delete(config, "scopeOrderId")
					appendRule(t, path, "ORDER_EDITOR", review09Operation, "sales.shelf_label/label_code=1/bin_no=2")
				})
			t.Cleanup(func() { _, _ = h.db.Exec(`drop table if exists public.shelf_labels`) })
			h.exec(t, `drop table if exists public.shelf_labels`,
				`create table public.shelf_labels (label_code varchar, bin_no bigint, status varchar not null, row_version bigint not null, caption varchar, origin varchar, primary key (label_code, bin_no))`,
				`insert into public.shelf_labels values ('1',2,'draft',1,'old','A')`)
			row := func() string {
				return h.one(t, `select caption||' v'||row_version||' '||origin from public.shelf_labels`)
			}
			expected := map[string]string{"caption": "old"}
			b := map[string]any{"label_code": "1", "bin_no": "2", "caption": "new", "expected": expected, "expectedVersion": "1"}
			without := h.post(t, "editor", "", false, b)
			afterWithout := row()
			h.exec(t, `update public.shelf_labels set caption='old', row_version=1, origin='A'`)
			b["origin"], expected["origin"] = "B", "A"
			with := h.post(t, "editor", "", false, b)
			t.Logf("RESULT %s | derived %v | without: %s, %s | with: %s, %s", c.name, update.Mutable, without, afterWithout, with, row())
			t.Logf("BODY %s || %s", without.raw, with.raw)
		})
	}
}
