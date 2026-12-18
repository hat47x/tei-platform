package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The expected decisions are hand-written for a limit of five, not copied
// from another adapter. CSV and JSON carry the same input to the DSL; the
// Notebook filters the same values under local column names. NULL remains
// outside the shared predicate: a rule is undecided, while a Notebook ordering
// expression is rejected. Here the P0-2 CLI maps both a negative decision and
// an undecided decision to exit 1, so the test checks the JSON state as well.
func TestDslScalarComparisonAcrossTableAndCLI(t *testing.T) {
	const rule = "demo.item.qty_at_most"
	const source = `namespace demo
data Item
  attribute qty std.decimal
  attribute cap std.decimal
operator demo.at_most
  takes value: number
  takes limit: number
implement demo.at_most use tei.number.every-at-most
rule demo.item.qty_at_most:
  demo.item.qty is demo.at_most limit: demo.item.cap
`
	for _, tc := range []struct {
		name, csv, json, state string
		dslExit, notebookCount int
	}{
		{"below", "4", "4", "satisfied", 0, 1},
		{"equal", "5", "5", "satisfied", 0, 1},
		{"above", "6", "6", "not-satisfied", 1, 0},
		{"null", "", "null", "undecided", 1, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			script := ":rows-csv demo.item rows.csv\n:decide " + rule + "\n"
			for name, body := range map[string]string{
				"rule.dsl":   source,
				"rows.csv":   "demo.item.qty,demo.item.cap\n" + tc.csv + ",5\n",
				"table.csv":  "qty,cap\n" + tc.csv + ",5\n",
				"rows.json":  `{"demo.item":[{"demo.item.qty":` + tc.json + `,"demo.item.cap":5}]}`,
				"script.txt": script,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, path := range []struct {
				name  string
				stdin string
				args  []string
			}{
				{"dsl-shell-csv", "", []string{"-script", "script.txt"}},
				{"dsl-shell-stdin", script, nil},
				{"dsl-cli-json", "", []string{"-rows", "rows.json", "-decide", rule, "-json"}},
			} {
				t.Run(path.name, func(t *testing.T) {
					out, stderr, code := notebookBoundaryRun(t, dir, path.stdin, append([]string{"dsl", "-file", "rule.dsl"}, path.args...)...)
					if code != tc.dslExit {
						t.Fatalf("exit=%d want %d, stdout=%q stderr=%q", code, tc.dslExit, out, stderr)
					}
					lines := strings.Split(strings.TrimSpace(out), "\n")
					var decision struct{ Rule, State, Coverage, Reason string }
					coverage, reason := "complete", "all-rows-hold"
					switch tc.name {
					case "above":
						reason = "counterexample-at-row-1"
					case "null":
						coverage, reason = "partial", "value-absent-at-row-1"
					}
					if err := json.Unmarshal([]byte(lines[len(lines)-1]), &decision); err != nil ||
						decision.Rule != rule || decision.State != tc.state || decision.Coverage != coverage || decision.Reason != reason {
						t.Fatalf("decision=%+v want rule=%s state=%s coverage=%s reason=%q, decode=%v stdout=%q", decision, rule, tc.state, coverage, reason, err, out)
					}
				})
			}
			const count = `count(filter(load("table.csv"), qty <= cap))`
			if tc.notebookCount < 0 {
				out, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", count)
				if code != 2 || !strings.Contains(out+stderr, "null has no order") {
					t.Fatalf("notebook null: exit=%d stdout=%q stderr=%q", code, out, stderr)
				}
				return
			}
			cell := `expect(` + count + `, ` + strconv.Itoa(tc.notebookCount) + `, "matching rows")`
			if out, stderr, code := notebookBoundaryRun(t, dir, "", "notebook", "-eval", cell); code != 0 {
				t.Fatalf("notebook: exit=%d stdout=%q stderr=%q", code, out, stderr)
			}
		})
	}
}
