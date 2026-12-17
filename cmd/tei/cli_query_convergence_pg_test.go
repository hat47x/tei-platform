package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// This projects only the fixture's small, present integer quantities. It
// does not grant Notebook cli() access to view or convert arbitrary Query data.
func TestDslAndNotebookEvaluateObservedPostgresQuantities(t *testing.T) {
	binary, _ := rowScopedProductFixture(t)
	root := rowScopedProductWorkspace(t)
	const attr = "sales.order_line.quantity"
	const rule = "sales.order_line.quantities_bounded"
	for _, tc := range []struct {
		order      string
		quantities map[string]int
		bounded    int
		state      string
		code       int
	}{
		{"1001", map[string]int{"1": 2, "2": 0, "3": 5}, 3, "satisfied", 0},
		{"1002", map[string]int{"4": 3, "5": 12}, 1, "not-satisfied", 1},
	} {
		t.Run(tc.order, func(t *testing.T) {
			envelope, observed := runRowScopedProductView(t, binary, root, tc.order)
			if observed.code != 0 || !envelope.OK || envelope.Result == nil || envelope.Result.Coverage != "complete" || envelope.Result.PerRelation["sales.order.lines.quantity_at_most_5"] != tc.state {
				t.Fatalf("view did not return the expected complete decision for order %s: exit=%d", tc.order, observed.code)
			}
			var wire struct {
				Result struct {
					Rows []struct {
						Key    string
						Fields map[string]struct {
							State string
							Value json.RawMessage
						}
					}
				}
			}
			if err := json.Unmarshal([]byte(observed.stdout), &wire); err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			var dslCSV, notebookCSV strings.Builder
			dslCSV.WriteString(attr + ",sales.order_line.limit\n")
			notebookCSV.WriteString("quantity\n")
			for _, row := range wire.Result.Rows {
				want, ok := tc.quantities[row.Key]
				field := row.Fields[attr]
				// The product sends NUMERIC as an exact decimal string, not
				// a JSON number. This fixture uses scale 3 and small integers.
				var quantity string
				err := json.Unmarshal(field.Value, &quantity)
				if !ok || seen[row.Key] || field.State != "present" || err != nil || quantity != strconv.Itoa(want)+".000" {
					t.Fatalf("key %q: expected present quantity %d exactly once, got state=%q value=%s", row.Key, want, field.State, field.Value)
				}
				seen[row.Key] = true
				dslCSV.WriteString(quantity + ",5\n")
				notebookCSV.WriteString(quantity + "\n")
			}
			if len(seen) != len(tc.quantities) {
				t.Fatalf("observed keys=%v, expected %v", seen, tc.quantities)
			}
			dir := t.TempDir()
			for name, body := range map[string]string{"dsl.csv": dslCSV.String(), "table.csv": notebookCSV.String(), "check.txt": ":rows-csv sales.order_line dsl.csv " + envelope.Result.Coverage + "\n:decide " + rule + "\n"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			fixture, err := filepath.Abs(filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "scope.demo.dsl"))
			if err != nil {
				t.Fatal(err)
			}
			out, stderr, code := notebookBoundaryRun(t, dir, "", "dsl", "-file", fixture, "-script", "check.txt")
			lines := strings.Split(strings.TrimSpace(out), "\n")
			var decision struct{ Rule, State, Coverage string }
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &decision); err != nil || code != tc.code || decision.Rule != rule || decision.State != tc.state || decision.Coverage != "complete" {
				t.Fatalf("DSL exit=%d decode=%v output=%q stderr=%q", code, err, out, stderr)
			}
			cell := `expect(count(filter(load("table.csv"), quantity <= 5)), ` + strconv.Itoa(tc.bounded) + `, "observed bounded rows")`
			if out, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", cell); code != 0 {
				t.Fatalf("Notebook exit=%d out=%q stderr=%q", code, out, stderr)
			}
		})
	}
}
