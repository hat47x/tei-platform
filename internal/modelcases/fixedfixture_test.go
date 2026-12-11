package modelcases_test

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/modelcases"
	"tei/internal/workspace"
)

// The fixture below was written by hand beside the rows it judges: the
// expectations are read from the fixture file, not from the generator or the
// evaluator. This test's first half only asks whether the generated candidates
// still answer what the fixture says; the second half mutates the fixture to
// prove the comparison can fail.
const fixedCandidatePath = "../../testdata/model-test-cases/fixed-candidates/order-entry-order-line.json"

func loadFixedCandidates(t *testing.T) modelcases.FixedCandidateFixture {
	t.Helper()
	fixture, err := modelcases.LoadFixedCandidateFixture(fixedCandidatePath)
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

func referenceReport(t *testing.T) modelcases.Report {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// TestFixedCandidateFixtureMatchesTheReferenceCandidates pins the #4134 P0-B
// shape for the model-derived candidates: a finite hand-written fixture that
// names the cases, their classes, their answers, some cells and the one-factor
// violations. The counts are checked so an empty comparison cannot pass.
func TestFixedCandidateFixtureMatchesTheReferenceCandidates(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	comparison, findings := modelcases.CompareFixedCandidates(report, fixture)

	if len(comparison.Mismatches) != 0 {
		t.Fatalf("the fixed fixture and the generated candidates disagree: %+v", comparison.Mismatches)
	}
	if len(findings) != 0 {
		t.Fatalf("the comparison reported findings: %+v", findings)
	}
	// The fixture must exercise all three parts; otherwise "no mismatch" would
	// only say the fixture is small.
	if comparison.CasesExpected != 13 || comparison.SingleCasesFound != 7 || comparison.RelationCasesFound != 6 {
		t.Fatalf("compared cases = %+v; want 7 single and 6 relation candidates", comparison)
	}
	if comparison.ExpectationsChecked != 20 {
		t.Fatalf("checked %d expectations; want 20", comparison.ExpectationsChecked)
	}
	if comparison.CellChecks == 0 {
		t.Fatalf("the fixture checks no cell; the rows would not be judged")
	}
	if comparison.ViolationsChecked == 0 {
		t.Fatalf("the fixture names no violation; the negative side would be empty")
	}
	if comparison.Agrees == 0 {
		t.Fatalf("the comparison agrees on nothing")
	}
}

// TestFixedCandidateComparisonDetectsAChangedAnswer is the answer-mutation
// control: one hand-written answer is flipped and the same comparison that
// passes above must refuse it.
func TestFixedCandidateComparisonDetectsAChangedAnswer(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	const rule = "sales.order_line.line_number_positive"
	original := fixture.SingleRecordCases[0].Expect[rule]
	if original == modelcases.ExpectNotSatisfied {
		t.Fatalf("the fixture already states %q for %s; the mutation would not change anything", original, rule)
	}
	fixture.SingleRecordCases[0].Expect[rule] = modelcases.ExpectNotSatisfied
	comparison, findings := modelcases.CompareFixedCandidates(report, fixture)
	if !hasFixedMismatch(comparison, "expectation-answer") {
		t.Fatalf("a changed answer was not detected: %+v", comparison.Mismatches)
	}
	if len(findings) == 0 || findings[0].Code != modelcases.FindingFixedCandidateMismatch {
		t.Fatalf("a changed answer produced no mismatch finding: %+v", findings)
	}
}

// TestFixedCandidateComparisonDetectsAMissingCase is the case-omission control:
// a case the fixture does not name must be reported as extra, and the dropped
// fixture case must be reported as missing. Both directions are required: one
// direction alone would let a fixture shrink silently.
func TestFixedCandidateComparisonDetectsAMissingCase(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	dropped := fixture.RelationCases[0].CaseID
	fixture.RelationCases = fixture.RelationCases[1:]
	comparison, _ := modelcases.CompareFixedCandidates(report, fixture)
	if !hasFixedMismatchCase(comparison, dropped, "case-extra") {
		t.Fatalf("the generated case the fixture no longer names was not reported as extra: %+v", comparison.Mismatches)
	}

	// The other direction: a fixture case the generator no longer states.
	fixture = loadFixedCandidates(t)
	fixture.RelationCases = append(fixture.RelationCases, modelcases.FixedRelationCase{
		CaseID:     "order_line.removed",
		RelationID: "sales.order.lines",
		Subject:    "sales.order.lines.line_number_unique",
		Class:      modelcases.ExpectSatisfied,
		Coverage:   "complete",
	})
	comparison, _ = modelcases.CompareFixedCandidates(report, fixture)
	if !hasFixedMismatchCase(comparison, "order_line.removed", "case-missing") {
		t.Fatalf("a fixture case the generator does not state was not reported as missing: %+v", comparison.Mismatches)
	}
}

// TestFixedCandidateComparisonDetectsAChangedCell is the row-mutation control:
// a fixed row cell is changed and the comparison must refuse the generated row.
func TestFixedCandidateComparisonDetectsAChangedCell(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	fixture.RelationCases[0].Rows[0].Cells[0].Value = "999"
	comparison, _ := modelcases.CompareFixedCandidates(report, fixture)
	if !hasFixedMismatch(comparison, "cell-value") {
		t.Fatalf("a changed row cell was not detected: %+v", comparison.Mismatches)
	}
}

// TestFixedCandidateComparisonDetectsAChangedCoverage is the coverage
// mutation control: the relation cases are answered partly and fully, so a
// fixture that states the wrong coverage must be refused.
func TestFixedCandidateComparisonDetectsAChangedCoverage(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	fixture.RelationCases[0].Coverage = "partial"
	comparison, _ := modelcases.CompareFixedCandidates(report, fixture)
	if !hasFixedMismatch(comparison, "coverage") {
		t.Fatalf("a changed coverage was not detected: %+v", comparison.Mismatches)
	}
}

// TestFixedCandidateComparisonDetectsATwoFactorViolation is the one-factor
// control: a violation that names a rule the case still satisfies would not
// attribute a mutant to one declaration.
func TestFixedCandidateComparisonDetectsATwoFactorViolation(t *testing.T) {
	report := referenceReport(t)
	fixture := loadFixedCandidates(t)
	fixture.Violations[0].Violates = "sales.order_line.line_number_positive"
	fixture.Violations[0].CaseID = "order_line.normal"
	comparison, _ := modelcases.CompareFixedCandidates(report, fixture)
	if len(comparison.Mismatches) == 0 {
		t.Fatalf("a violation that is not one-factor was accepted")
	}
}

// TestFixedCandidateComparisonRefusesAnEmptyFixture is the empty control: a
// fixture with nothing to compare must be refused instead of agreeing.
func TestFixedCandidateComparisonRefusesAnEmptyFixture(t *testing.T) {
	report := referenceReport(t)
	fixture := modelcases.FixedCandidateFixture{
		SchemaVersion:  modelcases.FixedCandidateFixtureSchemaVersion,
		Workspace:      "reference/workspace",
		GeneratedData:  "sales.order_line",
		AttributeOrder: []string{"sales.order_line.line_number"},
	}
	_, findings := modelcases.CompareFixedCandidates(report, fixture)
	found := false
	for _, finding := range findings {
		if finding.Code == modelcases.FindingFixedCandidateFixtureEmpty {
			found = true
		}
	}
	if !found {
		t.Fatalf("an empty fixture was not refused: %+v", findings)
	}
}

// TestLoadFixedCandidateFixtureRefusesWhatItCannotCompare checks the loader's
// boundaries rather than only the happy path.
func TestLoadFixedCandidateFixtureRefusesWhatItCannotCompare(t *testing.T) {
	dir := t.TempDir()
	if _, err := modelcases.LoadFixedCandidateFixture(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("a missing fixture was accepted")
	}
	badSchema := filepath.Join(dir, "bad-schema.json")
	if err := os.WriteFile(badSchema, []byte(`{"schemaVersion":"other/v0","workspace":"w","generatedData":"d","attributeOrder":["a"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := modelcases.LoadFixedCandidateFixture(badSchema); err == nil {
		t.Fatal("an unknown schema was accepted")
	}
	noOrder := filepath.Join(dir, "no-order.json")
	if err := os.WriteFile(noOrder, []byte(`{"schemaVersion":"tei.modelcases.fixed-candidate-fixture/v0","workspace":"w","generatedData":"d"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := modelcases.LoadFixedCandidateFixture(noOrder); err == nil {
		t.Fatal("a fixture without an attribute order was accepted")
	}
}

func hasFixedMismatch(comparison modelcases.FixedCandidateComparison, kind string) bool {
	for _, mismatch := range comparison.Mismatches {
		if mismatch.Kind == kind {
			return true
		}
	}
	return false
}

func hasFixedMismatchCase(comparison modelcases.FixedCandidateComparison, caseID, kind string) bool {
	for _, mismatch := range comparison.Mismatches {
		if mismatch.CaseID == caseID && mismatch.Kind == kind {
			return true
		}
	}
	return false
}
