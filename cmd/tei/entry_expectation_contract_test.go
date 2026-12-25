package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The CLI is one existing entry. Preconditions use the existing input map's
// reserved names (expectedVersion, expected:<attribute>), not new pattern
// grammar. A capability input that uses the reserved name collides with the
// precondition namespace and must be refused, not silently chosen over it.
// No database is used: the reference executor never persists.
func TestTheCLIKeepsTheCheckInputNamespaceSeparateFromCapabilityInputs(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	files := map[string]string{
		"semantic/sales/line-actions.tei": `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    input expected_version std.integer
    outcome updated sales.order_line
    effect update sales.order_line
}

capability cancel_line {
    input order_line_id sales.order_line_id
    input reason std.code
    outcome cancelled sales.order_line
    effect update sales.order_line
}
`,
		"applications/order-entry/patterns/line-update.tei": `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.unit_price
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
            input expected_version sales.order_line.line_number
        }
        command sales.cancel_line {
            input order_line_id sales.order_line.order_line_id
            input reason sales.order_line.item_code
        }
    }
}
`,
	}
	for path, content := range files {
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// A normal capability command accepts the reserved namespace as a
	// precondition input; the reference executor runs without persisting.
	cancelArgs := []string{
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.line_update", "-command", "sales.cancel_line",
		"-input", "order_line_id=3",
		"-input", "reason=customer-request",
		"-input", "expected:sales.order_line.unit_price=0",
		"-execute", "-format", "json",
	}
	cancel := runCLIProcessWithStreams(t, binary, cancelArgs...)
	if cancel.code != 0 {
		t.Fatalf("a reserved expected-state input failed the existing CLI entry: code=%d stdout=%s stderr=%s", cancel.code, cancel.stdout, cancel.stderr)
	}

	// The capability declares an input named expectedVersion. Supplying that
	// name is ambiguous between the write input and the business version; the
	// entry must refuse instead of letting one meaning overwrite the other.
	collisionArgs := []string{
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.line_update", "-command", "sales.update_line",
		"-input", "order_line_id=3",
		"-input", "unit_price=25",
		"-input", "expected_version=7",
		"-execute", "-format", "json",
	}
	collision := runCLIProcessWithStreams(t, binary, collisionArgs...)
	output := collision.stdout + collision.stderr
	if collision.code == 0 {
		t.Fatalf("the reserved-name collision succeeded: %s", output)
	}
	if !strings.Contains(output, "name collision is refused") {
		t.Fatalf("the refusal does not name the reserved-name collision: %s", output)
	}
}
