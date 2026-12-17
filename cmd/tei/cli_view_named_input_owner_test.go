//go:build !tei_api_only

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeViewChecksOnlySelectedRecordRuleInputsBeforeConnection(t *testing.T) {
	t.Setenv("TEI_VIEW_PG_DSN", "")
	const rule = "sales.order_line.view_band"
	for _, tc := range []struct {
		name   string
		high   string
		used   bool
		refuse bool
	}{
		{"undeclared attribute", "sales.order_line.missing", true, true},
		{"same type on another Data", "sales.order.total", true, true},
		{"declared item on this Data", "sales.order_line.unit_price", true, false},
		{"declared item not projected by either query", "sales.order_line.view_limit", true, false},
		{"decimal literal is not an item", "12.5", true, false},
		{"unselected invalid rule", "sales.order_line.missing", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := browseLineWorkspace(t)
			addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"),
				"languages:\n  - tei.authoring/v1\nimplementations:\n"+
					"  - operator: sales.view_band\n    use: tei.number.within\n")
			write := func(path, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			change := func(path, from, to string) {
				t.Helper()
				raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
				if err != nil {
					t.Fatal(err)
				}
				old := strings.ReplaceAll(string(raw), "\r\n", "\n")
				if strings.Count(old, from) != 1 {
					t.Fatalf("test fixture: expected one occurrence of %q in %s", from, path)
				}
				write(path, strings.Replace(old, from, to, 1))
			}
			write("semantic/sales/view-band.tei.md", "# Test range\n\n```tei\nnamespace sales\n\n"+
				"operator sales.view_band:\n  takes value: number\n  takes low: number\n  takes high: number\n\n"+
				"rule "+rule+":\n  sales.order_line.quantity is sales.view_band low: 0 high: "+tc.high+"\n```\n")
			change("semantic/sales/order.tei", "    attribute shippedOn type std.date\n",
				"    attribute shippedOn type std.date\n    attribute viewLimit type std.decimal\n")
			if tc.used {
				const anchor = "    uses validation sales.order_line.quantity_positive\n"
				change("applications/order-entry/application.tei", anchor, anchor+"    uses validation "+rule+"\n")
			}

			for _, pattern := range []struct {
				id, input string
				ours      bool
			}{
				{"order_entry.order_lines", "order_id=1001", true},
				{"order_entry.order_lines_browse", "order_id=1001", true},
				{"order_entry.recent_orders", "from=2026-01-01T00:00:00Z", false},
			} {
				t.Run(pattern.id, func(t *testing.T) {
					var out bytes.Buffer
					code, err := runViewCommand([]string{
						"-workspace", root, "-application", "order_entry", "-pattern", pattern.id,
						"-environment", "development", "-input", pattern.input, "-format", "json",
					}, &out)
					if err != nil || code != 1 {
						t.Fatalf("want JSON execution error: exit=%d err=%v report=%s", code, err, &out)
					}
					var report struct {
						OK     bool
						Error  struct{ Code, Message string }
						Result json.RawMessage
					}
					if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.OK ||
						report.Error.Code != "VIEW_EXECUTION_FAILED" || len(report.Result) != 0 {
						t.Fatalf("want existing failure envelope without result: report=%s jsonErr=%v", &out, err)
					}
					got := report.Error.Message
					if tc.refuse && pattern.ours {
						if strings.Contains(got, "TEI_VIEW_PG_DSN") || !strings.Contains(got, rule) ||
							!strings.Contains(got, `input "high"`) || !strings.Contains(got, tc.high) {
							t.Fatalf("want design ownership refused before requiring a database: %s", got)
						}
					} else if !strings.Contains(got, "TEI_VIEW_PG_DSN must be set outside the Workspace") {
						t.Fatalf("unrelated or valid rule must not stop the read: %s", got)
					}
				})
			}
		})
	}
}
