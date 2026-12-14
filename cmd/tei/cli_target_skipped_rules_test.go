package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// relationUniqueRuleSource adds one rule kind the Go target does not lower to
// the fixture Workspace, so the default selection has something to skip.
const relationUniqueRuleSource = `namespace sales

validation sales.order.lines.max_unique relation-unique {
  relation sales.order.lines
  attribute sales.order_line.max_quantity
}
`

// The CLI reports the rules the default selection did not lower, with the
// generator's reason, instead of leaving the caller to infer the gap from the
// rule list.
func TestTargetReportsRulesTheDefaultSelectionSkipped(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "internal", "semantic", "validationgen", "testdata", "within"), root)
	dir := filepath.Join(root, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skipped-rule.tei"), []byte(relationUniqueRuleSource), 0o600); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target", "-workspace", root, "-out", dest, "-no-checkout")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("target without -rule: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK {
		t.Fatalf("unexpected target result: %s (%v)", output, err)
	}
	if len(envelope.Result.Rules) != 2 {
		t.Fatalf("default selection lowered %d rules, expected the two within rules: %s", len(envelope.Result.Rules), output)
	}
	if len(envelope.Result.SkippedRules) != 1 ||
		envelope.Result.SkippedRules[0].ID != "sales.order.lines.max_unique" ||
		!strings.Contains(envelope.Result.SkippedRules[0].Reason, "relation-unique") {
		t.Fatalf("the CLI did not report the skipped rule and its reason: %s", output)
	}
	warned := false
	for _, warning := range envelope.Result.Warnings {
		if strings.Contains(warning, "skippedRules") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("the CLI did not warn that rules were skipped: %s", output)
	}
}
