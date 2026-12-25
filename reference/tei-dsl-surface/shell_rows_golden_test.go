package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Shell's decision path is fixed as checked-in expected text too: the script
// loads a row set, reports the read, decides two rules from the same source
// (one counterexample, one witness) and digests the session. The answers were
// checked against fixtures/expected.concepts.json before saving: qty_at_most is
// not-satisfied and some_above_cap is satisfied.
func TestShellRowsAndDecisionsMatchTheExpectedOutput(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "concepts.demo.dsl"))
	script, err := os.ReadFile(filepath.Join("fixtures", "concepts.rows.script"))
	if err != nil {
		t.Fatalf("read script: %v", err)
	}
	expected, err := os.ReadFile(filepath.Join("fixtures", "expected.concepts.rows.shell.txt"))
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out}
	code, err := sh.RunScript(string(script))
	if err != nil {
		t.Fatalf("script: %v\n%s", err, out.String())
	}
	// A not-satisfied decision is reported as a false exit; the digest that
	// follows succeeds, and the highest code the script reached is kept.
	if code != ShellFalse {
		t.Fatalf("exit = %d, want %d\n%s", code, ShellFalse, out.String())
	}
	normalize := func(s string) string {
		return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	}
	got, want := normalize(out.String()), normalize(string(expected))
	if got != want {
		t.Fatalf("shell rows/decisions differ:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// The same Shell observation reports the product boundaries of a source the
// reference accepts: sales.partial states `refutes on some rows` on an operator
// that reads no column over all rows (D5), so :check-projectability answers
// with that boundary and a false exit while the reference semantics stay intact.
func TestShellReportsProjectabilityBoundary(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.partial.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out}
	code, err := sh.RunScript(":check-projectability\n")
	if err != nil {
		t.Fatalf("script: %v", err)
	}
	if code != ShellFalse {
		t.Fatalf("exit = %d, want %d\n%s", code, ShellFalse, out.String())
	}
	if !strings.Contains(out.String(), "product boundary E_PRODUCT_RULE_ROW_FLAG") {
		t.Fatalf("boundary not reported:\n%s", out.String())
	}
}
