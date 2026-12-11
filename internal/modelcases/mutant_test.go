package modelcases

import (
	"path/filepath"
	"sort"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// The fixed fixture at testdata/model-test-cases/fixed-candidates is the
// independent Expected: its expectations were written beside the rows, not
// copied from the generator or the evaluator. That is what makes it a mutant
// detector. This file injects deliberately wrong evaluators through
// decideForVerification and records, per mutant:
//
//   - the normal implementation PASSes first (the same fixture, the same
//     Expected, no mismatch),
//   - which case and rule detected the mutant, with the fixture Expected and
//     the wrong answer,
//   - which fixture expectations did not observe the mutant (survived),
//   - what is not runnable in this harness (not-run).
//
// The comparator's own Expected-flip tests (fixedfixture_test.go in
// package modelcases_test) prove the comparator refuses a wrong fixture; they
// are comparator negatives, not mutant kills, and are not counted here.
//
// The fixed fixture and its Expected are never written by this file.

const mutantFixturePath = "../../testdata/model-test-cases/fixed-candidates/order-entry-order-line.json"

// mutantDecision is one deliberately wrong evaluator.
type mutantDecision struct {
	id          string
	description string
	// expectedDetections names the fixture case IDs that must detect the
	// mutant. Expectations outside this set surviving the mutant are recorded,
	// not failed: a mutant the fixture does not observe is a fact about the
	// fixture's reach, not about this test.
	expectedDetections map[string]string
	wrap               func(rule semantic.Validation, source validationeval.StatefulSource, operators validationeval.Operators) (validationeval.Decision, error)
}

// fixedFixtureExpectationCount is the number of expectations the fixture
// states. The harness checks the survived count against it so a wrapper that
// accidentally answers nothing cannot look like full survival.
const fixedFixtureExpectationCount = 20

func loadMutantFixture(t *testing.T) FixedCandidateFixture {
	t.Helper()
	fixture, err := LoadFixedCandidateFixture(mutantFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

// mutantPositiveAcceptsZero is the boundary error the contract refuses: the
// positive rule answering satisfied for zero and for a value the record does
// not hold (a NULL three-valued error on top of the boundary error).
func mutantPositiveAcceptsZero(rule semantic.Validation, source validationeval.StatefulSource, operators validationeval.Operators) (validationeval.Decision, error) {
	if rule.Kind != semantic.ValidationPositive {
		return validationeval.Decide(rule, source, operators)
	}
	reading, err := source.ReadNumber(rule.Attribute)
	if err != nil {
		return validationeval.Decision{}, err
	}
	if reading.State != validationeval.ValuePresent {
		// Wrong on purpose: absence is read as the rule holding.
		return validationeval.Decision{Result: validationeval.ResultSatisfied}, nil
	}
	if reading.Value.Sign() >= 0 {
		// Wrong on purpose: zero is accepted.
		return validationeval.Decision{Result: validationeval.ResultSatisfied}, nil
	}
	return validationeval.Decision{Result: validationeval.ResultNotSatisfied}, nil
}

// mutantUniqueAlwaysSatisfied is the duplicate-overlooked error: the
// relation-unique rule answering satisfied for every row set.
func mutantUniqueAlwaysSatisfied(rule semantic.Validation, source validationeval.StatefulSource, operators validationeval.Operators) (validationeval.Decision, error) {
	if rule.Kind != semantic.ValidationRelationUnique {
		return validationeval.Decide(rule, source, operators)
	}
	return validationeval.Decision{Result: validationeval.ResultSatisfied}, nil
}

// mutantUniqueAlwaysRefuses is the over-refusal error: the relation-unique
// rule answering not-satisfied for every row set, including the empty one.
func mutantUniqueAlwaysRefuses(rule semantic.Validation, source validationeval.StatefulSource, operators validationeval.Operators) (validationeval.Decision, error) {
	if rule.Kind != semantic.ValidationRelationUnique {
		return validationeval.Decide(rule, source, operators)
	}
	return validationeval.Decision{Result: validationeval.ResultNotSatisfied}, nil
}

func TestFixedFixtureDetectsInjectedEvaluatorMutants(t *testing.T) {
	fixture := loadMutantFixture(t)
	loaded, err := workspace.Load(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}

	// The normal implementation PASSes first: the same fixture, the same
	// Expected, no mismatch, and the verification agrees on all 20
	// expectations. This record is what makes the mutant runs below
	// attributable to the injected wrong evaluator.
	normal, err := Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if normal.Verification.Agrees != fixedFixtureExpectationCount || normal.Verification.Disagrees != 0 {
		t.Fatalf("normal implementation: agrees=%d disagrees=%d, want %d/0",
			normal.Verification.Agrees, normal.Verification.Disagrees, fixedFixtureExpectationCount)
	}
	if ms := CompareFixedFixtureToEvaluatorAnswers(normal, fixture); len(ms) != 0 {
		t.Fatalf("normal implementation disagreed with the fixed fixture: %+v", ms)
	}

	mutants := []mutantDecision{
		{
			id:          "MUT-POS-001",
			description: "positive answers satisfied for zero and for an absent value (boundary error + NULL three-valued error); applies to every positive rule",
			expectedDetections: map[string]string{
				"order_line.boundary.sales-order_line-line_number_positive-1":  "satisfied (fixture expects not-satisfied)",
				"order_line.undecided.sales-order_line-line_number_positive-3": "satisfied (fixture expects undecided)",
				"order_line.boundary.sales-order_line-quantity_positive-1":     "satisfied (fixture expects not-satisfied)",
				"order_line.undecided.sales-order_line-quantity_positive-3":    "satisfied (fixture expects undecided)",
			},
			wrap: mutantPositiveAcceptsZero,
		},
		{
			id:          "MUT-UNIQ-001",
			description: "relation-unique answers satisfied for every row set (duplicate overlooked, NULL and partial three-valued errors)",
			expectedDetections: map[string]string{
				"order_line.abnormal.sales-order-lines-line_number_unique-3":  "satisfied (fixture expects not-satisfied)",
				"order_line.abnormal.sales-order-lines-line_number_unique-6":  "satisfied (fixture expects not-satisfied)",
				"order_line.undecided.sales-order-lines-line_number_unique-4": "satisfied (fixture expects undecided)",
				"order_line.undecided.sales-order-lines-line_number_unique-5": "satisfied (fixture expects undecided)",
			},
			wrap: mutantUniqueAlwaysSatisfied,
		},
		{
			id:          "MUT-UNIQ-002",
			description: "relation-unique answers not-satisfied for every row set (over-refusal, empty relation included)",
			expectedDetections: map[string]string{
				"order_line.normal.sales-order-lines-line_number_unique-1":    "not-satisfied (fixture expects satisfied)",
				"order_line.boundary.sales-order-lines-line_number_unique-2":  "not-satisfied (fixture expects satisfied)",
				"order_line.undecided.sales-order-lines-line_number_unique-4": "not-satisfied (fixture expects undecided)",
				"order_line.undecided.sales-order-lines-line_number_unique-5": "not-satisfied (fixture expects undecided)",
			},
			wrap: mutantUniqueAlwaysRefuses,
		},
	}

	for _, mutant := range mutants {
		t.Run(mutant.id, func(t *testing.T) {
			original := decideForVerification
			decideForVerification = mutant.wrap
			defer func() { decideForVerification = original }()

			report, err := Generate(loaded)
			if err != nil {
				t.Fatal(err)
			}
			if report.Verification.Disagrees == 0 {
				t.Fatalf("%s: the verification recorded no disagreement, so the mutant was not observed at all", mutant.id)
			}
			mismatches := CompareFixedFixtureToEvaluatorAnswers(report, fixture)
			if len(mismatches) == 0 {
				t.Fatalf("%s: no fixture expectation detected the mutant", mutant.id)
			}
			detected := map[string]string{}
			for _, mismatch := range mismatches {
				if mismatch.Kind != "evaluator-answer" {
					t.Fatalf("%s: unexpected mismatch kind %q: %+v", mutant.id, mismatch.Kind, mismatch)
				}
				detected[mismatch.CaseID] = mismatch.Detail
			}
			// The detection set is asserted exactly: a wrapper that touches
			// more rules than recorded above would widen the mutant's reach,
			// and the record must match what was injected.
			if len(detected) != len(mutant.expectedDetections) {
				t.Fatalf("%s: detected %d fixture expectations (%v), want exactly %d",
					mutant.id, len(detected), detected, len(mutant.expectedDetections))
			}
			for caseID, want := range mutant.expectedDetections {
				got, found := detected[caseID]
				if !found {
					t.Fatalf("%s: case %s did not detect the mutant; detections=%v", mutant.id, caseID, detected)
				}
				if got == "" {
					t.Fatalf("%s: case %s detected the mutant without a recorded wrong answer; want %s", mutant.id, caseID, want)
				}
			}
			survived := fixedFixtureExpectationCount - len(mismatches)
			// Record the evidence the review asks for: mutant id, detected
			// case/rule, fixture Expected vs wrong answer, and the survived
			// count. The CI log of this test is the execution record.
			ids := make([]string, 0, len(detected))
			for caseID := range detected {
				ids = append(ids, caseID)
			}
			sort.Strings(ids)
			t.Logf("%s (%s): detected by %d fixture expectation(s): %v; survived %d/%d",
				mutant.id, mutant.description, len(detected), ids, survived, fixedFixtureExpectationCount)
			for _, mismatch := range mismatches {
				t.Logf("%s: %s", mutant.id, mismatch.Detail)
			}
		})
	}

	// Not-run in this harness, recorded rather than silently absent:
	//   - mutants of rules the fixture does not state expectations for (for
	//     example the shipped tei.text.at-most-length operator): no fixture
	//     expectation can observe them, so injecting them here proves nothing;
	//   - real-database execution mutants: this harness runs the synthetic
	//     evaluator path, not the Driver Scenario path;
	//   - generator-side derivation errors: those are the comparator flip
	//     tests in fixedfixture_test.go (comparator negatives), which compare
	//     the fixture with the generated expectations, not with the evaluator.
	t.Logf("not-run: operator-rule mutants without fixture coverage, real-database execution mutants, generator-side mutants (covered by comparator flip tests)")
}
