package main

import (
	"strings"
	"testing"

	"tei/internal/driver"
	"tei/internal/failure"
	"tei/internal/scenariotest"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// The scenario path (`tei scenario run`) carries an undecided rule as a plain
// error: `TEI_VALIDATION_UNDECIDED: Canonical Validation <id> is neither
// satisfied nor not-satisfied: <reason>` (cmd/tei/scenario_validation.go).
//
// Measured (2026-12-10) through the real `executeScenarioValidations`: this
// error does not classify into the unified failure model — `failure.AsFailure`
// reports no Failure and every predicate is false, exactly like the
// precondition stop that §15.5.5 records. The gap therefore covers both
// callers that *stop* on an undecided rule (scenario and RunPlan
// precondition), not only the precondition one.
//
// The scenario path's own tests judge the wording; this test judges the
// classification, so the two records stay separable: a stop on an undecided
// rule is not a business rejection, not a technical failure, and carries no
// unknown effect from the model's point of view — which is precisely why the
// classification is left to the owner.
//
// Driving the real `executeScenarioValidations` is deliberate: if it starts
// returning a `failure.Failure`, the assertions fail and name the change.

func TestScenarioUndecidedErrorIsNotClassifiedByTheFailureModel(t *testing.T) {
	// The real scenario execution, driven exactly as
	// TestScenarioCannotStateAReadAttemptAndStaysUndecided drives it: the
	// multi-input rule whose subject and `high:` input both come from data, so
	// the run stops on an undecided rule.
	loaded, err := workspace.Load(scenarioWithinWorkspace(t))
	if err != nil {
		t.Fatalf("the Workspace declaring the multi-input rule did not load: %v", err)
	}
	step := scenariotest.Step{
		ID: "within", Operation: "evaluate-validations",
		ExpectValidations: map[string]string{withinRuleID: "satisfied"},
	}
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
		t.Fatal("the scenario decided the rule although a Fixture cannot state a Read Attempt")
	}
	if !strings.Contains(err.Error(), "TEI_VALIDATION_UNDECIDED") {
		t.Fatalf("the error lost its undecided marker: %v", err)
	}

	if _, isFailure := failure.AsFailure(err); isFailure {
		t.Fatalf("the scenario undecided error classified as a failure.Failure; the scenario stop now carries the failure model's axes, so the design record's failure-model notes can state which axis it maps to")
	}
	if failure.IsBusinessRejection(err) {
		t.Fatalf("the scenario undecided error classified as a business rejection; that would turn 'nobody could tell' into 'the business condition failed'")
	}
	if failure.IsTechnicalFailure(err) {
		t.Fatalf("the scenario undecided error classified as a technical failure")
	}
	if failure.EffectMayBeUnknown(err) {
		t.Fatalf("the scenario undecided error classified with an unknown effect")
	}
	if failure.IsRetryable(err) {
		t.Fatalf("the scenario undecided error classified as retryable")
	}
}
