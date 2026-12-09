package modelcases_test

import (
	"sort"
	"testing"

	"tei/internal/ir"
	"tei/internal/modelcases"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// The expected answers below are written by hand from the contract each
// declaration states: within(low, high) accepts both bounds and refuses one
// unit outside them, positive refuses zero, not-after accepts the day equal to
// its cut-off, non-empty refuses the empty text, is-present refuses a record
// without the value, and is-true refuses false. They are not read back from the
// generator or from the evaluator.

func loadFixture(t *testing.T) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load("../../testdata/model-test-cases/workspace")
	if err != nil {
		t.Fatalf("load fixture workspace: %v", err)
	}
	return loaded
}

// ruleCases returns the cases of one Data element whose subject is the named
// rule, in emission order.
func ruleCases(t *testing.T, dataset modelcases.Dataset, rule string) []modelcases.Case {
	t.Helper()
	var out []modelcases.Case
	for _, c := range dataset.Cases {
		if c.Subject == rule {
			out = append(out, c)
		}
	}
	return out
}

// targetExpectation returns the expectation the case states for its subject.
func targetExpectation(t *testing.T, c modelcases.Case) modelcases.Expectation {
	t.Helper()
	for _, expectation := range c.Expectations {
		if expectation.RuleID == c.Subject {
			return expectation
		}
	}
	t.Fatalf("case %s states no expectation for its subject %s", c.CaseID, c.Subject)
	return modelcases.Expectation{}
}

// caseCheck returns the check the evaluator recorded for one case and its
// subject rule.
func caseCheck(t *testing.T, report modelcases.Report, caseID, rule string) modelcases.Check {
	t.Helper()
	for _, check := range report.Verification.Checks {
		if check.CaseID == caseID && check.RuleID == rule {
			return check
		}
	}
	t.Fatalf("no check for case %s rule %s", caseID, rule)
	return modelcases.Check{}
}

// cellsInOrder maps a case's cells back to the attribute identities of its Data
// element. The generated cells are ordered by attribute identity.
func cellsInOrder(t *testing.T, loaded workspace.Result, c modelcases.Case) map[string]modelcases.Cell {
	t.Helper()
	out := map[string]modelcases.Cell{}
	for _, namespace := range loaded.World.Semantics {
		for _, declared := range namespace.Data {
			if string(declared.ID) != c.DataID {
				continue
			}
			var ids []string
			for _, attribute := range declared.Attributes {
				if attribute.ID != "" {
					ids = append(ids, string(attribute.ID))
				}
			}
			sort.Strings(ids)
			for index, id := range ids {
				if index < len(c.Cells) {
					out[id] = c.Cells[index]
				}
			}
		}
	}
	return out
}

func TestFixtureWorkspaceDerivesTheExpectedCases(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(report.Datasets) != 1 {
		t.Fatalf("datasets = %d, want 1", len(report.Datasets))
	}
	dataset := report.Datasets[0]
	if dataset.DataID != "cases.order_line" {
		t.Fatalf("dataID = %q", dataset.DataID)
	}
	// 8 attributes, all of a type the generator fills.
	if dataset.Attributes != 8 || dataset.AttributesGenerated != 8 {
		t.Fatalf("attributes = %d generated = %d, want 8 and 8", dataset.Attributes, dataset.AttributesGenerated)
	}
	// 7 rules, all derived.
	if dataset.Rules != 7 || dataset.RulesDerived != 7 || dataset.RulesNotDerived != 0 {
		t.Fatalf("rules = %d derived = %d notDerived = %d, want 7/7/0", dataset.Rules, dataset.RulesDerived, dataset.RulesNotDerived)
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved %d derived expectation(s): %+v", report.Verification.Disagrees, report.Findings)
	}
	if report.Verification.Agrees == 0 {
		t.Fatal("verification established nothing")
	}
	// This fixture authors no example tables, so there is no hand-written
	// baseline to report; the generated cases' verification stands alone.
	if report.Examples != nil {
		t.Fatalf("examples = %+v, want none for a fixture without example tables", report.Examples)
	}
}

