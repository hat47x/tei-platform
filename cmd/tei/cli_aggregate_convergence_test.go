package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDslAggregateConvergence(t *testing.T) {
	// The same observed amounts are 2, NULL, 4. Notebook skips NULL (sum 6,
	// mean 3). The fixture explicitly maps absence to zero (mean 2), but
	// the same mapping cannot fabricate a column that was not read.
	fixture, err := filepath.Abs(filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "aggregates2.demo.dsl"))
	if err != nil {
		t.Fatal(err)
	}
	const rule = "sales.order_line.mean_at_most"
	for _, tc := range []struct {
		name, limit, middle, jsonMiddle, state, reason, coverage string
		code                                                     int
	}{
		{"equal", "2", "", "null", "satisfied", "rows-hold", "complete", 0},
		{"above", "1", "", "null", "not-satisfied", "counterexample-in-rows", "complete", 1},
		{"unread", "2", `\N`, `{"unread":true}`, "undecided", "value-not-read-at-row-2", "partial", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range map[string]string{
				"rows.csv":  "sales.order_line.amount,sales.order_line.limit\n2," + tc.limit + "\n" + tc.middle + "," + tc.limit + "\n4," + tc.limit + "\n",
				"rows.json": `{"sales.order_line":[{"sales.order_line.amount":2,"sales.order_line.limit":` + tc.limit + `},{"sales.order_line.amount":` + tc.jsonMiddle + `,"sales.order_line.limit":` + tc.limit + `},{"sales.order_line.amount":4,"sales.order_line.limit":` + tc.limit + `}]}`,
				"table.csv": "amount\n2\n" + `"` + tc.middle + `"` + "\n4\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"-rows", "rows.json", "-decide", rule, "-json"}, nil} {
				stdin := ""
				if args == nil {
					stdin = ":rows-csv sales.order_line rows.csv\n:decide " + rule + "\n"
				}
				out, stderr, code := notebookBoundaryRun(t, dir, stdin, append([]string{"dsl", "-file", fixture}, args...)...)
				lines := strings.Split(strings.TrimSpace(out), "\n")
				var decision struct{ Rule, State, Reason, Coverage string }
				if err := json.Unmarshal([]byte(lines[len(lines)-1]), &decision); err != nil || code != tc.code || decision.Rule != rule || decision.State != tc.state || decision.Reason != tc.reason || decision.Coverage != tc.coverage {
					t.Fatalf("args=%v exit=%d want=%d decision=%+v decode=%v stdout=%q stderr=%q", args, code, tc.code, decision, err, out, stderr)
				}
			}
			if tc.name == "unread" {
				return
			} // The Notebook CSV loader does not carry unread cells.
			const cell = `rows = load("table.csv")
expect(sum(rows, amount), 6, "sum")
expect(avg(rows, amount), 3, "mean")`
			if out, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", cell); code != 0 {
				t.Fatalf("notebook exit=%d stdout=%q stderr=%q", code, out, stderr)
			}
		})
	}
}
