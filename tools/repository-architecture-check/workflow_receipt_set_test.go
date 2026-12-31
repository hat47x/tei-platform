package architecturecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the actual required-name and receipt checks of the PostgreSQL job.
// A count alone, or a name read as a regular expression, passes a log that lost
// a required case (#9504).
func TestWorkflowReceiptsAreMatchedAsExactSets(t *testing.T) {
	bash := "bash"
	if runtime.GOOS == "windows" {
		bash = filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
		if _, err := os.Stat(bash); err != nil {
			t.Skip("Git Bash is not installed at the default Windows location")
		}
	}
	body, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "tei-postgres-unrun-suites-ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, script, found := strings.Cut(strings.ReplaceAll(string(body), "\r\n", "\n"), "          # END generated: ci-selection required\n")
	if !found {
		t.Fatal("missing generated required list")
	}
	script, _, found = strings.Cut(script, "\n      - name: ")
	if !found {
		t.Fatal("missing the step after the receipt checks")
	}
	script = "set -euo pipefail\nlog=go-test.log\nrequired=('TestA/sales.order_line')\n" + script

	const (
		dom  = "    x_test.go:1: actual Chrome DOM verified for order "
		form = "    x_test.go:1: actual shipped form Chrome submission verified for order "
		rule = "    x_test.go:1: actual rule-change Chrome DOM verified for order 1001 (stage "
	)
	lines := []string{"    --- PASS: TestA/sales.order_line (0.00s)"}
	for _, stage := range []string{"before", "after"} {
		for _, order := range []string{"1001", "1002", "1003"} {
			lines = append(lines, dom+order+" (TestDestinationOrderChangeReadViaCLIFromPostgres/"+stage+"/"+order+")")
		}
		lines = append(lines, rule+stage+")")
	}
	for _, order := range []string{"1001", "1002"} {
		lines = append(lines,
			form+order+" (TestFirstChangeGuideRunsEndToEnd/selected-order-"+order+")",
			form+order+" (TestFirstChangeGuideRunsEndToEnd/documented-step-5-go-run/published-go-run-order-"+order+")")
	}
	lines = append(lines,
		"    x_test.go:1: first-change guide steps 0-5 verified end to end against real PostgreSQL and Chrome: steps 0-4 literal shell; step 5 documented go run and shipped Web binary (both selected orders through the shipped form's visible inputs and Submit button)",
		"    x_test.go:1: actual first Web HTTP Chrome DOM verified for order 1001")
	good := strings.Join(lines, "\n") + "\n"

	for _, tc := range []struct {
		name, old, new string
		pass           bool
	}{
		{name: "expected set", pass: true},
		{name: "NUL byte elsewhere in the log", old: "--- PASS", new: "x\x00y\n    --- PASS", pass: true},
		{name: "near name only", old: "sales.order_line", new: "salesXorder_line"},
		{name: "stage repeated", old: "/after/1003)", new: "/before/1003)"},
		{name: "entrance repeated", old: "/documented-step-5-go-run/published-go-run-order-1002", new: "/selected-order-1002"},
		{name: "rule stage repeated", old: "(stage after)", new: "(stage before)"},
		{name: "other order", old: "order 1003 (TestDestinationOrderChangeReadViaCLIFromPostgres/after/1003)", new: "order 1004 (TestDestinationOrderChangeReadViaCLIFromPostgres/after/1004)"},
		{name: "single receipt for a longer order number", old: "first Web HTTP Chrome DOM verified for order 1001", new: "first Web HTTP Chrome DOM verified for order 10010"},
		{name: "a second single receipt", old: "    x_test.go:1: actual first Web HTTP", new: "    x_test.go:1: actual first Web HTTP Chrome DOM verified for order 1002\n    x_test.go:1: actual first Web HTTP"},
		// A line is one t.Log line, whole: not two receipts, not a longer sentence.
		{name: "receipt twice on one line", old: "(stage before)", new: "(stage before) actual rule-change Chrome DOM verified for order 1001 (stage before)"},
		{name: "another receipt ahead on the line", old: "    x_test.go:1: actual first Web HTTP", new: "    x_test.go:1: actual first Web HTTP Chrome DOM verified for order 9999 actual first Web HTTP"},
		{name: "receipt without a test log prefix", old: "    x_test.go:1: actual first Web HTTP", new: "actual first Web HTTP"},
		{name: "receipt behind other text", old: "    x_test.go:1: actual first Web HTTP", new: "    x_test.go:1: skipped: actual first Web HTTP"},
		{name: "single receipt missing", old: "actual first Web HTTP", new: "no first Web HTTP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := good
			if tc.old != "" {
				if log = strings.Replace(good, tc.old, tc.new, 1); log == good {
					t.Fatalf("the case did not change the log: %q", tc.old)
				}
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go-test.log"), []byte(log), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bash, "-c", script)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.pass {
				t.Fatalf("pass=%t, got %v\n%s", tc.pass, err, out)
			}
		})
	}
}