func TestWithinRangeBoundsAndOneUnitOutside(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	const rule = "cases.order_line.unit_price_in_range"
	const attribute = "cases.order_line.unit_price"
	cases := ruleCases(t, report.Datasets[0], rule)
	type want struct {
		class  string
		expect string
		cell   string
	}
	expected := []want{
		// 0 and 1000 are inclusive bounds. A money moves by 0.01.
		{modelcases.CaseBoundary, modelcases.ExpectSatisfied, "0.00"},
		{modelcases.CaseAbnormal, modelcases.ExpectNotSatisfied, "-0.01"},
		{modelcases.CaseBoundary, modelcases.ExpectSatisfied, "1000.00"},
		{modelcases.CaseAbnormal, modelcases.ExpectNotSatisfied, "1000.01"},
		{modelcases.CaseUndecided, modelcases.ExpectUndecided, "null"},
	}
	if len(cases) != len(expected) {
		t.Fatalf("cases = %d, want %d: %+v", len(cases), len(expected), cases)
	}
	for index, expectedCase := range expected {
		c := cases[index]
		expectation := targetExpectation(t, c)
		if c.Class != expectedCase.class || expectation.Expected != expectedCase.expect {
			t.Fatalf("case %d (%s): class=%s expect=%s, want %s/%s", index, c.CaseID, c.Class, expectation.Expected, expectedCase.class, expectedCase.expect)
		}
		cell := cellsInOrder(t, loaded, c)[attribute]
		got := "null"
		if cell.State == modelcases.CellPresent {
			got = cell.Value
		}
		if got != expectedCase.cell {
			t.Fatalf("case %s cell = %q, want %q", c.CaseID, got, expectedCase.cell)
		}
		check := caseCheck(t, report, c.CaseID, rule)
		if !check.Agrees || check.Got != expectedCase.expect {
			t.Fatalf("case %s evaluator answered %q, want %q (%s)", c.CaseID, check.Got, expectedCase.expect, check.Detail)
		}
	}
}

func TestPositiveRuleBoundariesAndUndecided(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	const rule = "cases.order_line.quantity_positive"
	cases := ruleCases(t, report.Datasets[0], rule)
	// positive refuses zero; one is the smallest satisfying integer; a record
	// without the value is undecided.
	expected := []struct{ expect, cell string }{
		{modelcases.ExpectNotSatisfied, "0"},
		{modelcases.ExpectSatisfied, "1"},
		{modelcases.ExpectUndecided, "null"},
	}
	if len(cases) != len(expected) {
		t.Fatalf("cases = %d, want %d", len(cases), len(expected))
	}
	for index, expectedCase := range expected {
		check := caseCheck(t, report, cases[index].CaseID, rule)
		if check.Got != expectedCase.expect || !check.Agrees {
			t.Fatalf("case %d answered %q, want %q", index, check.Got, expectedCase.expect)
		}
	}
}

func TestDayRuleAcceptsTheDayEqualToItsCutoff(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	const rule = "cases.order_line.deliver_by_ordered"
	cases := ruleCases(t, report.Datasets[0], rule)
	if len(cases) < 2 {
		t.Fatalf("cases = %d", len(cases))
	}
	// The cut-off is the ordered day; a delivery on that day is inside the
	// not-after contract, one day later is not.
	equal := caseCheck(t, report, cases[0].CaseID, rule)
	if !equal.Agrees || equal.Got != modelcases.ExpectSatisfied {
		t.Fatalf("equal day answered %q (%s)", equal.Got, equal.Detail)
	}
	after := caseCheck(t, report, cases[1].CaseID, rule)
	if !after.Agrees || after.Got != modelcases.ExpectNotSatisfied {
		t.Fatalf("one day after answered %q (%s)", after.Got, after.Detail)
	}
}

func TestTextTruthAndPresenceCases(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	// The empty text is a present empty value; it is refused as non-empty.
	empty := caseCheck(t, report, ruleCases(t, report.Datasets[0], "cases.order_line.note_not_empty")[0].CaseID, "cases.order_line.note_not_empty")
	if empty.Got != modelcases.ExpectNotSatisfied {
		t.Fatalf("empty text answered %q, want not-satisfied", empty.Got)
	}
	// false is refused by is-true.
	falseTruth := caseCheck(t, report, ruleCases(t, report.Datasets[0], "cases.order_line.active_true")[0].CaseID, "cases.order_line.active_true")
	if falseTruth.Got != modelcases.ExpectNotSatisfied {
		t.Fatalf("false answered %q, want not-satisfied", falseTruth.Got)
	}
	// A record that holds no value is refused by is-present.
	absent := caseCheck(t, report, ruleCases(t, report.Datasets[0], "cases.order_line.note_holds_value")[0].CaseID, "cases.order_line.note_holds_value")
	if absent.Got != modelcases.ExpectNotSatisfied {
		t.Fatalf("absent value answered %q, want not-satisfied", absent.Got)
	}
}

