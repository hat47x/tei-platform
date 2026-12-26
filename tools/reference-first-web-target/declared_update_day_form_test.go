//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dayFormOperation = "order_entry.update.sales.order"

// dayFormWorkspace turns the reference approval into an ordinary update of the
// order's day, offered on the list row or, with guard, from the detail header.
func dayFormWorkspace(t *testing.T, guard bool) string {
	t.Helper()
	root := detailGuardWorkspace(t, guard, false)
	status, day := "            input status sales.order.status\n", "            input ordered_on sales.order.ordered_on\n"
	for path, edits := range map[string][]string{
		"semantic/sales/order-approval-actions.tei": {
			"    input status sales.order_status\n    outcome approved sales.order\n", "    input ordered_on std.date\n    output sales.order\n"},
		"applications/order-entry/patterns/order-transition-record.tei": {status, day},
		"applications/order-entry/patterns/approve-order-reference.tei": {status, day, "    transition sales.order.status from draft -> approved\n", ""},
		"databases/sales-core/contracts/order.tei":                      {"write sales.order.status", "write sales.order.ordered_on"},
		"databases/sales-core/query-realizations/order-find-by-id.sql":  {"    status,\n", "    status,\n    ordered_on,\n"},
		"databases/sales-core/query-realizations/order-find-by-id.tei": {
			"        column status -> sales.order.status\n", "        column status -> sales.order.status\n        column ordered_on -> sales.order.ordered_on\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(edits); i += 2 {
			if strings.Count(text, edits[i]) != 1 {
				t.Fatalf("%s does not hold %q exactly once", path, edits[i])
			}
			text = strings.Replace(text, edits[i], edits[i+1], 1)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A person who changes nothing about a day saves the day the page shows, so the
// page must show it in the form the operation reads.
func TestTheGeneratedPageShowsADayTheOperationAccepts(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	build := buildDetailGuardBinaries(t)
	for name, guard := range map[string]bool{"list row": false, "guarded header": true} {
		t.Run(name, func(t *testing.T) {
			root := dayFormWorkspace(t, guard)
			host := buildGuardWiring(t, root, dayFormOperation, normalStartTransitionAction, db, nil)
			server := httptest.NewServer(host.wiring.Handler)
			t.Cleanup(server.Close)
			chain := startDetailGuardApp(t, build.generateOperation(t, root, dayFormOperation),
				detailGuardHost{address: strings.TrimPrefix(server.URL, "http://")})
			for _, scene := range []struct{ stored, entered, compared, saved string }{
				{"2026-11-05", "", "", "2026-11-05"},
				{"2026-11-05", "2026-11-06", "", "2026-11-06"},
				// An application generated before this form keeps stating the moment.
				{"2026-11-05", "2026-11-06", "2026-11-05T00:00:00Z", "2026-11-06"},
				{"10000-01-02", "2026-11-06", "", "2026-11-06"},
				{"infinity", "2026-11-06", "", "2026-11-06"},
			} {
				detailGuardExec(t, db, `update public.orders set row_version = 1, ordered_on = '`+scene.stored+`' where order_id = 1001`)
				page := chain.listPage
				if guard {
					page = chain.detailPage
				}
				form := detailGuardFormBody.FindStringSubmatch(page(t))
				if form == nil {
					t.Fatalf("stored %s: the page offers no form", scene.stored)
				}
				var body map[string]any
				if err := json.Unmarshal([]byte(html.UnescapeString(form[1])), &body); err != nil {
					t.Fatal(err)
				}
				expected, _ := body["expected"].(map[string]any)
				if body["ordered_on"] != scene.stored || expected["ordered_on"] != scene.stored {
					t.Fatalf("stored %s: the page states %v", scene.stored, body)
				}
				if scene.entered != "" {
					body["ordered_on"] = scene.entered
				}
				if scene.compared != "" {
					expected["ordered_on"] = scene.compared
				}
				code, answer := host.send(t, chain.appURL, body)
				var saved string
				if err := db.QueryRow(`select to_char(ordered_on, 'YYYY-MM-DD') || ' v' || row_version from public.orders where order_id = 1001`).Scan(&saved); err != nil {
					t.Fatal(err)
				}
				if code != http.StatusOK || saved != scene.saved+" v2" {
					t.Fatalf("stored %s, entered %q: %d %+v, the row holds %s", scene.stored, scene.entered, code, answer, saved)
				}
			}
		})
	}
}
