package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The normal `tei target -operation ...` process must see the same declared
// http-api route the targetgen unit test sees. This is the CLI process proof,
// ported from the superseded #9288 branch; it is not another Host implementation.
func TestTargetCLIOperationFlagGeneratesTheDeclaredPostRoute(t *testing.T) {
	root := generatedPostCLIWorkspace(t)
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target",
		"-workspace", root, "-out", dest,
		"-module", "example.com/cli-generated-post-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-operation", "order_entry.update.sales.order_line",
		"-build", "-no-checkout",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("target -operation: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK {
		t.Fatalf("target -operation did not answer an OK envelope: %v\n%s", err, output)
	}
	operation := readGenerationFile(t, dest, "operation.go")
	if !strings.Contains(string(operation), `opRoute     = "/order-lines/unit-price"`) {
		t.Fatalf("the CLI-generated operation.go does not carry the declared POST route")
	}
	if !strings.Contains(string(operation), "TEI_TARGET_HOST_URL") {
		t.Fatalf("the CLI-generated operation.go does not name the Host URL handoff")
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
	replace := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		write(path, strings.Replace(string(raw), old, replacement, 1))
	}
	replace("semantic/sales/order.tei",
		"    attribute shippedOn type std.date\n}",
		"    attribute shippedOn type std.date\n    attribute version type std.integer\n}")
	replace("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n    column sales.order_line.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    primary-key sales.order_line.order_line_id\n",
		"    version sales.order_line.version\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column row_version -> sales.order_line.version\n")
	edit("databases/sales-core/contracts/order-line.tei",
		"    read sales.order_line\n",
		"    write sales.order_line.unit_price\n")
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
	write("semantic/sales/line-actions.tei", `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    output sales.order_line
    effect update sales.order_line
}
`)
	write("applications/order-entry/patterns/line-update.tei", `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.unit_price
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
        }
    }
}
`)
	write("applications/order-entry/patterns/line-update-http.tei", `pattern order_entry.line_update_http command {
    capability sales.update_line
    interaction {
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            bind http-api {
                route "/order-lines/unit-price"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/update-line.tei", "realize sales.update_line with custom go\n")
	return root
}