// TestVerificationCatchesAWrongExpectation is the negative control: a report
// whose stated answer is wrong must be reported as a disagreement. Without
// this, a verifier that always agreed with itself would look correct.
func TestVerificationCatchesAWrongExpectation(t *testing.T) {
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	for datasetIndex := range report.Datasets {
		for caseIndex := range report.Datasets[datasetIndex].Cases {
			c := &report.Datasets[datasetIndex].Cases[caseIndex]
			for expectationIndex := range c.Expectations {
				expectation := &c.Expectations[expectationIndex]
				if expectation.RuleID != c.Subject || expectation.Expected != modelcases.ExpectSatisfied {
					continue
				}
				expectation.Expected = modelcases.ExpectNotSatisfied
				changed = true
				break
			}
			if changed {
				break
			}
		}
		if changed {
			break
		}
	}
	if !changed {
		t.Fatal("no satisfied target expectation was found to flip")
	}
	verification, findings, err := modelcases.VerifyExisting(loaded, report)
	if err != nil {
		t.Fatal(err)
	}
	if verification.Disagrees == 0 {
		t.Fatalf("the flipped expectation was not reported: %+v", verification)
	}
	seen := false
	for _, finding := range findings {
		if finding.Code == modelcases.FindingVerificationDisagrees {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no %s finding: %+v", modelcases.FindingVerificationDisagrees, findings)
	}
}

// TestDeclaredRequirementsThatNoRuleEvaluatesAreReported uses a hand-built
// loaded model: the fixture Workspace authoring cannot declare a required
// attribute, max-length, a datetime attribute, or the built-in not-after and
// required-if kinds, so those declarations are built here and the report must
// name each one.
func TestDeclaredRequirementsThatNoRuleEvaluatesAreReported(t *testing.T) {
	maxLength := 5
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{{
				ID: "probe.thing",
				Attributes: []semantic.Attribute{
					{ID: "probe.thing.code", TypeRef: "std.identifier", Required: true},
					{ID: "probe.thing.label", TypeRef: "std.text", MaxLength: &maxLength},
					{ID: "probe.thing.starts", TypeRef: "std.date"},
					{ID: "probe.thing.ends", TypeRef: "std.date"},
					{ID: "probe.thing.amount", TypeRef: "std.money"},
					{ID: "probe.thing.bookedAt", TypeRef: "std.datetime"},
					{ID: "probe.thing.note", TypeRef: "std.text"},
					{ID: "probe.thing.flag", TypeRef: "std.text"},
				},
			}},
			Validations: []semantic.Validation{
				{
					ID: "probe.thing.starts_not_after_ends", Symbol: "starts_not_after_ends",
					Kind: semantic.ValidationNotAfter, Attribute: "probe.thing.starts", Compared: "probe.thing.ends",
				},
				{
					ID: "probe.thing.note_required_if_flag", Symbol: "note_required_if_flag",
					Kind: semantic.ValidationRequiredIf, Attribute: "probe.thing.note", Compared: "probe.thing.flag",
				},
				{
					ID: "probe.thing.amount_positive", Symbol: "amount_positive",
					Kind: semantic.ValidationPositive, Attribute: "probe.thing.amount",
				},
				{
					ID: "probe.thing.amount_within", Symbol: "amount_within",
					Kind: semantic.ValidationOperator, Attribute: "probe.thing.amount", Operator: "probe.within",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "10"}, {Name: "high", Value: "20"}},
				},
			},
			Operators: []semantic.Operator{{
				ID: "probe.within", Symbol: "within",
				Input:     semantic.OperatorInputNumber,
				InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber},
					{Name: "low", Type: semantic.OperatorInputNumber},
					{Name: "high", Type: semantic.OperatorInputNumber},
				},
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.within", Implementation: "tei.number.within"},
		},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	wantCodes := map[string]bool{
		modelcases.FindingRequiredWithoutRule:   false,
		modelcases.FindingMaxLengthWithoutRule:  false,
		modelcases.FindingAttributeNotGenerated: false,
		modelcases.FindingValueRangeNotDeclared: false,
	}
	for _, finding := range report.Findings {
		if _, known := wantCodes[finding.Code]; known {
			wantCodes[finding.Code] = true
		}
	}
	for code, seen := range wantCodes {
		if !seen {
			t.Errorf("finding %s was not reported: %+v", code, report.Findings)
		}
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved an expectation: %+v", report.Findings)
	}

	// The boundary of the constant range: both bounds satisfy, one cent outside
	// does not. The expected answers come from within(low, high).
	const amountRule = "probe.thing.amount_within"
	amountCases := ruleCases(t, report.Datasets[0], amountRule)
	amountExpected := []string{
		modelcases.ExpectSatisfied,    // 10.00
		modelcases.ExpectNotSatisfied, // 9.99
		modelcases.ExpectSatisfied,    // 20.00
		modelcases.ExpectNotSatisfied, // 20.01
		modelcases.ExpectUndecided,    // the record holds no amount
	}
	if len(amountCases) != len(amountExpected) {
		t.Fatalf("amount cases = %d, want %d", len(amountCases), len(amountExpected))
	}
	for index, expected := range amountExpected {
		check := caseCheck(t, report, amountCases[index].CaseID, amountRule)
		if check.Got != expected || !check.Agrees {
			t.Fatalf("amount case %d answered %q, want %q (%s)", index, check.Got, expected, check.Detail)
		}
	}

	// The not-after rule: the day equal to its cut-off satisfies, the day after
	// does not, and a record without the subject day is undecided.
	const startsRule = "probe.thing.starts_not_after_ends"
	startsCases := ruleCases(t, report.Datasets[0], startsRule)
	startsExpected := []string{modelcases.ExpectSatisfied, modelcases.ExpectNotSatisfied, modelcases.ExpectUndecided}
	if len(startsCases) < len(startsExpected) {
		t.Fatalf("not-after cases = %d, want at least %d", len(startsCases), len(startsExpected))
	}
	for index, expected := range startsExpected {
		check := caseCheck(t, report, startsCases[index].CaseID, startsRule)
		if check.Got != expected || !check.Agrees {
			t.Fatalf("not-after case %d answered %q, want %q (%s)", index, check.Got, expected, check.Detail)
		}
	}
}

