package validation

import (
	"strings"
	"testing"

	"tei/internal/semantic"
)

// Two rules with different IDs can state the same thing. Before this check the
// validator accepted them: measured on main, a Workspace declaring
// `quantity is positive` twice (under two IDs) validated `ok`, so a reader
// could not tell which of the two a later edit was meant to change, and one of
// them added nothing to what was checked.
//
// The expectations below are written from what "the same thing" means: the same
// kind over the same attribute, comparing the same second attribute, over the
// same relation and group. A difference in any of those is a different rule.

// TestRedundantValidationSignatureIgnoresTheID fixes that the ID is not part of
// the meaning.
func TestRedundantValidationSignatureIgnoresTheID(t *testing.T) {
	world := validSemanticBusinessValidationWorld()
	first := world.Semantics[1].Validations[0]
	second := first
	second.ID = "sales.order_line.quantity_positive_again"
	second.Symbol = "quantity_positive_again"
	world.Semantics[1].Validations = append(world.Semantics[1].Validations, second)

	d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "REDUNDANT_SEMANTIC_VALIDATION")
	if d == nil {
		t.Fatalf("two rules with the same kind and attribute were accepted: %#v",
			validateSemanticBusinessValidations(world))
	}
	// It is a warning, not an error: a redundant rule is still a valid
	// declaration, and refusing it would stop a Workspace that is merely
	// repetitive from being read at all.
	if d.Severity != Warning {
		t.Fatalf("severity=%v, want a warning; a redundant rule is still valid meaning", d.Severity)
	}
	// The second rule is the one reported, and the message names the first.
	assertSemanticValidationSubject(t, d, second.ID)
	if !strings.Contains(d.Message, string(first.ID)) {
		t.Fatalf("the message does not name the rule it duplicates: %q", d.Message)
	}
	if !strings.Contains(d.Message, "positive") || !strings.Contains(d.Message, "sales.order_line.quantity") {
		t.Fatalf("the message does not name what is duplicated: %q", d.Message)
	}
}

// TestRulesThatBindTheSameOperatorDifferentlyAreNotRedundant fixes the case
// that the first version of this check got wrong.
//
// Two rules may name the same operator over the same attribute and still check
// different things, because one may bind an input to an absent mapping and the
// other may not. The reference Workspace carries exactly that pair — a `within`
// rule whose `high` input reads an absent value as zero, and a `strict` one
// whose `high` input does not — and calling the second one redundant was
// wrong. The first version of this check compared the operator ID alone and
// reported both of them; the repository's own tests caught it.
func TestRulesThatBindTheSameOperatorDifferentlyAreNotRedundant(t *testing.T) {
	world := validSemanticBusinessValidationWorld()
	base := semantic.Validation{
		ID:        "sales.order_line.quantity_within_limit",
		Symbol:    "quantity_within_limit",
		Kind:      semantic.ValidationOperator,
		Attribute: "sales.order_line.quantity",
		Operator:  "sales.within",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "high", Value: "sales.order_line.max_quantity", AbsentAs: "zero"},
			{Name: "low", Value: "0"},
		},
	}
	strict := base
	strict.ID = "sales.order_line.quantity_within_limit_strict"
	strict.Symbol = "quantity_within_limit_strict"
	strict.Inputs = []semantic.ValidationInputAssignment{
		{Name: "high", Value: "sales.order_line.max_quantity"},
		{Name: "low", Value: "0"},
	}
	world.Semantics[1].Validations = []semantic.Validation{base, strict}
	if d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "REDUNDANT_SEMANTIC_VALIDATION"); d != nil {
		t.Fatalf("rules that bind the same operator differently were called redundant: %+v", d)
	}

	// The order the author wrote the bindings in does not make the rules
	// different.
	reordered := base
	reordered.ID = "sales.order_line.quantity_within_limit_reordered"
	reordered.Symbol = "quantity_within_limit_reordered"
	reordered.Inputs = []semantic.ValidationInputAssignment{
		{Name: "low", Value: "0"},
		{Name: "high", Value: "sales.order_line.max_quantity", AbsentAs: "zero"},
	}
	world.Semantics[1].Validations = []semantic.Validation{base, reordered}
	if d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "REDUNDANT_SEMANTIC_VALIDATION"); d == nil {
		t.Fatalf("two rules with the same bindings were accepted: %#v", validateSemanticBusinessValidations(world))
	}
}

// TestRulesThatDifferInMeaningAreNotRedundant fixes the other direction: a
// difference in the attribute, the compared attribute, the relation or the
// operator makes the rules different checks, and neither is redundant.
func TestRulesThatDifferInMeaningAreNotRedundant(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*semantic.Validation)
	}{
		{name: "a different attribute", mutate: func(r *semantic.Validation) {
			r.Attribute = "sales.order_line.item_code"
		}},
		{name: "a different compared attribute", mutate: func(r *semantic.Validation) {
			r.Compared = "sales.order_line.line_number"
		}},
		{name: "a different relation", mutate: func(r *semantic.Validation) {
			r.Relation = "sales.order.other_lines"
		}},
		{name: "a different operator", mutate: func(r *semantic.Validation) {
			r.Operator = "sales.other_operator"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := validSemanticBusinessValidationWorld()
			// Start from a rule shape the kind's checks accept, then vary one
			// field so the pair differs only there.
			base := semantic.Validation{
				ID:        "sales.order_line.quantity_positive",
				Symbol:    "quantity_positive",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.order_line.quantity",
			}
			other := base
			other.ID = "sales.order_line.quantity_variant"
			other.Symbol = "quantity_variant"
			tc.mutate(&other)
			world.Semantics[1].Validations = []semantic.Validation{base, other}
			if d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "REDUNDANT_SEMANTIC_VALIDATION"); d != nil {
				t.Fatalf("rules differing by %s were called redundant: %+v", tc.name, d)
			}
		})
	}
}

// TestOneRuleIsNotRedundant keeps the check from firing on a World with a
// single rule.
func TestOneRuleIsNotRedundant(t *testing.T) {
	world := validSemanticBusinessValidationWorld()
	if d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "REDUNDANT_SEMANTIC_VALIDATION"); d != nil {
		t.Fatalf("a World with one rule of each kind reported a redundancy: %+v", d)
	}
}

// TestMalformedRulesAreStillReported keeps the redundancy check from standing
// in front of the shape checks: a rule missing its attribute must still get the
// attribute diagnostic, not fall through to "no signature".
func TestMalformedRulesAreStillReported(t *testing.T) {
	world := validSemanticBusinessValidationWorld()
	world.Semantics[1].Validations[0].Attribute = ""
	if d := semanticValidationDiagnosticByCode(validateSemanticBusinessValidations(world), "SEMANTIC_VALIDATION_ATTRIBUTE_REQUIRED"); d == nil {
		t.Fatalf("a rule with no attribute was not reported: %#v", validateSemanticBusinessValidations(world))
	}
}
