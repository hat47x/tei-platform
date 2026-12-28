//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

func TestZZProbeRowTakingProjection(t *testing.T) {
	const op = "order_entry.update.sales.order_line"
	const item = "    input order_line_id sales.order_line_id\n    input unit_price std.money\n"
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := declaredUpdateBuildCLI(t)
	_ = repo
	for _, v := range []struct{ name, inputs string }{
		{"item", item},
		{"row", "    input order_line sales.order_line\n"},
		{"mixed", "    input order_line sales.order_line\n    input unit_price std.money\n"},
	} {
		root := normalStartWorkspace(t)
		guardedShelfEdit(t, root, "databases/sales-core/contracts/order-line.tei", "    write sales.order_line.unit_price\n", "    write sales.order_line.unit_price\n    write sales.order_line.line_number\n")
		if v.inputs != item {
			guardedShelfEdit(t, root, "semantic/sales/line-actions.tei", item, v.inputs)
		}
		for _, p := range []string{"line-update.tei", "line-update-http.tei"} {
			full := filepath.Join(root, "applications", "order-entry", "patterns", p)
			raw, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(regexp.MustCompile(`(?m)^ +input .*\n`).ReplaceAllString(string(raw), "")), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []string{"operation-api", "operation-form"} {
			out, err := exec.Command(cli, c, "-workspace", root, "-application", "order_entry", "-operation", op).CombinedOutput()
			t.Logf("PROBE %s %s err=%v %s", v.name, c, err, summary(out))
		}
		out, err := exec.Command(cli, "target", "-workspace", root, "-out", filepath.Join(t.TempDir(), "app"), "-module", "example.com/probe",
			"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-operation", op, "-build", "-no-checkout").CombinedOutput()
		if len(out) > 600 {
			out = out[:600]
		}
		t.Logf("PROBE %s target err=%v %s", v.name, err, out)
	}
}

// summary lists every object key under a "properties" object and every "name" of a form field.
func summary(out []byte) string {
	var v any
	if json.Unmarshal(out, &v) != nil {
		if len(out) > 600 {
			out = out[:600]
		}
		return string(out)
	}
	found := map[string]bool{}
	var walk func(any, string)
	walk = func(v any, path string) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				if k == "properties" {
					if m, ok := c.(map[string]any); ok {
						for name := range m {
							found[path+".prop:"+name] = true
						}
					}
				}
				if s, ok := c.(string); ok && (k == "name" || k == "status" || k == "reason" || k == "code") && len(s) < 120 {
					found[path+"."+k+"="+s] = true
				}
				walk(c, path+"."+k)
			}
		case []any:
			for _, c := range x {
				walk(c, path)
			}
		}
	}
	walk(v, "")
	list := []string{}
	for k := range found {
		list = append(list, k)
	}
	sort.Strings(list)
	b, _ := json.Marshal(list)
	if len(b) > 2500 {
		b = b[:2500]
	}
	return string(b)
}