// TestProcedureStepsAreLinkedToDerivedCasesWithoutClaimingExecution checks the
// procedure side: a step naming a rule marks that rule's cases with the step
// identity, a step naming a rule the model does not declare is reported, a
// branch is named rather than claimed, and a candidate meaning is not treated as
// accepted. None of this executes a step.
func TestProcedureStepsAreLinkedToDerivedCasesWithoutClaimingExecution(t *testing.T) {
	loaded := loadFixture(t)
	procedures := []modelcases.ProcedureContext{{
		ProcedureID:   "fixture.order-acceptance",
		Name:          "Order acceptance",
		TriggerStatus: "candidate",
		ActorStatus:   "candidate",
		Steps: []modelcases.ProcedureStepContext{
			{ID: "BP-1", Action: "record the order", Realization: "application", RuleIDs: []string{"cases.order_line.unit_price_in_range"}},
			{ID: "BP-2", Action: "check a rule the model lacks", Realization: "system", RuleIDs: []string{"cases.order_line.no_such_rule"}},
		},
		Branches: []modelcases.ProcedureBranchContext{{ID: "BR-1", Label: "approve", OnStep: "BP-1", Outcome: "approval"}},
	}}
	report, err := modelcases.GenerateWithProcedures(loaded, procedures)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Procedures) != 1 {
		t.Fatalf("procedures = %d", len(report.Procedures))
	}
	linked := false
	for _, dataset := range report.Datasets {
		for _, c := range dataset.Cases {
			if c.Subject != "cases.order_line.unit_price_in_range" {
				continue
			}
			for _, step := range c.ProcedureSteps {
				if step == "BP-1" {
					linked = true
				}
			}
		}
	}
	if !linked {
		t.Fatal("no case of the procedure's named rule carries the step identity")
	}
	wantCodes := map[string]bool{
		modelcases.FindingProcedureStepRuleWithoutCase: false,
		modelcases.FindingProcedureBranchNotLinked:     false,
		modelcases.FindingProcedureMeaningNotAccepted:  false,
	}
	for _, finding := range report.Findings {
		if _, known := wantCodes[finding.Code]; known {
			wantCodes[finding.Code] = true
		}
	}
	for code, seen := range wantCodes {
		if !seen {
			t.Errorf("procedure finding %s was not reported: %+v", code, report.Findings)
		}
	}
}

