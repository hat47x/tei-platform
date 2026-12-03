package knowledgecontext

import (
	"strings"
	"testing"

	"tei/internal/subject"
)

// A model whose attributes no longer satisfy the cross-references it declares is
// broken even though the subject element is still present. The review plan used
// to say nothing about that, so a plan pin agreed with a broken model and the
// "stop when evidence is unresolved" rule never fired (#6713).
func TestBuilderReviewPlanReportsModelValidationErrorsAsUnresolved(t *testing.T) {
	context := Context{
		Subject: subject.Subject{Kind: "semantic-data", ID: "sales.order"},
		Validation: &ValidationSummary{
			ErrorCount: 5,
			Codes:      []string{"UNKNOWN_QUERY_RESULT_ATTRIBUTE"},
		},
	}
	plan := BuildBuilderReviewPlan(context)
	if len(plan.Unresolved) == 0 {
		t.Fatal("a broken model produced a plan with no unresolved entry")
	}
	found := false
	for _, word := range plan.Unresolved {
		if word == "model-validation-has-errors" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the plan does not name the validation defect: %v", plan.Unresolved)
	}
	// The stop rule that must now fire is still one of the plan's own rules.
	if !containsString(plan.StopRules, "stop-when-required-evidence-or-authority-is-unresolved") {
		t.Fatal("the plan dropped the stop rule this entry is meant to trigger")
	}
}

// A healthy model must not gain the entry: the plan for the shipped reference
// workspace is part of the evidence other rounds compare against.
func TestBuilderReviewPlanKeepsHealthyModelQuiet(t *testing.T) {
	for _, summary := range []*ValidationSummary{nil, {ErrorCount: 0}} {
		plan := BuildBuilderReviewPlan(Context{
			Subject:    subject.Subject{Kind: "semantic-data", ID: "sales.order"},
			Validation: summary,
		})
		for _, word := range plan.Unresolved {
			if word == "model-validation-has-errors" {
				t.Fatalf("a model with %v validation summary was reported broken: %v", summary, plan.Unresolved)
			}
		}
	}
}

// The pin has to move when the validation state changes, because that is what a
// caller relies on when it passes -expected-review-plan-fingerprint.
func TestBuilderReviewPlanFingerprintMovesWithValidation(t *testing.T) {
	base := Context{Subject: subject.Subject{Kind: "semantic-data", ID: "sales.order"}}
	healthy := BuildBuilderReviewPlan(base)
	base.Validation = &ValidationSummary{ErrorCount: 2, Codes: []string{"UNKNOWN_PERSISTENCE_ATTRIBUTE"}}
	broken := BuildBuilderReviewPlan(base)
	if healthy.Fingerprint == "" || broken.Fingerprint == "" {
		t.Fatal("the plan did not carry a fingerprint")
	}
	if healthy.Fingerprint == broken.Fingerprint {
		t.Fatalf("validation errors did not move the plan fingerprint: %s", healthy.Fingerprint)
	}
	if !strings.Contains(broken.Fingerprint, "sha256:") {
		t.Fatalf("the fingerprint is not a digest: %s", broken.Fingerprint)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
