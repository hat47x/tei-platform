//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). An attempt on a row with a two-part key, the business
// row version beside the attempt, and an attribute declared immutable.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

const review09Operation = "order_entry.update.sales.shelf_label"

func review09Workspace(t *testing.T, immutableInput bool) string {
	t.Helper()
	root := shelfWorkspace(t, shelfShape{caption: true})
	app := "applications/order-entry/"
	for _, path := range []string{"patterns/shelf-label-record.tei", "patterns/approve-shelf-label.tei", "realizations/approve-shelf-label.tei"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(app+path))); err != nil {
			t.Fatal(err)
		}
	}
	input, item, bind := "", "", ""
	if immutableInput {
		input = "    input origin std.text\n"
		item = "        item sales.shelf_label.origin\n"
		bind = "            input origin sales.shelf_label.origin\n"
	}
	binds := "            input label_code sales.shelf_label.label_code\n            input bin_no sales.shelf_label.bin_no\n            input caption sales.shelf_label.caption\n" + bind
	for path, content := range map[string]string{
		"semantic/sales/shelf.tei": `namespace sales

type LabelCode from std.code

data ShelfLabel {
    attribute labelCode type sales.label_code
    attribute binNo type std.integer
    attribute status type sales.order_status
    attribute caption type std.text
    attribute origin type std.text immutable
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

func review09WriteOrigin(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "contracts", "shelf-label.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "}", "    write sales.shelf_label.origin\n}", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A Capability that takes an immutable input: with the attribute in the contract's
// writes, and without it.
func TestReview09AnImmutableCapabilityInput(t *testing.T) {
	for _, inContract := range []bool{true, false} {
		root := review09Workspace(t, true)
		if inContract {
			root = review09WriteOrigin(t, root)
		}
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", review09Operation)
		t.Logf("RESULT in the contract's writes=%t: mutable %v, error %v", inContract, update.Mutable, err)
		if (err != nil) != inContract {
			t.Errorf("in the contract's writes=%t: %v", inContract, err)
		}
	}
	root := review09Workspace(t, true)
	h := review09Start(t, root)
	h.exec(t, `insert into public.shelf_labels values ('1',2,'draft',1,'old','A')`)
	b := map[string]any{"label_code": "1", "bin_no": "2", "caption": "new", "expected": map[string]string{"caption": "old"}, "expectedVersion": "1"}
	id := review03hAttempt(950)
	t.Logf("RESULT save without the input: %s", h.post(t, "editor", id, false, b))
	t.Logf("RESULT its lookup: %s", h.post(t, "editor", id, true, b))
	b["origin"] = "B"
	t.Logf("RESULT save with the input: %s", h.post(t, "editor", id, false, b))
	if row := h.one(t, `select caption||' v'||row_version||' '||origin from public.shelf_labels`); row != "old v1 A" || h.receipts(t) != "0" {
		t.Errorf("row %s receipts %s", row, h.receipts(t))
	}
}

func review09Start(t *testing.T, root string) *review03hHost {
	t.Helper()
	h := review03hStart(t, root, review09Operation, "order_entry.label_update_http", "/shelf-labels/caption",
		"development/sales/sales_core.shelf_label",
		webHostWiring{hostEffect: func(context.Context, string, string) error { return nil }},
		func(config map[string]any, path string) {
			delete(config, "scopeOrderId")
			for _, key := range []string{"label_code=1/bin_no=2", "label_code=2/bin_no=1", "label_code=1/bin_no=1",
				"escaped/label_code=1%2Fbin_no=2/bin_no=1"} {
				appendRule(t, path, "ORDER_EDITOR", review09Operation, "sales.shelf_label/"+key)
			}
		})
	t.Cleanup(func() { _, _ = h.db.Exec(`drop table if exists public.shelf_labels`) })
	h.exec(t, `drop table if exists public.shelf_labels`,
		`create table public.shelf_labels (label_code varchar, bin_no bigint, status varchar not null, row_version bigint not null, caption varchar, origin varchar, primary key (label_code, bin_no))`)
	return h
}

func TestReview09AttemptOfATwoPartKey(t *testing.T) {
	h := review09Start(t, review09Workspace(t, false))
	reset := func(t *testing.T) {
		t.Helper()
		h.exec(t, `delete from public.shelf_labels`, `delete from `+review03hReceipts,
			`insert into public.shelf_labels values ('1',2,'draft',1,'old','A'),('2',1,'draft',1,'old','A'),('1',1,'draft',1,'old','A'),('1/bin_no=2',1,'draft',1,'old','A')`)
	}
	rows := func(t *testing.T) string {
		return h.one(t, `select string_agg(label_code||','||bin_no||'='||caption||' v'||row_version||' '||origin, '; ' order by label_code, bin_no) from public.shelf_labels`)
	}
	body := func(label, bin, from, to, version string) map[string]any {
		return map[string]any{"label_code": label, "bin_no": bin, "caption": to, "expected": map[string]string{"caption": from}, "expectedVersion": version}
	}
	save := func(t *testing.T, id string, b map[string]any) {
		t.Helper()
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
	}
	look := func(t *testing.T, what, id string, b map[string]any, confirmed bool) {
		t.Helper()
		if confirmed {
			review03hWant(t, what, h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
		} else {
			review03hWant(t, what, h.post(t, "editor", id, true, b), 409, "unknown", "LOOKUP_NOT_RECORDED")
		}
	}
	// refused resends an attempt and expects no change to any row or receipt.
	refused := func(t *testing.T, what, id string, b map[string]any) {
		t.Helper()
		before, count := rows(t), h.receipts(t)
		got := h.post(t, "editor", id, false, b)
		t.Logf("RESULT %s: %s", what, got)
		if got.status < 400 || rows(t) != before || h.receipts(t) != count {
			t.Errorf("%s: %s, rows %s -> %s, receipts %s -> %s", what, got, before, rows(t), count, h.receipts(t))
		}
	}
	first := body("1", "2", "old", "new", "1")

	t.Run("one key of four confirms", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(901)
		save(t, id, first)
		t.Logf("RESULT rows %s", rows(t))
		if want := "1,1=old v1 A; 1,2=new v2 A; 1/bin_no=2,1=old v1 A; 2,1=old v1 A"; rows(t) != want {
			t.Fatalf("rows %s, want %s", rows(t), want)
		}
		for _, key := range [][2]string{{"2", "1"}, {"1", "1"}, {"1/bin_no=2", "1"}} {
			look(t, fmt.Sprintf("lookup of key %v", key), id, body(key[0], key[1], "old", "new", "1"), false)
			refused(t, fmt.Sprintf("the attempt again for key %v", key), id, body(key[0], key[1], "old", "new", "1"))
		}
		look(t, "lookup of the saved key", id, first, true)
	})
	t.Run("half a key", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(902)
		save(t, id, first)
		for _, missing := range []string{"label_code", "bin_no"} {
			b := body("1", "2", "old", "new", "1")
			delete(b, missing)
			for _, lookup := range []bool{true, false} {
				review03hWant(t, fmt.Sprintf("without %s, lookup=%t", missing, lookup), h.post(t, "editor", id, lookup, b), 422, "rejected", "KEY_INCOMPLETE")
			}
		}
	})
	t.Run("another spelling of the integer part", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(903)
		save(t, id, body("1", "02", "old", "new", "1"))
		look(t, "lookup as 2", id, first, false)
		look(t, "lookup as 02", id, body("1", "02", "old", "new", "1"), true)
	})
	t.Run("the version is part of the attempt, not the attempt", func(t *testing.T) {
		reset(t)
		id, next := review03hAttempt(904), review03hAttempt(905)
		save(t, id, first)
		look(t, "lookup with the new version", id, body("1", "2", "old", "new", "2"), false)
		refused(t, "the attempt again, unchanged", id, first)
		refused(t, "the attempt again with the new version and value", id, body("1", "2", "new", "newer", "2"))
		save(t, next, body("1", "2", "new", "newer", "2"))
		look(t, "first attempt after a later version", id, first, true)
		look(t, "second attempt", next, body("1", "2", "new", "newer", "2"), true)
		look(t, "second attempt with the first body", next, first, false)
	})
	t.Run("a stale version leaves no receipt, even at the same value", func(t *testing.T) {
		reset(t)
		h.exec(t, `update public.shelf_labels set row_version=2 where label_code='1' and bin_no=2`)
		id := review03hAttempt(906)
		refused(t, "a stale save", id, first)
		look(t, "lookup of the stale save", id, first, false)
		// The refused attempt left nothing, so the same identity may carry a corrected save.
		save(t, id, body("1", "2", "old", "new", "2"))
		look(t, "the stale body after the corrected save", id, first, false)
		look(t, "the corrected body", id, body("1", "2", "old", "new", "2"), true)
	})
	t.Run("an immutable attribute in the request", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(907)
		b := body("1", "2", "old", "new", "1")
		b["origin"] = "B"
		before := rows(t)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 400, "rejected", "INVALID_REQUEST")
		review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 400, "rejected", "INVALID_REQUEST")
		if rows(t) != before || h.receipts(t) != "0" {
			t.Errorf("rows %s receipts %s", rows(t), h.receipts(t))
		}
		save(t, id, first)
		review03hWant(t, "lookup with the attribute after the save", h.post(t, "editor", id, true, b), 400, "rejected", "INVALID_REQUEST")
		if !strings.Contains(rows(t), "1,2=new v2 A") {
			t.Errorf("rows %s", rows(t))
		}
	})
}