// TestSchemaVersionIsTheOneTheAnswerUses pins the report's own schema version.
func TestSchemaVersionIsTheOneTheAnswerUses(t *testing.T) {
	const reportedSchemaVersion = "tei.model-test-cases/v0"
	if modelcases.SchemaVersion != reportedSchemaVersion {
		t.Fatalf("SchemaVersion = %q, want %q", modelcases.SchemaVersion, reportedSchemaVersion)
	}
	loaded := loadFixture(t)
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if report.SchemaVersion != reportedSchemaVersion {
		t.Fatalf("report schemaVersion = %q", report.SchemaVersion)
	}
}

// TestDeclaredVocabulariesAreStable pins the words a consumer branches on. A
// word that disappears or changes here changes what a report means, so the
// vocabulary is asserted rather than left to the implementation's prose.
func TestDeclaredVocabulariesAreStable(t *testing.T) {
	if modelcases.CaseNormal != "normal" {
		t.Fatalf("CaseNormal = %q", modelcases.CaseNormal)
	}
	if modelcases.ExpectNotDerived != "not-derived" {
		t.Fatalf("ExpectNotDerived = %q", modelcases.ExpectNotDerived)
	}
	if modelcases.CellNull != "null" || modelcases.CellNotGenerated != "not-generated" {
		t.Fatalf("cell words = %q/%q", modelcases.CellNull, modelcases.CellNotGenerated)
	}
	if modelcases.OKScopeCandidatesProducedOnly != "candidates-produced-only" {
		t.Fatalf("okScope = %q", modelcases.OKScopeCandidatesProducedOnly)
	}
	// Every not-covered word the answer can carry is in the closed list.
	covered := modelcases.NotCoveredValues()
	for _, want := range []string{
		modelcases.NotCoveredRealDatabase,
		modelcases.NotCoveredOwnerMeaning,
		modelcases.NotCoveredRowSetRules,
		modelcases.NotCoveredAttributeRanges,
		modelcases.NotCoveredBusinessProcedure,
		modelcases.NotCoveredDataRealism,
		modelcases.NotCoveredFormatRules,
		modelcases.NotCoveredVerificationNotAsked,
	} {
		found := false
		for _, value := range covered {
			if value == want {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered list does not hold %q: %v", want, covered)
		}
	}
}

// TestEachDeclaredFindingCodeIsProducedByADeclaration builds one loaded model
// in which every finding code outside the procedure group has a declaration
// that causes it. The assertions read the codes, not the messages: a code that
// is declared but can never be produced would be a vocabulary nothing checks.
func TestEachDeclaredFindingCodeIsProducedByADeclaration(t *testing.T) {
	maxLength := 5
	within := semantic.Operator{
		ID: "probe.band_low", Symbol: "band_low",
		Input: semantic.OperatorInputNumber, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
	}
	withinHigh := within
	withinHigh.ID = "probe.band_high"
	withinHigh.Symbol = "band_high"
	// A contract that declares its inputs but not the legacy Input field
	// validationeval.CheckImplementationMatchesContract compares. The
	// generator derives an expectation for it and the evaluator refuses to ask
	// it, which must surface as VERIFICATION_NOT_ASKED rather than as silence.
	mismatch := semantic.Operator{
		ID: "probe.mismatch", Symbol: "mismatch", InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
	}
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{{
				ID: "probe.thing",
				Attributes: []semantic.Attribute{
					{ID: "probe.thing.a", TypeRef: "std.money"},
					{ID: "probe.thing.b", TypeRef: "std.money"},
					{ID: "probe.thing.c", TypeRef: "std.money"},
					{ID: "probe.thing.m", TypeRef: "std.money"},
					{ID: "probe.thing.flag", TypeRef: "std.text"},
					{ID: "probe.thing.note", TypeRef: "std.text"},
					{ID: "probe.thing.bookedAt", TypeRef: "std.datetime"},
					{ID: "probe.thing.label", TypeRef: "std.text", MaxLength: &maxLength},
					{ID: "probe.thing.code", TypeRef: "std.identifier", Required: true},
				},
			}},
			Validations: []semantic.Validation{
				{ID: "probe.thing.a_positive", Symbol: "a_positive", Kind: semantic.ValidationPositive, Attribute: "probe.thing.a"},
				// Two disjoint ranges on one attribute: a contradiction the
				// model itself states.
				{ID: "probe.thing.b_low", Symbol: "b_low", Kind: semantic.ValidationOperator, Attribute: "probe.thing.b", Operator: "probe.band_low",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "10"}, {Name: "high", Value: "20"}}},
				{ID: "probe.thing.b_high", Symbol: "b_high", Kind: semantic.ValidationOperator, Attribute: "probe.thing.b", Operator: "probe.band_high",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "30"}, {Name: "high", Value: "40"}}},
				// A bound stated by another attribute: no constant boundary.
				{ID: "probe.thing.c_from_attr", Symbol: "c_from_attr", Kind: semantic.ValidationOperator, Attribute: "probe.thing.c", Operator: "probe.band_low",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "probe.thing.a"}, {Name: "high", Value: "100"}}},
				// An operator nobody selected: the rule cannot be asked.
				{ID: "probe.thing.a_unselected", Symbol: "a_unselected", Kind: semantic.ValidationOperator, Attribute: "probe.thing.a", Operator: "probe.unselected",
					Inputs: []semantic.ValidationInputAssignment{{Name: "limit", Value: "5"}}},
				// A row-scoped rule: no single-record case.
				{ID: "probe.thing.b_unique", Symbol: "b_unique", Kind: semantic.ValidationRelationUnique, Attribute: "probe.thing.b", Relation: "probe.thing.items"},
				// A conditional requirement.
				{ID: "probe.thing.note_required_if_flag", Symbol: "note_required_if_flag", Kind: semantic.ValidationRequiredIf, Attribute: "probe.thing.note", Compared: "probe.thing.flag"},
				// A rule whose contract mismatches the selected implementation:
				// the generator derives an answer, the evaluator refuses to ask.
				{ID: "probe.thing.m_mismatch", Symbol: "m_mismatch", Kind: semantic.ValidationOperator, Attribute: "probe.thing.m", Operator: "probe.mismatch",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "10"}, {Name: "high", Value: "20"}}},
			},
			Operators: []semantic.Operator{within, withinHigh, mismatch},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.band_low", Implementation: "tei.number.within"},
			{Operator: "probe.band_high", Implementation: "tei.number.within"},
			{Operator: "probe.mismatch", Implementation: "tei.number.within"},
		},
		// Two authored expectations: one for a declared rule (whose answer the
		// evaluator gives and the example states differently) and one for a
		// rule this hand-built model does not declare (which cannot be asked).
		RuleExamples: []workspace.RuleExample{{
			File: "probe/example.md",
			Data: "probe.thing",
			Items: []workspace.RuleExampleItem{
				{Attribute: "probe.thing.a", Symbol: "a", Numeric: true},
			},
			Rows: [][]workspace.RuleExampleCell{{{Text: "5.00"}}},
			Expectations: []workspace.RuleExampleExpectation{
				{Rule: "probe.thing.a_positive", Row: 0, Expect: syntax.RuleExampleNotSatisfied},
				{Rule: "probe.thing.no_such_rule", Row: 0, Expect: syntax.RuleExampleSatisfied},
			},
		}},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		modelcases.FindingRuleNotDerived:           false,
		modelcases.FindingAttributeNotGenerated:    false,
		modelcases.FindingValueRangeNotDeclared:    false,
		modelcases.FindingRequiredWithoutRule:      false,
		modelcases.FindingMaxLengthWithoutRule:     false,
		modelcases.FindingRuleBoundsFromAttributes: false,
		modelcases.FindingRuleRowScoped:            false,
		modelcases.FindingOperatorUnselected:       false,
		modelcases.FindingDomainConflict:           false,

		modelcases.FindingVerificationNotAsked:  false,
		modelcases.FindingRuleExampleMismatch:   false,
		modelcases.FindingRuleExampleNotChecked: false,
	}
	for _, finding := range report.Findings {
		if _, known := want[finding.Code]; known {
			want[finding.Code] = true
		}
	}
	for code, seen := range want {
		if !seen {
			t.Errorf("finding code %s was not produced: %+v", code, report.Findings)
		}
	}
}

