package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The normal `tei target -command ...` process must see the same declared
// http-api route the targetgen unit test sees. This is the CLI process proof,
// not another Host implementation.
func TestTargetCLICommandFlagGeneratesTheDeclaredPostRoute(t *testing.T) {
	root := generatedPostCLIWorkspace(t)
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target",
		"-workspace", root, "-out", dest,
		"-module", "example.com/cli-generated-post-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-command", "order_entry.order_line_unit_price_update",
		"-build", "-no-checkout",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("target -command: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK {
		t.Fatalf("target -command did not answer an OK envelope: %v\n%s", err, output)
	}
	app := readGenerationFile(t, dest, "app.go")
	if !strings.Contains(string(app), `mux.HandleFunc("/api/order-lines/unit-price"`) {
		t.Fatalf("the CLI-generated app.go does not carry the declared POST route")
	}
	if !strings.Contains(string(app), "TEI_TARGET_HOST_URL") {
		t.Fatalf("the CLI-generated app.go does not name the Host URL handoff")
	}
}

func generatedPostCLIWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(path, old, added string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		write(path, strings.Replace(string(raw), old, old+added, 1))
	}
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n", "    attribute version type std.integer\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    primary-key sales.order_line.order_line_id\n",
		"    version sales.order_line.version\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column row_version -> sales.order_line.version\n")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlRaw, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlOld = "    shipped_on\nFROM public.order_lines"
	const sqlNew = "    shipped_on,\n    row_version\nFROM public.order_lines"
	if strings.Count(string(sqlRaw), sqlOld) != 1 {
		t.Fatalf("order-line-find-by-order.sql does not hold its shipped_on select once")
	}
	if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(sqlRaw), sqlOld, sqlNew, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	write("semantic/sales/order-line-update-actions.tei", `namespace sales

capability update_order_line_unit_price {
    input order_line_id sales.order_line_id
    input unit_price std.money
    outcome updated sales.order_line
    effect update sales.order_line
}
`)
	write("applications/order-entry/patterns/order-line-unit-price-update.tei", `pattern order_entry.order_line_unit_price_update command {
    capability sales.update_order_line_unit_price
    interaction {
        command sales.update_order_line_unit_price {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            bind http-api {
                route "/api/order-lines/unit-price"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/order-line-price-update.tei", "realize sales.update_order_line_unit_price with custom go\n")
	return root
}
