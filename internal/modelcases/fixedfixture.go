package modelcases

import (
	"encoding/json"
	"fmt"
	"os"
)

// FixedCandidateFixtureSchemaVersion is the schema of a hand-written fixed
// candidate fixture: a finite set of rows plus the answers a reader decided by
// hand, compared with the generated candidates. It is the #4134 P0-B shape
// applied to model-derived cases: the expectations are written beside the
// fixture, not taken from the generator or the evaluator.
const FixedCandidateFixtureSchemaVersion = "tei.modelcases.fixed-candidate-fixture/v0"

// FindingFixedCandidateMismatch: a generated candidate disagrees with the
// hand-written fixed fixture (a missing or extra case, another class, another
// expected answer, another cell, another coverage, or a violation that is not
// one-factor). Which side is wrong is a person's decision.
const FindingFixedCandidateMismatch = "FIXED_CANDIDATE_MISMATCH"

// FindingFixedCandidateFixtureEmpty: the fixture asks for nothing, so the
// comparison would be vacuously true. An empty fixture is refused rather than
// counted as agreement.
const FindingFixedCandidateFixtureEmpty = "FIXED_CANDIDATE_FIXTURE_EMPTY"

// FixedCellCheck is one hand-written expectation about a cell of a candidate.
// State is present, null, or not-generated; Value is compared only when the
// state is present.
type FixedCellCheck struct {
	Attribute string `json:"attribute"`
	State     string `json:"state"`
	Value     string `json:"value,omitempty"`
}

// FixedSingleCase is one hand-written expectation about one single-record
// candidate. Expect maps a rule to the answer the fixture states for it.
type FixedSingleCase struct {
	CaseID string            `json:"caseId"`
	Class  string            `json:"class"`
	Expect map[string]string `json:"expect"`
	Cells  []FixedCellCheck  `json:"cells,omitempty"`
}

// FixedRow is one hand-written expectation about one generated row.
type FixedRow struct {
	Cells []FixedCellCheck `json:"cells"`
}

// FixedRelationCase is one hand-written expectation about one relation case.
type FixedRelationCase struct {
	CaseID     string            `json:"caseId"`
	RelationID string            `json:"relationId"`
	Subject    string            `json:"subject"`
	Class      string            `json:"class"`
	Coverage   string            `json:"coverage"`
	Expect     map[string]string `json:"expect"`
	Rows       []FixedRow        `json:"rows"`
}

// FixedViolation names a candidate that the fixture states breaks exactly one
// derived declaration. One-factor violations are what let a mutant be attributed
// to one rule.
type FixedViolation struct {
	CaseID   string `json:"caseId"`
	Violates string `json:"violates"`
	About    string `json:"about"`
}

// FixedCandidateFixture is a hand-written finite fixture beside the expected
// answers, in the P0-B shape.
type FixedCandidateFixture struct {
	SchemaVersion     string              `json:"schemaVersion"`
	About             string              `json:"about"`
	Workspace         string              `json:"workspace"`
	GeneratedData     string              `json:"generatedData"`
	AttributeOrder    []string            `json:"attributeOrder"`
	SingleRecordCases []FixedSingleCase   `json:"singleRecordCases"`
	RelationCases     []FixedRelationCase `json:"relationCases"`
	Violations        []FixedViolation    `json:"violations"`
}