// TestVerifyExistingWillNotAnswerARowScopedRuleFromOneRecord is the negative
// control of the row-scoped guard: a report from elsewhere can carry one record
// and a "satisfied" expectation for a relation rule. One record is not the
// relation, and the verifier must not read it as a completely read relation.
func TestVerifyExistingWillNotAnswerARowScopedRuleFromOneRecord(t *testing.T) {
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{{
				ID: "probe.thing",
				Attributes: []semantic.Attribute{
					{ID: "probe.thing.a", TypeRef: "std.money"},
				},
			}},
			Validations: []semantic.Validation{{
				ID: "probe.thing.a_unique", Symbol: "a_unique",
				Kind: semantic.ValidationRelationUnique, Attribute: "probe.thing.a", Relation: "probe.thing.items",
			}},
		}}},
	}
	report := modelcases.Report{
		Datasets: []modelcases.Dataset{{
			DataID: "probe.thing",
			Cases: []modelcases.Case{{
				CaseID: "probe.thing.normal",
				Class:  modelcases.CaseNormal,
				DataID: "probe.thing",
				Cells:  []modelcases.Cell{{State: modelcases.CellPresent, Value: "5.00"}},
				Expectations: []modelcases.Expectation{{
					RuleID:   "probe.thing.a_unique",
					Expected: modelcases.ExpectSatisfied,
				}},
			}},
		}},
	}
	verification, findings, err := modelcases.VerifyExisting(loaded, report)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range verification.Checks {
		if check.RuleID != "probe.thing.a_unique" {
			continue
		}
		if check.Got != "" {
			t.Fatalf("a row-scoped rule was answered from one record: got %q", check.Got)
		}
		if check.Agrees {
			t.Fatal("a row-scoped rule was counted as agreeing")
		}
	}
	seen := false
	for _, finding := range findings {
		if finding.Code == modelcases.FindingVerificationNotAsked {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no %s finding: %+v", modelcases.FindingVerificationNotAsked, findings)
	}
}

