package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The CLI is one existing entry. The command declaration states the expected
// state separately from the capability inputs; the CLI passes the named value
// to the typed plan, and a missing declaration is refused before execution.
// No database is used: the reference executor never persists.
func TestTheCLICarriesTheDeclaredExpectedStateAndRefusesWithoutIt(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	files := map[string]string{
		"semantic/sales/line-actions.tei": `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    outcome updated sales.order_line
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
            expect expected_unit_price sales.order_line.unit_price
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

	base := []string{
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.line_update", "-command", "sales.update_line",
	}
	withExpected := append(append([]string{}, base...),
		"-input", "order_line_id=3",
		"-input", "unit_price=25",
		"-input", "expected_unit_price=0",
		"-format", "json")
	got := runCLIProcessWithStreams(t, binary, withExpected...)
	if got.code != 0 {
		t.Fatalf("plan with the declared expected state failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	var report struct {
		Result struct {
			Ready  bool `json:"ready"`
			Inputs []struct {
				Name     string `json:"name"`
				Value    string `json:"value"`
				Provided bool   `json:"provided"`
				Expected bool   `json:"expected"`
			} `json:"inputs"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("decode the plan report: %v\n%s", err, got.stdout)
	}
	if !report.Result.Ready {
		t.Fatalf("plan is not ready with the declared expected state: %s", got.stdout)
	}
	seen := map[string]bool{}
	for _, input := range report.Result.Inputs {
		seen[input.Name] = input.Provided
		if input.Name == "expected_unit_price" && (!input.Expected || input.Value != "0") {
			t.Fatalf("expected_unit_price was not carried as expected state 0: %+v", input)
		}
	}
	if !seen["expected_unit_price"] {
		t.Fatalf("the typed plan does not name expected_unit_price: %s", got.stdout)
	}

	// No expected state is stated: the CLI must refuse before execution and
	// must not rely on the displayed row number or a new value.
	withoutExpected := append(append([]string{}, base...),
		"-input", "order_line_id=3",
		"-input", "unit_price=25",
		"-execute", "-format", "json")
	refused := runCLIProcessWithStreams(t, binary, withoutExpected...)
	output := refused.stdout + refused.stderr
	if refused.code == 0 {
		t.Fatalf("execution without the declared expected state succeeded: %s", output)
	}
	if !strings.Contains(output, "INVALID_COMMAND_INPUT") || !strings.Contains(output, "expected_unit_price") {
		t.Fatalf("refusal does not name the missing declared expected state: %s", output)
	}
}
