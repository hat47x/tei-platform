package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// A plan runs the same rule selection as generation. A caller deciding whether
// to publish should not have to write the application to learn what it omits.
func TestTargetPlanReportsRulesTheDefaultSelectionSkipped(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	const skippedRule = "sales.order.lines.line_number_unique"
	const selectedRule = "sales.order_line.quantity_positive"
	const reader = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	for _, tc := range []struct {
		name         string
		flags        []string
		wantSkipped  int
		wantRelation bool
	}{
		{name: "default", wantSkipped: 1},
		{name: "place", flags: []string{"-place"}, wantSkipped: 1},
		{name: "named rule", flags: []string{"-rule", selectedRule}},
		{name: "reader covers every rule", flags: []string{"-reader", reader}, wantRelation: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "out")
			run := func(extra ...string) targetEnvelope {
				t.Helper()
				args := []string{"target", "-workspace", root, "-out", dest, "-no-checkout"}
				args = append(args, tc.flags...)
				args = append(args, extra...)
				output, err := exec.Command(sharedCLIBinary(t), args...).CombinedOutput()
				if err != nil {
					t.Fatalf("target %v: %v\n%s", args, err, output)
				}
				var envelope targetEnvelope
				if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK {
					t.Fatalf("unexpected target result: %s (%v)", output, err)
				}
				return envelope
			}

			plan := run("-plan")
			if plan.Mode != "plan" || plan.Result.Plan == nil || !plan.Result.Plan.ReadOnly {
				t.Fatalf("expected a read-only plan, got mode=%s plan=%+v", plan.Mode, plan.Result.Plan)
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Fatalf("the plan must not create the destination: %v", err)
			}
			actual := run()
			if got := len(plan.Result.SkippedRules); got != tc.wantSkipped {
				t.Fatalf("plan skipped %d rules, want %d; generation skips: %+v", got, tc.wantSkipped, actual.Result.SkippedRules)
			}
			if tc.wantSkipped != 0 {
				skip := plan.Result.SkippedRules[0]
				if skip.ID != skippedRule || skip.Code != "RELATION_RULE_NEEDS_READER" || !strings.Contains(skip.Reason, "relation-unique") ||
					!strings.Contains(skip.Reason, "explicitly selected with -reader") || !strings.Contains(skip.Reason, "header-detail binding for sales.order.lines") {
					t.Fatalf("plan must name the omitted rule and how to select a reader for it: %+v", skip)
				}
			}
			var hasRelation bool
			for _, rule := range plan.Result.Rules {
				hasRelation = hasRelation || rule.ID == skippedRule
			}
			if hasRelation != tc.wantRelation {
				t.Fatalf("plan contains %s = %t, want %t: %+v", skippedRule, hasRelation, tc.wantRelation, plan.Result.Rules)
			}
			if !slices.Equal(plan.Result.SkippedRules, actual.Result.SkippedRules) ||
				!slices.Equal(plan.Result.Warnings, actual.Result.Warnings) {
				t.Fatalf("plan and generation disagree on skipped rules or warnings: plan=%+v / %+v; generated=%+v / %+v",
					plan.Result.SkippedRules, plan.Result.Warnings, actual.Result.SkippedRules, actual.Result.Warnings)
			}
			var skipWarnings int
			for _, warning := range plan.Result.Warnings {
				if strings.Contains(warning, "skippedRules") {
					if warning != "1 rule(s) were not lowered for this rule selection; see skippedRules for details" {
						t.Fatalf("warning must describe this rule selection, not a target limitation: %q", warning)
					}
					skipWarnings++
				}
			}
			if skipWarnings != tc.wantSkipped {
				t.Fatalf("plan skip-warning count %d, want %d: %+v", skipWarnings, tc.wantSkipped, plan.Result.Warnings)
			}
			if !slices.Equal(plan.Result.Rules, actual.Result.Rules) ||
				!slices.Equal(plan.Result.Files, actual.Result.Files) ||
				plan.Result.InputRecordDigest != actual.Result.InputRecordDigest {
				t.Fatal("reporting skipped rules must not change the planned rules, files or input record")
			}
		})
	}

	t.Run("named relation alone cannot replace a reader", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "out")
		out := runCLIProcessWithStreams(t, sharedCLIBinary(t), "target", "-workspace", root,
			"-out", dest, "-no-checkout", "-plan", "-rule", skippedRule)
		var envelope targetEnvelope
		err := json.Unmarshal([]byte(out.stdout), &envelope)
		if out.code != 2 || err != nil || envelope.OK || envelope.Error == nil ||
			envelope.Error.Code != resultCodeTargetRuleNotLowerable ||
			!strings.Contains(envelope.Error.Message, "Rule "+skippedRule) ||
			!strings.Contains(envelope.Error.Message, "has no reader") {
			t.Fatalf("naming the rule alone must refuse without a reader: code=%d %s%s", out.code, out.stdout, out.stderr)
		}
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			t.Fatalf("a refused plan must not create the destination: %v", err)
		}
	})
}