// TestAuthoredExampleMismatchIsReportedSeparately pins the authored-example
// baseline: the example table in the fixture states one expectation the rule
// does not agree with. The mismatch is between the author and the evaluator, so
// it is reported in result.examples and as RULE_EXAMPLE_MISMATCH, separately
// from the generated cases' own verification (which must stay clean).
func TestAuthoredExampleMismatchIsReportedSeparately(t *testing.T) {
	loaded, err := workspace.Load("../../testdata/model-test-cases/example-mismatch")
	if err != nil {
		t.Fatalf("load example-mismatch fixture: %v", err)
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if report.Examples == nil {
		t.Fatal("the authored example baseline was not evaluated")
	}
	// One document, one table, two rows: one agrees with the evaluator, one
	// does not. No row was unchecked, so both expectations were asked.
	if report.Examples.Files != 1 || report.Examples.Tables != 1 || report.Examples.Expectations != 2 {
		t.Fatalf("examples = %+v", report.Examples)
	}
	if len(report.Examples.Data) != 1 || report.Examples.Data[0] != "cases.order_line" {
		t.Fatalf("example data = %v", report.Examples.Data)
	}
	if report.Examples.Agrees != 1 || report.Examples.Mismatches != 1 || report.Examples.NotChecked != 0 {
		t.Fatalf("examples counts = agrees %d mismatches %d notChecked %d, want 1/1/0",
			report.Examples.Agrees, report.Examples.Mismatches, report.Examples.NotChecked)
	}
	if len(report.Examples.Results) != 1 || report.Examples.Results[0].Code != "RULE_EXAMPLE_MISMATCH" {
		t.Fatalf("results = %+v", report.Examples.Results)
	}
	if report.Examples.Results[0].Rule != "cases.order_line.quantity_positive" {
		t.Fatalf("result rule = %q", report.Examples.Results[0].Rule)
	}
	// The expected answer that disagreed is written on the table's second data
	// row; the position says which row, not only which rule.
	if report.Examples.Results[0].Line != 11 || report.Examples.Results[0].Column <= 0 {
		t.Fatalf("result position = %d:%d, want the second data row (line 11)",
			report.Examples.Results[0].Line, report.Examples.Results[0].Column)
	}
	seen := false
	for _, finding := range report.Findings {
		if finding.Code == modelcases.FindingRuleExampleMismatch {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no %s finding: %+v", modelcases.FindingRuleExampleMismatch, report.Findings)
	}
	// The authored example is not a generated case: the generated cases' own
	// verification is unaffected by the author's wrong expectation.
	if report.Verification.Disagrees != 0 {
		t.Fatalf("generated verification disagrees = %d, want 0", report.Verification.Disagrees)
	}
}

// TestAuthoredExamplesAgreeInADedicatedFixture uses a local fixture whose
// expectations the evaluator agrees with. One document writes two tables, so the
// table count and the document count must differ; every expectation was asked
// and agreed, with nothing unchecked.
func TestAuthoredExamplesAgreeInADedicatedFixture(t *testing.T) {
	loaded, err := workspace.Load("../../testdata/model-test-cases/example-agreement")
	if err != nil {
		t.Fatalf("load example-agreement fixture: %v", err)
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if report.Examples == nil {
		t.Fatal("the authored example baseline was not evaluated")
	}
	// One document holds two tables with two rows each.
	if report.Examples.Files != 1 || report.Examples.Tables != 2 {
		t.Fatalf("files = %d tables = %d, want 1/2", report.Examples.Files, report.Examples.Tables)
	}
	if report.Examples.Expectations != 4 || report.Examples.Agrees != 4 {
		t.Fatalf("expectations = %d agrees = %d, want 4/4", report.Examples.Expectations, report.Examples.Agrees)
	}
	if report.Examples.Mismatches != 0 || report.Examples.NotChecked != 0 {
		t.Fatalf("mismatches = %d notChecked = %d, want 0/0: %+v",
			report.Examples.Mismatches, report.Examples.NotChecked, report.Examples.Results)
	}
}

// TestAuthoredExampleThatTheEvaluatorCouldNotBeAsked pins RULE_EXAMPLE_NOT_CHECKED:
// the fixture declares an operator rule but selects no implementation, so the
// authored expectation cannot be asked. It is not counted as agreement or as a
// mismatch, and the rule is still named with its position.
func TestAuthoredExampleThatTheEvaluatorCouldNotBeAsked(t *testing.T) {
	loaded, err := workspace.Load("../../testdata/model-test-cases/example-unchecked")
	if err != nil {
		t.Fatalf("load example-unchecked fixture: %v", err)
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if report.Examples == nil {
		t.Fatal("the authored example baseline was not evaluated")
	}
	if report.Examples.Files != 1 || report.Examples.Tables != 1 || report.Examples.Expectations != 1 {
		t.Fatalf("examples = %+v", report.Examples)
	}
	if report.Examples.NotChecked != 1 || report.Examples.Agrees != 0 || report.Examples.Mismatches != 0 {
		t.Fatalf("agrees = %d mismatches = %d notChecked = %d, want 0/0/1",
			report.Examples.Agrees, report.Examples.Mismatches, report.Examples.NotChecked)
	}
	if len(report.Examples.Results) != 1 || report.Examples.Results[0].Code != "RULE_EXAMPLE_NOT_CHECKED" {
		t.Fatalf("results = %+v", report.Examples.Results)
	}
	if report.Examples.Results[0].Rule != "cases.order_line.amount_in_band" || report.Examples.Results[0].Line <= 0 {
		t.Fatalf("result = %+v", report.Examples.Results[0])
	}
	seen := false
	for _, finding := range report.Findings {
		if finding.Code == modelcases.FindingRuleExampleNotChecked {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no %s finding: %+v", modelcases.FindingRuleExampleNotChecked, report.Findings)
	}
}
