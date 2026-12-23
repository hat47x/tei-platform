package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// declaredLineSaveWorkspace is a test-local copy of the reference Workspace
// that gives order lines a business row version (the same four declarations the
// independent verifier proposed for the public order-line fixture), the update
// Capability and its record pattern, and a command pattern whose http-api
// binding is the only place the route and method are written. Nothing here is a
// product fixture: the public seed has no version column.
func declaredLineSaveWorkspace(t *testing.T, orderBy string) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "reference", "workspace"), root)
	edit := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n}", "    attribute shippedOn type std.date\n    attribute version type std.integer\n}")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n    column sales.order_line.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    primary-key sales.order_line.order_line_id\n",
		"    primary-key sales.order_line.order_line_id\n    version sales.order_line.version\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column shipped_on -> sales.order_line.shipped_on\n        column row_version -> sales.order_line.version\n")
	edit("databases/sales-core/contracts/order-line.tei", "    read sales.order_line\n", "    read sales.order_line\n    write sales.order_line.unit_price\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.sql", "    shipped_on\nFROM", "    shipped_on,\n    row_version\nFROM")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.sql", "ORDER BY line_number, order_line_id", orderBy)

	writeTestFile(t, root, "semantic/sales/line-actions.tei", `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    output sales.order_line
    effect update sales.order_line
}
`)
	// The record pattern is what the existing Command path executes.
	writeTestFile(t, root, "applications/order-entry/patterns/line-update.tei", `pattern order_entry.line_update record {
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
	// The command pattern is the Action the Host authorizes, and the only place
	// that declares how a caller reaches the Capability over HTTP.
	writeTestFile(t, root, "applications/order-entry/patterns/line-update-http.tei", `pattern order_entry.line_update_http command {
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
	writeTestFile(t, root, "applications/order-entry/realizations/update-line.tei", "realize sales.update_line with custom go\n")
	return root
}
