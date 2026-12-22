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
		// The code is what a caller branches on. Matching the prose would
		// break the day the sentence is improved, and a skipped rule has to
		// stay visible as skipped rather than being read as a rule that
		// answered "undecided".
		envelope.Result.SkippedRules[0].Code != "RELATION_RULE_NEEDS_READER" ||
		!strings.Contains(envelope.Result.SkippedRules[0].Reason, "relation-unique") {
		t.Fatalf("the CLI did not report the skipped rule, its code and its reason: %s", output)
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

// Naming a Rule this target does not lower is a refusal, not a skip: a caller
// that asked for that Rule has to hear it. The refusal gets its own code
// (TARGET_RULE_NOT_LOWERABLE) instead of WORKSPACE_LOAD_FAILED, because the
// Workspace was read and it is the Rule's own declaration the target cannot
// realize.
func TestTargetRefusesANamedRuleItCannotLower(t *testing.T) {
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
	cmd := exec.Command(sharedCLIBinary(t), "target",
		"-workspace", root, "-out", dest, "-no-checkout",
		"-rule", "sales.order.lines.max_unique")
	output, err := cmd.CombinedOutput()
	var envelope targetEnvelope
	if decodeErr := json.Unmarshal(output, &envelope); decodeErr != nil {
		t.Fatalf("the refusal did not answer an envelope: %v\n%s", decodeErr, output)
	}
	if err == nil {
		t.Fatalf("naming an unlowerable rule succeeded: %s", output)
	}
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 {
		t.Fatalf("exit code=%v, want 2 (the caller named a rule it cannot have)", err)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetRuleNotLowerable {
		t.Fatalf("error=%+v, want %s", envelope.Error, resultCodeTargetRuleNotLowerable)
	}
	if !strings.Contains(envelope.Error.Message, "sales.order.lines.max_unique") {
		t.Fatalf("the refusal does not name the rule: %q", envelope.Error.Message)
	}
	// The rule is lowerable; what is missing is the read that answers its
	// relation. The refusal says so, so the fix is "name a reader", not "rewrite
	// the rule".
	if !strings.Contains(envelope.Error.Message, "header-detail binding") {
		t.Fatalf("the refusal does not say the read is what is missing: %q", envelope.Error.Message)
	}
	if len(envelope.Result.SkippedRules) != 0 {
		t.Fatalf("a named rule was reported as a skip: %+v", envelope.Result.SkippedRules)
	}
	// Nothing was written: a refused generation is not a partial one.
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("a refused generation wrote the output directory")
	}
}
