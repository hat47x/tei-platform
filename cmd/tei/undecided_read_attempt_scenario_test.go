package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/driver"
	"tei/internal/scenariotest"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// `read-attempt-unknown` is the one undecided reason no real-database test
// names. This file measures where it can and cannot appear, from the meaning of
// the reason rather than from the code that reports it.
//
// The meaning: a rule that reads more than one of its inputs from data can only
// be decided when the reader can say those values came from one Read Attempt.
// A reader that cannot say so must leave the rule undecided, because assuming a
// common snapshot is exactly what the decision record forbids.
//
// Two product paths read rules, and they differ in what they can say:
//
//   - the scenario path (`tei scenario run`) reads a Validation Fixture. A
//     Fixture is a bag of named values; it has no notion of an attempt. So this
//     path must report `read-attempt-unknown`.
//   - the view path (`tei view`) reads one Contract Query execution. That is one
//     attempt by construction, so the path must decide the rule instead.
//
// Both are measured here. Reaching the reason in one path and not the other is
// the finding; a test that only showed the reason is absent would not show that
// the condition was even exercised.

const withinRuleID = "sales.order_line.quantity_within_price"

// scenarioWithinWorkspace declares a multi-input operator rule whose subject and
// `high:` input both come from data, so the rule needs a Read Attempt.
func scenarioWithinWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: scenario_within\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n" +
			"languages:\n  - tei.rule-authoring/v0\n" +
			"implementations:\n  - operator: sales.within\n    use: tei.number.within\n",
		"semantic/sales/order.tei": "namespace sales\n\ndata OrderLine {\n" +
			"    attribute quantity type std.decimal\n" +
			"    attribute unit_price type std.decimal\n}\n",
		"semantic/sales/within-rule.tei.md": "# 数量は単価の範囲にある\n\n" +
			"数量は0以上、単価以下である。\n\n" +
			"```tei\nnamespace sales\n\n" +
			"operator sales.within:\n  takes value: number\n  takes low: number\n  takes high: number\n\n" +
			"rule " + withinRuleID + ":\n" +
			"  sales.order_line.quantity is sales.within low: 0 high: sales.order_line.unit_price\n```\n",
		"applications/order-check/application.tei": "application order_check {\n    uses semantic sales\n" +
			"    uses validation " + withinRuleID + "\n}\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestScenarioCannotStateAReadAttemptAndStaysUndecided measures the path that
// must report `read-attempt-unknown`: a Fixture has no attempt to state.
func TestScenarioCannotStateAReadAttemptAndStaysUndecided(t *testing.T) {
	loaded, err := workspace.Load(scenarioWithinWorkspace(t))
	if err != nil {
		t.Fatalf("the Workspace declaring the multi-input rule did not load: %v", err)
	}
	step := scenariotest.Step{
		ID: "within", Operation: "evaluate-validations",
		ExpectValidations: map[string]string{withinRuleID: "satisfied"},
	}
	// Both inputs the rule reads from data are present, so the only thing that
	// could stop the decision is the attempt identity: having the values is not
	// the same as knowing they are one snapshot.
	fixture := scenariotest.ValidationFixture{Numbers: map[string]string{
		"sales.order_line.quantity":   "5",
		"sales.order_line.unit_price": "10",
	}}

	_, _, err = executeScenarioValidations(
		driver.NewResolver(loaded.World), "order_check", step, fixture,
		scenarioImplementationSelections(loaded.OperatorImplementations),
		validationeval.BuiltinImplementations(),
	)
	if err == nil {
		t.Fatalf("the scenario decided the rule although a Fixture cannot state a Read Attempt")
	}
	if !strings.Contains(err.Error(), "TEI_VALIDATION_UNDECIDED") {
		t.Fatalf("the scenario stopped for another reason than an undecided rule: %v", err)
	}
	if !strings.Contains(err.Error(), string(validationeval.UndecidedReadAttemptUnknown)) {
		t.Fatalf("the undecided reason is not %q: %v", validationeval.UndecidedReadAttemptUnknown, err)
	}
}