// FixedCandidateMismatch is one disagreement between the generated candidates
// and the fixed fixture.
type FixedCandidateMismatch struct {
	CaseID string `json:"caseId"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// FixedCandidateComparison is the answer of the fixed-fixture comparison.
type FixedCandidateComparison struct {
	SchemaVersion       string                   `json:"schemaVersion"`
	CasesExpected       int                      `json:"casesExpected"`
	SingleCasesFound    int                      `json:"singleCasesFound"`
	RelationCasesFound  int                      `json:"relationCasesFound"`
	ExpectationsChecked int                      `json:"expectationsChecked"`
	CellChecks          int                      `json:"cellChecks"`
	ViolationsChecked   int                      `json:"violationsChecked"`
	Agrees              int                      `json:"agrees"`
	Mismatches          []FixedCandidateMismatch `json:"mismatches"`
	// Findings is set by the comparison and the CLI turns it into the report.
	Findings []Finding `json:"-"`
}

// LoadFixedCandidateFixture reads and admits one fixed candidate fixture.
func LoadFixedCandidateFixture(path string) (FixedCandidateFixture, error) {
	var fixture FixedCandidateFixture
	raw, err := os.ReadFile(path)
	if err != nil {
		return fixture, fmt.Errorf("read fixed candidate fixture: %w", err)
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return fixture, fmt.Errorf("decode fixed candidate fixture: %w", err)
	}
	if fixture.SchemaVersion != FixedCandidateFixtureSchemaVersion {
		return fixture, fmt.Errorf("fixed candidate fixture schema is %q, want %q", fixture.SchemaVersion, FixedCandidateFixtureSchemaVersion)
	}
	if fixture.Workspace == "" || fixture.GeneratedData == "" || len(fixture.AttributeOrder) == 0 {
		return fixture, fmt.Errorf("fixed candidate fixture must name workspace, generatedData and attributeOrder")
	}
	return fixture, nil
}

// CompareFixedCandidates compares the generated candidates with a hand-written
// fixed fixture in both directions. A missing case, an extra case, another
// class, another answer, another cell, another coverage, an unnamed expectation
// and a violation that is not one-factor are all mismatches.
//
// An empty fixture is refused: a comparison with nothing to compare would be
// vacuously true and would not be evidence.
func CompareFixedCandidates(report Report, fixture FixedCandidateFixture) (FixedCandidateComparison, []Finding) {
	comparison := FixedCandidateComparison{
		SchemaVersion: fixture.SchemaVersion,
		Mismatches:    []FixedCandidateMismatch{},
	}
	var findings []Finding
	mismatch := func(caseID, kind, detail string) {
		comparison.Mismatches = append(comparison.Mismatches, FixedCandidateMismatch{CaseID: caseID, Kind: kind, Detail: detail})
		findings = append(findings, Finding{
			Code:     FindingFixedCandidateMismatch,
			Severity: SeverityError,
			Subject:  caseID,
			Message:  fmt.Sprintf("fixed candidate fixture disagrees on %s: %s (%s)", caseID, kind, detail),
		})
	}

	if len(fixture.SingleRecordCases) == 0 && len(fixture.RelationCases) == 0 {
		findings = append(findings, Finding{
			Code:     FindingFixedCandidateFixtureEmpty,
			Severity: SeverityError,
			Subject:  fixture.GeneratedData,
			Message:  "the fixed candidate fixture states no case; an empty fixture proves nothing",
		})
	}

	// The single-record candidates of the named Data element, keyed by case id.
	single := map[string]Case{}
	var singleOrder []string
	for _, dataset := range report.Datasets {
		if dataset.DataID != fixture.GeneratedData {
			continue
		}
		comparison.SingleCasesFound += len(dataset.Cases)
		for _, c := range dataset.Cases {
			single[c.CaseID] = c
			singleOrder = append(singleOrder, c.CaseID)
		}
	}
	comparison.CasesExpected += len(fixture.SingleRecordCases)
	for _, expectedCase := range fixture.SingleRecordCases {
		generated, found := single[expectedCase.CaseID]
		if !found {
			mismatch(expectedCase.CaseID, "case-missing", "the generated candidates do not state this case")
			continue
		}
		delete(single, expectedCase.CaseID)
		if generated.Class != expectedCase.Class {
			mismatch(expectedCase.CaseID, "class", fmt.Sprintf("generated class %q, fixture says %q", generated.Class, expectedCase.Class))
		}
		compareExpectations(&comparison, expectedCase.CaseID, expectedCase.Expect, generated.Expectations, mismatch)
		compareCells(&comparison, expectedCase.CaseID, expectedCase.Cells, generated.Cells, fixture.AttributeOrder, mismatch)
	}

	// The relation candidates keyed by case id.
	relation := map[string]RelationCase{}
	var relationAttributes []string
	for _, dataset := range report.RelationDatasets {
		anySingle := false
		for _, expectedCase := range fixture.RelationCases {
			if dataset.RelationID == expectedCase.RelationID && dataset.Subject == expectedCase.Subject {
				anySingle = true
			}
		}
		if !anySingle {
			continue
		}
		relationAttributes = dataset.Attributes
		comparison.RelationCasesFound += len(dataset.Cases)
		for _, c := range dataset.Cases {
			relation[c.CaseID] = c
		}
	}
	comparison.CasesExpected += len(fixture.RelationCases)
	for _, expectedCase := range fixture.RelationCases {
		generated, found := relation[expectedCase.CaseID]
		if !found {
			mismatch(expectedCase.CaseID, "case-missing", "the generated candidates do not state this relation case")
			continue
		}
		delete(relation, expectedCase.CaseID)
		if generated.Class != expectedCase.Class {
			mismatch(expectedCase.CaseID, "class", fmt.Sprintf("generated class %q, fixture says %q", generated.Class, expectedCase.Class))
		}
		if generated.Coverage != expectedCase.Coverage {
			mismatch(expectedCase.CaseID, "coverage", fmt.Sprintf("generated coverage %q, fixture says %q", generated.Coverage, expectedCase.Coverage))
		}
		compareExpectations(&comparison, expectedCase.CaseID, expectedCase.Expect, generated.Expectations, mismatch)
		if len(generated.Rows) != len(expectedCase.Rows) {
			mismatch(expectedCase.CaseID, "row-count", fmt.Sprintf("generated %d rows, fixture says %d", len(generated.Rows), len(expectedCase.Rows)))
			continue
		}
		for rowIndex, expectedRow := range expectedCase.Rows {
			compareCells(&comparison, expectedCase.CaseID, expectedRow.Cells, generated.Rows[rowIndex].Cells, relationAttributes, mismatch)
		}
	}

	// Extra generated cases: an expectation that names no candidate would let a
	// missing fixture entry look like agreement in the other direction.
	for _, caseID := range singleOrder {
		if _, still := single[caseID]; still {
			mismatch(caseID, "case-extra", "the generated candidates state a case the fixture does not name")
		}
	}
	for caseID := range relation {
		mismatch(caseID, "case-extra", "the generated candidates state a relation case the fixture does not name")
	}

	// One-factor violations: the named rule is the only refused answer of the
	// case.
	comparison.ViolationsChecked = len(fixture.Violations)
	for _, violation := range fixture.Violations {
		candidates, found := fixtureCaseExpectations(fixture, violation.CaseID)
		if !found {
			mismatch(violation.CaseID, "violation-case-missing", "the fixture names no case for the violation")
			continue
		}
		refused := 0
		for ruleID, expected := range candidates {
			if expected != ExpectNotSatisfied {
				continue
			}
			refused++
			if ruleID != violation.Violates {
				mismatch(violation.CaseID, "violation-not-one-factor",
					fmt.Sprintf("rule %s is refused too; the case breaks more than one declaration", ruleID))
			}
		}
		if refused != 1 {
			mismatch(violation.CaseID, "violation-not-one-factor",
				fmt.Sprintf("%d expectations are refused; a one-factor violation has exactly one", refused))
		}
		if candidates[violation.Violates] != ExpectNotSatisfied {
			mismatch(violation.CaseID, "violation-names-wrong-rule",
				fmt.Sprintf("the named rule %s is not the refused answer of this case", violation.Violates))
		}
		if violation.Violates == "" || violation.About == "" {
			mismatch(violation.CaseID, "violation-unexplained", "the violation names no rule or no reason")
		}
	}

	// Only the cells the fixture asks about are checked; the comparison counts
	// them so a fixture that checks nothing cannot look like agreement.
	if comparison.CellChecks == 0 {
		findings = append(findings, Finding{
			Code:     FindingFixedCandidateFixtureEmpty,
			Severity: SeverityError,
			Subject:  fixture.GeneratedData,
			Message:  "the fixed candidate fixture checks no cell and no expectation; the comparison would be vacuous",
		})
	}
	comparison.Agrees = comparison.CasesExpected + comparison.ExpectationsChecked + comparison.CellChecks - len(comparison.Mismatches)
	if comparison.Agrees < 0 {
		comparison.Agrees = 0
	}
	comparison.Findings = findings
	return comparison, findings
}

// fixtureCaseExpectations returns the fixture's expectations for one case.
func fixtureCaseExpectations(fixture FixedCandidateFixture, caseID string) (map[string]string, bool) {
	for _, single := range fixture.SingleRecordCases {
		if single.CaseID == caseID {
			return single.Expect, true
		}
	}
	for _, relation := range fixture.RelationCases {
		if relation.CaseID == caseID {
			return relation.Expect, true
		}
	}
	return nil, false
}

// compareExpectations compares one case's answers in both directions.
func compareExpectations(comparison *FixedCandidateComparison, caseID string, want map[string]string, got []Expectation, mismatch func(string, string, string)) {
	gotByRule := map[string]string{}
	for _, expectation := range got {
		gotByRule[expectation.RuleID] = expectation.Expected
	}
	named := map[string]bool{}
	for ruleID, expected := range want {
		comparison.ExpectationsChecked++
		named[ruleID] = true
		gotAnswer, found := gotByRule[ruleID]
		switch {
		case !found:
			mismatch(caseID, "expectation-missing", fmt.Sprintf("the fixture states %s=%q, but the generated case states no answer for it", ruleID, expected))
		case gotAnswer != expected:
			mismatch(caseID, "expectation-answer", fmt.Sprintf("rule %s answers %q, fixture says %q", ruleID, gotAnswer, expected))
		}
	}
	for ruleID := range gotByRule {
		if !named[ruleID] {
			mismatch(caseID, "expectation-extra", fmt.Sprintf("the generated case answers rule %s, which the fixture does not name", ruleID))
		}
	}
}

// compareCells compares the fixture's cell expectations with generated cells.
// attributeOrder maps an attribute to the position the generated cells follow.
func compareCells(comparison *FixedCandidateComparison, caseID string, want []FixedCellCheck, got []Cell, attributeOrder []string, mismatch func(string, string, string)) {
	position := map[string]int{}
	for index, attribute := range attributeOrder {
		position[attribute] = index
	}
	for _, check := range want {
		comparison.CellChecks++
		index, known := position[check.Attribute]
		if !known {
			mismatch(caseID, "cell-attribute", fmt.Sprintf("attribute %s is not in the fixture's attributeOrder", check.Attribute))
			continue
		}
		if index >= len(got) {
			mismatch(caseID, "cell-missing", fmt.Sprintf("attribute %s has no generated cell", check.Attribute))
			continue
		}
		cell := got[index]
		if cell.State != check.State {
			mismatch(caseID, "cell-state", fmt.Sprintf("attribute %s state %q, fixture says %q", check.Attribute, cell.State, check.State))
			continue
		}
		if check.State == "present" && cell.Value != check.Value {
			mismatch(caseID, "cell-value", fmt.Sprintf("attribute %s value %q, fixture says %q", check.Attribute, cell.Value, check.Value))
		}
	}
}

// CompareFixedFixtureToEvaluatorAnswers compares the fixture's hand-written
// expectations with the answers the evaluator gave during this report's
// verification (Check.Got) — not with the generator's derived expectations.
//
// The distinction is what makes this the mutant-detection half of the fixture:
// the generator derives its expectations from the declarations, so a wrong
// implementation leaves the generated candidates untouched and only the
// evaluator's answers move. A fixture expectation the evaluator was not asked
// about is reported as "evaluator-not-asked" instead of silently counting as
// agreement.
func CompareFixedFixtureToEvaluatorAnswers(report Report, fixture FixedCandidateFixture) []FixedCandidateMismatch {
	got := map[string]map[string]string{}
	for _, check := range report.Verification.Checks {
		rules, known := got[check.CaseID]
		if !known {
			rules = map[string]string{}
			got[check.CaseID] = rules
		}
		rules[check.RuleID] = check.Got
	}
	var out []FixedCandidateMismatch
	answer := func(caseID, ruleID, expected string) {
		rules, asked := got[caseID]
		answerGot, answered := "", false
		if asked {
			answerGot, answered = rules[ruleID]
		}
		switch {
		case !asked || !answered:
			out = append(out, FixedCandidateMismatch{
				CaseID: caseID,
				Kind:   "evaluator-not-asked",
				Detail: fmt.Sprintf("rule %s: the fixture expects %q, but the verification holds no answer for this case", ruleID, expected),
			})
		case answerGot != expected:
			out = append(out, FixedCandidateMismatch{
				CaseID: caseID,
				Kind:   "evaluator-answer",
				Detail: fmt.Sprintf("rule %s: the fixture expects %q, the evaluator answered %q", ruleID, expected, answerGot),
			})
		}
	}
	for _, c := range fixture.SingleRecordCases {
		for ruleID, expected := range c.Expect {
			answer(c.CaseID, ruleID, expected)
		}
	}
	for _, c := range fixture.RelationCases {
		for ruleID, expected := range c.Expect {
			answer(c.CaseID, ruleID, expected)
		}
	}
	return out
}
