package modelcases_test

import (
	"sort"
	"strings"
	"testing"

	"tei/internal/core"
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
		modelcases.NotCoveredRowOperatorResidual,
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
	// A row-scoped operator the generator does not derive yet, so the gap has a
	// rule to name and RULE_ROW_SCOPED is produced by a declaration.
	rowOperator := semantic.Operator{
		ID: "probe.some_above", Symbol: "some_above",
		Input: semantic.OperatorInputNumber, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
			{Name: "limit", Type: semantic.OperatorInputNumber},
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
				// A relation-scoped rule: it gets its own row-set dataset.
				{ID: "probe.thing.b_unique", Symbol: "b_unique", Kind: semantic.ValidationRelationUnique, Attribute: "probe.thing.b", Relation: "probe.thing.items"},
				// A row-scoped operator rule whose cases are not built yet: the
				// gap is named rather than dropped.
				{ID: "probe.thing.a_rows", Symbol: "a_rows", Kind: semantic.ValidationOperator, Attribute: "probe.thing.a", Operator: "probe.some_above", Relation: "probe.thing.items",
					Inputs: []semantic.ValidationInputAssignment{{Name: "limit", Value: "5"}}},
				// A conditional requirement.
				{ID: "probe.thing.note_required_if_flag", Symbol: "note_required_if_flag", Kind: semantic.ValidationRequiredIf, Attribute: "probe.thing.note", Compared: "probe.thing.flag"},
				// A rule whose contract mismatches the selected implementation:
				// the generator derives an answer, the evaluator refuses to ask.
				{ID: "probe.thing.m_mismatch", Symbol: "m_mismatch", Kind: semantic.ValidationOperator, Attribute: "probe.thing.m", Operator: "probe.mismatch",
					Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "10"}, {Name: "high", Value: "20"}}},
			},
			Operators: []semantic.Operator{within, withinHigh, mismatch, rowOperator},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.band_low", Implementation: "tei.number.within"},
			{Operator: "probe.band_high", Implementation: "tei.number.within"},
			{Operator: "probe.mismatch", Implementation: "tei.number.within"},
			{Operator: "probe.some_above", Implementation: "tei.number.within"},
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
		// The fixed-candidate comparison is a separate entry (the P0-B shape)
		// but it is still a declared finding code, so this vocabulary guard
		// produces it too instead of leaving it unexercised.
		modelcases.FindingFixedCandidateMismatch:     false,
		modelcases.FindingFixedCandidateFixtureEmpty: false,
	}

	// Produce the fixed-candidate codes from the same generated report: one
	// fixture whose answer contradicts the candidates, and one that names
	// nothing at all.
	brokenFixture := modelcases.FixedCandidateFixture{
		SchemaVersion:  modelcases.FixedCandidateFixtureSchemaVersion,
		Workspace:      "probe",
		GeneratedData:  "probe.thing",
		AttributeOrder: []string{"probe.thing.a"},
	}
	if expectation, ok := firstExpectation(report); ok {
		brokenFixture.SingleRecordCases = []modelcases.FixedSingleCase{{
			CaseID: expectation.caseID,
			Class:  expectation.class,
			Expect: map[string]string{expectation.ruleID: modelcases.ExpectUndecided},
		}}
	}
	_, brokenFindings := modelcases.CompareFixedCandidates(report, brokenFixture)
	_, emptyFindings := modelcases.CompareFixedCandidates(report, modelcases.FixedCandidateFixture{
		SchemaVersion:  modelcases.FixedCandidateFixtureSchemaVersion,
		Workspace:      "probe",
		GeneratedData:  "probe.thing",
		AttributeOrder: []string{"probe.thing.a"},
	})

	findings := report.Findings
	findings = append(findings, brokenFindings...)
	findings = append(findings, emptyFindings...)
	for _, finding := range findings {
		if _, known := want[finding.Code]; known {
			want[finding.Code] = true
		}
	}
	for code, seen := range want {
		if !seen {
			t.Errorf("finding code %s was not produced: %+v", code, findings)
		}
	}
}

// firstExpectation returns one generated case's first expectation, for the
// fixed-candidate vocabulary guard above.
func firstExpectation(report modelcases.Report) (struct {
	caseID, class, ruleID string
}, bool) {
	for _, dataset := range report.Datasets {
		for _, c := range dataset.Cases {
			if len(c.Expectations) > 0 {
				return struct{ caseID, class, ruleID string }{c.CaseID, c.Class, c.Expectations[0].RuleID}, true
			}
		}
	}
	return struct{ caseID, class, ruleID string }{}, false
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

// TestRelationUniqueCasesAreGeneratedAndVerified uses a hand-built model: one
// Data element declares the relation and the target Data element owns the
// constrained attribute. The row-set cases must be generated for the
// relation-scoped rule, and every derived expectation must be what the
// evaluator answers from those rows and that coverage.
func TestRelationUniqueCasesAreGeneratedAndVerified(t *testing.T) {
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.order",
					Relations: []semantic.Relation{{
						ID: "probe.order.lines", Symbol: "lines",
						Target: "probe.order_line", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.order_line",
					Attributes: []semantic.Attribute{
						{ID: "probe.order_line.line_number", TypeRef: "std.integer"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.order.lines.line_number_unique", Symbol: "line_number_unique",
				Kind: semantic.ValidationRelationUnique, Attribute: "probe.order_line.line_number",
				Relation: "probe.order.lines",
			}},
		}}},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.RelationDatasets) != 1 {
		t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
	}
	dataset := report.RelationDatasets[0]
	if dataset.RelationID != "probe.order.lines" || dataset.DataID != "probe.order_line" {
		t.Fatalf("dataset = %+v", dataset)
	}
	// Six cases: three distinct rows holds, a duplicate refutes, an empty
	// relation holds, two nulls cannot be decided, a partial read with no
	// duplicate cannot be decided, and a partial read with a duplicate refutes.
	if len(dataset.Cases) != 6 {
		t.Fatalf("cases = %d, want 6", len(dataset.Cases))
	}
	if report.Coverage.RelationRules != 1 || report.Coverage.RelationRulesDerived != 1 || report.Coverage.RelationRulesNotDerived != 0 {
		t.Fatalf("relation rule counts = %+v", report.Coverage)
	}
	if report.Coverage.RelationCases != 6 {
		t.Fatalf("relationCases = %d", report.Coverage.RelationCases)
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a relation expectation: %+v", report.Findings)
	}
	// The expected answers come from the rule's contract, not from the output.
	want := map[string]string{
		"order_line.normal.probe-order-lines-line_number_unique-1":    modelcases.ExpectSatisfied,
		"order_line.boundary.probe-order-lines-line_number_unique-2":  modelcases.ExpectSatisfied,
		"order_line.abnormal.probe-order-lines-line_number_unique-3":  modelcases.ExpectNotSatisfied,
		"order_line.undecided.probe-order-lines-line_number_unique-4": modelcases.ExpectUndecided,
		"order_line.undecided.probe-order-lines-line_number_unique-5": modelcases.ExpectUndecided,
		"order_line.abnormal.probe-order-lines-line_number_unique-6":  modelcases.ExpectNotSatisfied,
	}
	seen := 0
	for _, check := range report.Verification.Checks {
		expected, known := want[check.CaseID]
		if !known {
			continue
		}
		seen++
		if check.Expected != expected || !check.Agrees || check.Got != expected {
			t.Fatalf("case %s: expected %s got %s agrees=%v detail=%s",
				check.CaseID, expected, check.Got, check.Agrees, check.Detail)
		}
	}
	if seen != len(want) {
		t.Fatalf("relation checks found = %d, want %d", seen, len(want))
	}
}

// TestRowOperatorRulesAreStillReportedWhileTheirCasesAreNotBuilt keeps the
// incremental gap honest: a row-scoped operator rule is named as not derived
// instead of silently disappearing, until its row cases exist.
func TestRowOperatorRulesAreStillReportedWhileTheirCasesAreNotBuilt(t *testing.T) {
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
				ID: "probe.thing.rows_within", Symbol: "rows_within",
				Kind: semantic.ValidationOperator, Attribute: "probe.thing.a",
				Operator: "probe.every_within", Relation: "probe.thing.items",
				Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "0"}, {Name: "high", Value: "10"}},
			}},
			Operators: []semantic.Operator{{
				ID: "probe.every_within", Symbol: "every_within",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
					{Name: "low", Type: semantic.OperatorInputNumber},
					{Name: "high", Type: semantic.OperatorInputNumber},
				},
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.some_above", Implementation: "tei.number.within"},
		},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, finding := range report.Findings {
		if finding.Code == modelcases.FindingRuleRowScoped {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no %s finding for the row operator rule: %+v", modelcases.FindingRuleRowScoped, report.Findings)
	}
}

// noOverlapFixture builds a hand model with one relation and one no-overlap
// rule. The expected answers below are written from the rule's contract: both
// ends are inclusive, a row without a last day is undecided unless the rule
// calls it open, a group only compares rows that hold the same value, and a
// partial read is undecided unless an overlap was seen.
func noOverlapFixture(groupBy string, openEnded bool) workspace.Result {
	rule := semantic.Validation{
		ID: "probe.order.periods.no_overlap", Symbol: "no_overlap",
		Kind:      semantic.ValidationNoOverlap,
		Attribute: "probe.period.start_date", Compared: "probe.period.end_date",
		Relation: "probe.order.periods", GroupBy: core.CanonicalID(groupBy), OpenEnded: openEnded,
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.order",
					Relations: []semantic.Relation{{
						ID: "probe.order.periods", Symbol: "periods",
						Target: "probe.period", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.period",
					Attributes: []semantic.Attribute{
						{ID: "probe.period.start_date", TypeRef: "std.date"},
						{ID: "probe.period.end_date", TypeRef: "std.date"},
						{ID: "probe.period.group", TypeRef: "std.text"},
					},
				},
			},
			Validations: []semantic.Validation{rule},
		}}},
	}
}

func relationExpectations(t *testing.T, report modelcases.Report) map[string]string {
	t.Helper()
	if len(report.RelationDatasets) != 1 {
		t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
	}
	out := map[string]string{}
	for _, relationCase := range report.RelationDatasets[0].Cases {
		if len(relationCase.Expectations) != 1 {
			t.Fatalf("case %s has %d expectations", relationCase.CaseID, len(relationCase.Expectations))
		}
		out[relationCase.CaseID] = relationCase.Expectations[0].Expected
	}
	return out
}

func assertRelationChecks(t *testing.T, report modelcases.Report) {
	t.Helper()
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a relation expectation: %+v", report.Findings)
	}
	for _, check := range report.Verification.Checks {
		if check.Expected == modelcases.ExpectNotDerived {
			continue
		}
		if !check.Agrees || check.Got != check.Expected {
			t.Fatalf("case %s: expected %s got %s agrees=%v detail=%s",
				check.CaseID, check.Expected, check.Got, check.Agrees, check.Detail)
		}
	}
}

// TestNoOverlapCasesFollowTheContractWithoutA Group pins the base cases: adjacency
// holds, a shared day refutes, a silent row and a partly read relation cannot be
// decided, and an overlap seen in a partial read refutes.
func TestNoOverlapCasesFollowTheContractWithoutAGroup(t *testing.T) {
	report, err := modelcases.Generate(noOverlapFixture("", false))
	if err != nil {
		t.Fatal(err)
	}
	expectations := relationExpectations(t, report)
	want := map[string]string{
		"period.normal.probe-order-periods-no_overlap-1":    modelcases.ExpectSatisfied,
		"period.boundary.probe-order-periods-no_overlap-2":  modelcases.ExpectNotSatisfied,
		"period.abnormal.probe-order-periods-no_overlap-3":  modelcases.ExpectNotSatisfied,
		"period.boundary.probe-order-periods-no_overlap-4":  modelcases.ExpectSatisfied,
		"period.undecided.probe-order-periods-no_overlap-5": modelcases.ExpectUndecided,
		"period.undecided.probe-order-periods-no_overlap-6": modelcases.ExpectUndecided,
		"period.undecided.probe-order-periods-no_overlap-7": modelcases.ExpectUndecided,
		"period.abnormal.probe-order-periods-no_overlap-8":  modelcases.ExpectNotSatisfied,
	}
	if len(expectations) != len(want) {
		t.Fatalf("cases = %d, want %d: %v", len(expectations), len(want), expectations)
	}
	for caseID, expected := range want {
		if expectations[caseID] != expected {
			t.Fatalf("case %s expects %s, want %s", caseID, expectations[caseID], expected)
		}
	}
	assertRelationChecks(t, report)
}

// TestNoOverlapCasesWithGroupAndOpenPeriod pins the declared variations: an
// open period is overlapped by a later period, rows in different groups are not
// compared, an overlap inside one group refutes, and two rows without a group
// value are not stated to be one group.
func TestNoOverlapCasesWithGroupAndOpenPeriod(t *testing.T) {
	report, err := modelcases.Generate(noOverlapFixture("probe.period.group", true))
	if err != nil {
		t.Fatal(err)
	}
	expectations := relationExpectations(t, report)
	want := map[string]string{
		"period.normal.probe-order-periods-no_overlap-1":     modelcases.ExpectSatisfied,
		"period.boundary.probe-order-periods-no_overlap-2":   modelcases.ExpectNotSatisfied,
		"period.abnormal.probe-order-periods-no_overlap-3":   modelcases.ExpectNotSatisfied,
		"period.boundary.probe-order-periods-no_overlap-4":   modelcases.ExpectSatisfied,
		"period.undecided.probe-order-periods-no_overlap-5":  modelcases.ExpectUndecided,
		"period.abnormal.probe-order-periods-no_overlap-6":   modelcases.ExpectNotSatisfied,
		"period.undecided.probe-order-periods-no_overlap-7":  modelcases.ExpectUndecided,
		"period.abnormal.probe-order-periods-no_overlap-8":   modelcases.ExpectNotSatisfied,
		"period.normal.probe-order-periods-no_overlap-9":     modelcases.ExpectSatisfied,
		"period.abnormal.probe-order-periods-no_overlap-10":  modelcases.ExpectNotSatisfied,
		"period.undecided.probe-order-periods-no_overlap-11": modelcases.ExpectUndecided,
	}
	if len(expectations) != len(want) {
		t.Fatalf("cases = %d, want %d: %v", len(expectations), len(want), expectations)
	}
	for caseID, expected := range want {
		if expectations[caseID] != expected {
			t.Fatalf("case %s expects %s, want %s", caseID, expectations[caseID], expected)
		}
	}
	assertRelationChecks(t, report)
}

// TestNumericEveryRowOperatorCasesFollowTheContract pins the numeric every-*
// row cases: all rows inside hold, one outside refutes, an empty relation holds,
// a row without a value cannot be decided, and the partial-read policy decides
// whether a partial read with (or without) a counterexample settles the rule.
func TestNumericEveryRowOperatorCasesFollowTheContract(t *testing.T) {
	refutes := semantic.Operator{
		ID: "probe.every_price_within", Symbol: "every_price_within",
		Input: semantic.OperatorInputNumber, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
		RefutesOnSomeRows: true,
	}
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.order",
					Relations: []semantic.Relation{{
						ID: "probe.order.lines", Symbol: "lines",
						Target: "probe.order_line", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.order_line",
					Attributes: []semantic.Attribute{
						{ID: "probe.order_line.amount", TypeRef: "std.money"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.order.lines.prices_within", Symbol: "prices_within",
				Kind: semantic.ValidationOperator, Attribute: "probe.order_line.amount",
				Operator: "probe.every_price_within", Relation: "probe.order.lines",
				Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "0"}, {Name: "high", Value: "10"}},
			}},
			Operators: []semantic.Operator{refutes},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.every_price_within", Implementation: "tei.number.every-within"},
		},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.RelationDatasets) != 1 {
		t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
	}
	dataset := report.RelationDatasets[0]
	if dataset.Subject != "probe.order.lines.prices_within" {
		t.Fatalf("subject = %q", dataset.Subject)
	}
	// normal, boundary, abnormal, empty, null row, partial satisfying and
	// partial counterexample.
	if len(dataset.Cases) != 7 {
		t.Fatalf("cases = %d, want 7: %+v", len(dataset.Cases), dataset.Cases)
	}
	want := []string{
		modelcases.ExpectSatisfied,    // normal: every row inside
		modelcases.ExpectSatisfied,    // boundary: rows on 0 and 10
		modelcases.ExpectNotSatisfied, // one row above 10
		modelcases.ExpectSatisfied,    // empty relation
		modelcases.ExpectUndecided,    // a row holds no value
		modelcases.ExpectUndecided,    // partial: refutes does not settle the holding case
		modelcases.ExpectNotSatisfied, // partial: the counterexample settles it
	}
	for index, expected := range want {
		if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
			t.Fatalf("case %s expects %s, want %s", dataset.Cases[index].CaseID, got, expected)
		}
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
	}
	for _, check := range report.Verification.Checks {
		if !check.Agrees {
			t.Fatalf("case %s: expected %s got %s detail=%s", check.CaseID, check.Expected, check.Got, check.Detail)
		}
	}
}

// TestNumericEveryRowOperatorConfirmsOnSomeRows covers the dual partial-read
// statement: with `confirms on some rows`, a witnessed satisfying row settles a
// partly read relation, while a counterexample does not.
func TestNumericEveryRowOperatorConfirmsOnSomeRows(t *testing.T) {
	confirms := semantic.Operator{
		ID: "probe.every_price_within", Symbol: "every_price_within",
		Input: semantic.OperatorInputNumber, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
		ConfirmsOnSomeRows: true,
	}
	loaded := workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.order",
					Relations: []semantic.Relation{{
						ID: "probe.order.lines", Symbol: "lines",
						Target: "probe.order_line", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.order_line",
					Attributes: []semantic.Attribute{
						{ID: "probe.order_line.amount", TypeRef: "std.money"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.order.lines.prices_within", Symbol: "prices_within",
				Kind: semantic.ValidationOperator, Attribute: "probe.order_line.amount",
				Operator: "probe.every_price_within", Relation: "probe.order.lines",
				Inputs: []semantic.ValidationInputAssignment{{Name: "low", Value: "0"}, {Name: "high", Value: "10"}},
			}},
			Operators: []semantic.Operator{confirms},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.every_price_within", Implementation: "tei.number.every-within"},
		},
	}
	report, err := modelcases.Generate(loaded)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{
		5: modelcases.ExpectSatisfied, // partial read, witness seen
		6: modelcases.ExpectUndecided, // partial read, counterexample does not settle a confirms contract
	}
	if len(report.RelationDatasets) != 1 || len(report.RelationDatasets[0].Cases) < 7 {
		t.Fatalf("datasets = %+v", report.RelationDatasets)
	}
	for index, expected := range want {
		if got := report.RelationDatasets[0].Cases[index].Expectations[0].Expected; got != expected {
			t.Fatalf("case %d expects %s, want %s", index, got, expected)
		}
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
	}
}

// typedRowOperatorFixture builds one hand model for a typed every-* row
// operator: the target Data owns the constrained attribute, the relation reads
// its rows, and the operator contract is selected to the shipped implementation.
func typedRowOperatorFixture(implementation string, subjectType string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	operatorInput := semantic.OperatorInputText
	switch {
	case subjectType == "std.date":
		operatorInput = semantic.OperatorInputDate
	case subjectType == "std.boolean":
		operatorInput = semantic.OperatorInputTruth
	}
	declarations := []semantic.OperatorInputDeclaration{
		{Name: "value", Type: operatorInput, OfEachRow: true},
	}
	assignments := []semantic.ValidationInputAssignment{}
	if strings.HasPrefix(implementation, "tei.day.") {
		name := "cutoff"
		if strings.HasSuffix(implementation, "not-before") {
			// not-before names its cut-off input "deadline".
			name = "deadline"
		}
		declarations = append(declarations, semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputDate})
		assignments = append(assignments, semantic.ValidationInputAssignment{Name: name, Value: "2026-01-15"})
	}
	operator := semantic.Operator{
		ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
		Input: operatorInput, InputName: "value",
		Inputs:            declarations,
		RefutesOnSomeRows: true,
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.at", TypeRef: core.CanonicalID(subjectType)},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.at",
				Operator: operatorID, Relation: "probe.owner.rows",
				Inputs: assignments,
			}},
			Operators: []semantic.Operator{operator},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

func shortTypeName(implementation string) string {
	return strings.NewReplacer(".", "_", "-", "_").Replace(implementation)
}

// TestTypedEveryRowOperatorCasesFollowTheContract covers the date, text and
// truth every-* row operators. The expected answers come from the contract:
// every row inside holds, one row outside refutes, an empty relation holds, a
// row without a value and a row nobody read cannot be decided, and the
// refutes-on-some-rows statement settles a partial read only when the
// counterexample was seen.
func TestTypedEveryRowOperatorCasesFollowTheContract(t *testing.T) {
	cases := []struct {
		implementation string
		subjectType    string
		// boundary is true for the day operator, which has an inclusive limit.
		boundary bool
	}{
		{"tei.day.every-not-after", "std.date", true},
		{"tei.day.every-not-before", "std.date", true},
		{"tei.text.every-non-empty", "std.text", false},
		{"tei.truth.every-is-true", "std.boolean", false},
		{"tei.truth.every-is-false", "std.boolean", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.implementation, func(t *testing.T) {
			report, err := modelcases.Generate(typedRowOperatorFixture(testCase.implementation, testCase.subjectType))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) != 1 {
				t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{}
			if testCase.boundary {
				want = append(want, modelcases.ExpectSatisfied)
			}
			want = append(want,
				modelcases.ExpectSatisfied,    // normal
				modelcases.ExpectNotSatisfied, // one row outside
				modelcases.ExpectSatisfied,    // empty relation
				modelcases.ExpectUndecided,    // a row holds no value
				modelcases.ExpectUndecided,    // a row was not read
				modelcases.ExpectUndecided,    // partial read with satisfying rows (refutes does not settle)
				modelcases.ExpectNotSatisfied, // partial read with a counterexample
			)
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d: %+v", len(dataset.Cases), len(want), dataset.Cases)
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d (%s) expects %s, want %s", index, dataset.Cases[index].CaseID, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
			for _, check := range report.Verification.Checks {
				if !check.Agrees {
					t.Fatalf("case %s: expected %s got %s detail=%s", check.CaseID, check.Expected, check.Got, check.Detail)
				}
			}
		})
	}
}

// presenceRowOperatorFixture builds one hand model for a presence every-* row
// operator over a relation whose target Data owns one text attribute.
func presenceRowOperatorFixture(implementation string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.at", TypeRef: "std.text"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.at",
				Operator: operatorID, Relation: "probe.owner.rows",
			}},
			Operators: []semantic.Operator{{
				ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
				Input: semantic.OperatorInputPresence,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

// TestPresenceEveryRowOperatorCasesFollowTheContract covers every-present and
// every-absent: the required presence holds (satisfied), one row with the
// refused presence refutes, an empty relation holds, a row nobody read cannot
// be decided, and the refutes-on-some-rows statement settles a partial read
// only when the refused presence was seen.
func TestPresenceEveryRowOperatorCasesFollowTheContract(t *testing.T) {
	for _, implementation := range []string{"tei.presence.every-present", "tei.presence.every-absent"} {
		t.Run(implementation, func(t *testing.T) {
			report, err := modelcases.Generate(presenceRowOperatorFixture(implementation))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) != 1 {
				t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{
				modelcases.ExpectSatisfied,    // every row has the required presence
				modelcases.ExpectNotSatisfied, // one row has the refused presence
				modelcases.ExpectSatisfied,    // empty relation
				modelcases.ExpectUndecided,    // one row was not read
				modelcases.ExpectUndecided,    // partial read, refutes does not settle
				modelcases.ExpectNotSatisfied, // partial read, the refused row was seen
			}
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d: %+v", len(dataset.Cases), len(want), dataset.Cases)
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d (%s) expects %s, want %s", index, dataset.Cases[index].CaseID, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// numericSomeFixture builds one hand model for a numeric some-* row operator.
func numericSomeFixture(implementation string, policy string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	inputNames := []string{"value"}
	switch implementation {
	case "tei.number.some-above":
		inputNames = append(inputNames, "limit")
	case "tei.number.some-below":
		inputNames = append(inputNames, "floor")
	case "tei.number.some-outside":
		inputNames = append(inputNames, "low", "high")
	}
	inputs := []semantic.OperatorInputDeclaration{}
	for index, name := range inputNames {
		inputs = append(inputs, semantic.OperatorInputDeclaration{
			Name: name, Type: semantic.OperatorInputNumber, OfEachRow: index == 0,
		})
	}
	assignments := []semantic.ValidationInputAssignment{}
	switch implementation {
	case "tei.number.some-above":
		assignments = append(assignments, semantic.ValidationInputAssignment{Name: "limit", Value: "5"})
	case "tei.number.some-below":
		assignments = append(assignments, semantic.ValidationInputAssignment{Name: "floor", Value: "5"})
	case "tei.number.some-outside":
		assignments = append(assignments,
			semantic.ValidationInputAssignment{Name: "low", Value: "0"},
			semantic.ValidationInputAssignment{Name: "high", Value: "10"},
		)
	}
	operator := semantic.Operator{
		ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
		Input: semantic.OperatorInputNumber, InputName: "value",
		Inputs:             inputs,
		ConfirmsOnSomeRows: policy == "confirms",
		RefutesOnSomeRows:  policy == "refutes",
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.amount", TypeRef: "std.money"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.amount",
				Operator: operatorID, Relation: "probe.owner.rows",
				Inputs: assignments,
			}},
			Operators: []semantic.Operator{operator},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

// TestNumericSomeRowOperatorCasesFollowTheContract pins the numeric some-*
// cases: a witness holds, no witness refutes, an empty relation refutes, an
// unread row without a witness cannot be decided, and `confirms on some rows`
// makes a witnessed witness settle a partly read (or row-unread) relation.
func TestNumericSomeRowOperatorCasesFollowTheContract(t *testing.T) {
	implementations := []string{
		"tei.number.some-above",
		"tei.number.some-below",
		"tei.number.some-negative",
		"tei.number.some-zero",
		"tei.number.some-outside",
	}
	for _, implementation := range implementations {
		t.Run(implementation, func(t *testing.T) {
			report, err := modelcases.Generate(numericSomeFixture(implementation, "confirms"))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) != 1 {
				t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{
				modelcases.ExpectSatisfied,    // a witness holds
				modelcases.ExpectNotSatisfied, // no witness
				modelcases.ExpectNotSatisfied, // empty relation
				modelcases.ExpectUndecided,    // unread row without a witness
				modelcases.ExpectSatisfied,    // witness plus an unread row (confirms)
				modelcases.ExpectSatisfied,    // partial read with a witness (confirms)
				modelcases.ExpectUndecided,    // partial read without a witness
			}
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d: %+v", len(dataset.Cases), len(want), dataset.Cases)
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d (%s) expects %s, want %s", index, dataset.Cases[index].CaseID, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// TestNumericSomeRowOperatorRefutesOnSomeRows covers the other partial-read
// statement: without a witness among the rows read, a partly read relation is
// refuted, while a witness seen there stays undecided.
func TestNumericSomeRowOperatorRefutesOnSomeRows(t *testing.T) {
	report, err := modelcases.Generate(numericSomeFixture("tei.number.some-above", "refutes"))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.RelationDatasets) != 1 {
		t.Fatalf("relationDatasets = %+v", report.RelationDatasets)
	}
	dataset := report.RelationDatasets[0]
	want := []string{
		modelcases.ExpectSatisfied,    // a witness holds
		modelcases.ExpectNotSatisfied, // no witness
		modelcases.ExpectNotSatisfied, // empty relation
		modelcases.ExpectUndecided,    // unread row without a witness
		modelcases.ExpectUndecided,    // witness plus an unread row (refutes does not settle)
		modelcases.ExpectUndecided,    // partial read with a witness
		modelcases.ExpectNotSatisfied, // partial read without a witness (refutes)
	}
	if len(dataset.Cases) != len(want) {
		t.Fatalf("cases = %d, want %d", len(dataset.Cases), len(want))
	}
	for index, expected := range want {
		if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
			t.Fatalf("case %d expects %s, want %s", index, got, expected)
		}
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
	}
}

// typedSomeFixture builds one hand model for a date/text/truth some-* row
// operator with the given partial-read policy.
func typedSomeFixture(implementation string, policy string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	inputType := semantic.OperatorInputText
	switch {
	case strings.HasPrefix(implementation, "tei.day."):
		inputType = semantic.OperatorInputDate
	case strings.HasPrefix(implementation, "tei.truth."):
		inputType = semantic.OperatorInputTruth
	}
	declarations := []semantic.OperatorInputDeclaration{
		{Name: "value", Type: inputType, OfEachRow: true},
	}
	assignments := []semantic.ValidationInputAssignment{}
	switch {
	case strings.HasPrefix(implementation, "tei.day."):
		name := "cutoff"
		if strings.HasSuffix(implementation, "some-before") {
			name = "deadline"
		}
		declarations = append(declarations, semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputDate})
		assignments = append(assignments, semantic.ValidationInputAssignment{Name: name, Value: "2026-01-15"})
	case implementation == "tei.text.some-different-from":
		declarations = append(declarations, semantic.OperatorInputDeclaration{Name: "other", Type: semantic.OperatorInputText})
		assignments = append(assignments, semantic.ValidationInputAssignment{Name: "other", Value: "same"})
	}
	operator := semantic.Operator{
		ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
		Input: inputType, InputName: "value",
		Inputs:             declarations,
		ConfirmsOnSomeRows: policy == "confirms",
		RefutesOnSomeRows:  policy == "refutes",
	}
	subjectType := "std.date"
	if inputType == semantic.OperatorInputText {
		subjectType = "std.text"
	}
	if inputType == semantic.OperatorInputTruth {
		subjectType = "std.boolean"
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.at", TypeRef: core.CanonicalID(subjectType)},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.at",
				Operator: operatorID, Relation: "probe.owner.rows",
				Inputs: assignments,
			}},
			Operators: []semantic.Operator{operator},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

// TestTypedSomeRowOperatorCasesFollowTheContract covers the date, text and
// truth some-* operators with `confirms on some rows`: a witness holds, no
// witness refutes, a witnessed row settles even when another row was not read,
// and a partial read without a witness stays undecided.
func TestTypedSomeRowOperatorCasesFollowTheContract(t *testing.T) {
	implementations := []string{
		"tei.day.some-after",
		"tei.day.some-before",
		"tei.text.some-empty",
		"tei.text.some-different-from",
		"tei.truth.some-is-true",
		"tei.truth.some-is-false",
	}
	for _, implementation := range implementations {
		t.Run(implementation, func(t *testing.T) {
			report, err := modelcases.Generate(typedSomeFixture(implementation, "confirms"))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{
				modelcases.ExpectSatisfied,    // a witness holds
				modelcases.ExpectNotSatisfied, // no witness
				modelcases.ExpectNotSatisfied, // empty relation
				modelcases.ExpectUndecided,    // unread row without a witness
				modelcases.ExpectSatisfied,    // witness plus an unread row (confirms)
				modelcases.ExpectSatisfied,    // partial read with a witness (confirms)
				modelcases.ExpectUndecided,    // partial read without a witness
			}
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d", len(dataset.Cases), len(want))
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d (%s) expects %s, want %s", index, dataset.Cases[index].CaseID, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// presenceSomeFixture builds one hand model for a presence some-* row operator.
func presenceSomeFixture(implementation string, policy string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.at", TypeRef: "std.text"},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.at",
				Operator: operatorID, Relation: "probe.owner.rows",
			}},
			Operators: []semantic.Operator{{
				ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
				Input: semantic.OperatorInputPresence,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				ConfirmsOnSomeRows: policy == "confirms",
				RefutesOnSomeRows:  policy == "refutes",
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

// TestPresenceSomeRowOperatorCasesFollowTheContract covers some-present and
// some-absent with both partial-read statements.
func TestPresenceSomeRowOperatorCasesFollowTheContract(t *testing.T) {
	cases := []struct {
		implementation string
		policy         string
		want           []string
	}{
		{
			implementation: "tei.presence.some-present",
			policy:         "confirms",
			want: []string{
				modelcases.ExpectSatisfied, modelcases.ExpectNotSatisfied, modelcases.ExpectNotSatisfied,
				modelcases.ExpectUndecided, modelcases.ExpectSatisfied, modelcases.ExpectSatisfied,
				modelcases.ExpectUndecided,
			},
		},
		{
			implementation: "tei.presence.some-present",
			policy:         "refutes",
			want: []string{
				modelcases.ExpectSatisfied, modelcases.ExpectNotSatisfied, modelcases.ExpectNotSatisfied,
				modelcases.ExpectUndecided, modelcases.ExpectUndecided, modelcases.ExpectUndecided,
				modelcases.ExpectNotSatisfied,
			},
		},
		{
			implementation: "tei.presence.some-absent",
			policy:         "confirms",
			want: []string{
				modelcases.ExpectSatisfied, modelcases.ExpectNotSatisfied, modelcases.ExpectNotSatisfied,
				modelcases.ExpectUndecided, modelcases.ExpectSatisfied, modelcases.ExpectSatisfied,
				modelcases.ExpectUndecided,
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.implementation+"/"+testCase.policy, func(t *testing.T) {
			report, err := modelcases.Generate(presenceSomeFixture(testCase.implementation, testCase.policy))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			if len(dataset.Cases) != len(testCase.want) {
				t.Fatalf("cases = %d, want %d", len(dataset.Cases), len(testCase.want))
			}
			for index, expected := range testCase.want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d expects %s, want %s", index, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// anyRowFixture builds one hand model for an any-typed row operator with a
// constant `other` value.
func anyRowFixture(implementation string, policy string, subjectType string, otherLiteral string) workspace.Result {
	operatorID := core.CanonicalID("probe." + shortTypeName(implementation))
	operator := semantic.Operator{
		ID: operatorID, Symbol: strings.TrimPrefix(implementation, "tei."),
		Input: semantic.OperatorInputAny,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputAny, OfEachRow: true},
			{Name: "other", Type: semantic.OperatorInputAny},
		},
		ConfirmsOnSomeRows: policy == "confirms",
		RefutesOnSomeRows:  policy == "refutes",
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.owner",
					Relations: []semantic.Relation{{
						ID: "probe.owner.rows", Symbol: "rows",
						Target: "probe.row", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "probe.row",
					Attributes: []semantic.Attribute{
						{ID: "probe.row.at", TypeRef: core.CanonicalID(subjectType)},
					},
				},
			},
			Validations: []semantic.Validation{{
				ID: "probe.owner.rows.rule", Symbol: "rule",
				Kind: semantic.ValidationOperator, Attribute: "probe.row.at",
				Operator: operatorID, Relation: "probe.owner.rows",
				Inputs: []semantic.ValidationInputAssignment{{Name: "other", Value: otherLiteral}},
			}},
			Operators: []semantic.Operator{operator},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: string(operatorID), Implementation: implementation},
		},
	}
}

// TestAnyEveryRowOperatorCasesFollowTheContract covers the any-typed every-*
// operators: same-as and different-from over a constant other value.
func TestAnyEveryRowOperatorCasesFollowTheContract(t *testing.T) {
	cases := []struct {
		implementation string
		policy         string
		subjectType    string
		other          string
	}{
		{"tei.any.every-same-as", "refutes", "std.text", `"same"`},
		{"tei.any.every-different-from", "confirms", "std.text", `"same"`},
		{"tei.any.every-same-as", "refutes", "std.money", `5`},
	}
	for _, testCase := range cases {
		t.Run(testCase.implementation+"/"+testCase.subjectType, func(t *testing.T) {
			report, err := modelcases.Generate(anyRowFixture(testCase.implementation, testCase.policy, testCase.subjectType, testCase.other))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{
				modelcases.ExpectSatisfied,    // every row satisfies
				modelcases.ExpectNotSatisfied, // every row is a counterexample
				modelcases.ExpectSatisfied,    // empty relation
				modelcases.ExpectUndecided,    // a row was not read
				partialExpectationForTest(testCase.policy, false),
				partialExpectationForTest(testCase.policy, true),
			}
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d", len(dataset.Cases), len(want))
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d expects %s, want %s", index, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// partialExpectationForTest mirrors the contract composition for partial reads.
func partialExpectationForTest(policy string, counterexample bool) string {
	if counterexample && policy == "refutes" {
		return modelcases.ExpectNotSatisfied
	}
	if !counterexample && policy == "confirms" {
		return modelcases.ExpectSatisfied
	}
	return modelcases.ExpectUndecided
}

// someExpectationForTest mirrors the contract composition for some-* reads.
func someExpectationForTest(policy string, witnessSeen bool) string {
	if witnessSeen && policy == "confirms" {
		return modelcases.ExpectSatisfied
	}
	if !witnessSeen && policy == "refutes" {
		return modelcases.ExpectNotSatisfied
	}
	return modelcases.ExpectUndecided
}

// TestAnySomeRowOperatorCasesFollowTheContract covers the any-typed some-*
// operators.
func TestAnySomeRowOperatorCasesFollowTheContract(t *testing.T) {
	cases := []struct {
		implementation string
		policy         string
		subjectType    string
		other          string
	}{
		{"tei.any.some-same-as", "confirms", "std.text", `"same"`},
		{"tei.any.some-different-from", "confirms", "std.boolean", `true`},
	}
	for _, testCase := range cases {
		t.Run(testCase.implementation+"/"+testCase.subjectType, func(t *testing.T) {
			report, err := modelcases.Generate(anyRowFixture(testCase.implementation, testCase.policy, testCase.subjectType, testCase.other))
			if err != nil {
				t.Fatal(err)
			}
			if len(report.RelationDatasets) == 0 {
				t.Fatalf("no relation datasets: %+v", report.Findings)
			}
			dataset := report.RelationDatasets[0]
			want := []string{
				modelcases.ExpectSatisfied,    // a witness holds
				modelcases.ExpectNotSatisfied, // no witness
				modelcases.ExpectNotSatisfied, // empty relation
				modelcases.ExpectUndecided,    // unread row without a witness
				modelcases.ExpectSatisfied,    // witness plus an unread row (confirms)
				modelcases.ExpectSatisfied,    // partial read with a witness
				modelcases.ExpectUndecided,    // partial read without a witness
			}
			if len(dataset.Cases) != len(want) {
				t.Fatalf("cases = %d, want %d", len(dataset.Cases), len(want))
			}
			for index, expected := range want {
				if got := dataset.Cases[index].Expectations[0].Expected; got != expected {
					t.Fatalf("case %d expects %s, want %s", index, got, expected)
				}
			}
			if report.Verification.Disagrees != 0 {
				t.Fatalf("verification disproved a row expectation: %+v", report.Findings)
			}
		})
	}
}

// atMostLengthFixture builds one hand model for a text at-most-length rule:
// the note Data owns the subject and the rule assigns the limit value.
func atMostLengthFixture(limitValue string) workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "probe",
			Data: []semantic.Data{
				{
					ID: "probe.note",
					Attributes: []semantic.Attribute{
						{ID: "probe.note.text", TypeRef: "std.text"},
						{ID: "probe.note.length", TypeRef: "std.integer"},
					},
				},
			},
			Validations: []semantic.Validation{
				{
					ID: "probe.note.short_enough", Symbol: "short_enough", Kind: semantic.ValidationOperator,
					Attribute: "probe.note.text", Operator: "probe.at_most_length",
					Inputs: []semantic.ValidationInputAssignment{{Name: "limit", Value: limitValue}},
				},
			},
			Operators: []semantic.Operator{{
				ID: "probe.at_most_length", Symbol: "at_most_length",
				Input: semantic.OperatorInputText,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputText},
					{Name: "limit", Type: semantic.OperatorInputNumber},
				},
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "probe.at_most_length", Implementation: "tei.text.at-most-length"},
		},
	}
}

// TestTextAtMostLengthRuleCasesFollowTheContract pins the cases of a
// text at-most-length rule: the exact declared count holds, the empty text
// holds, one character more is the counterexample, and a record without a value
// is undecided.
func TestTextAtMostLengthRuleCasesFollowTheContract(t *testing.T) {
	report, err := modelcases.Generate(atMostLengthFixture("5"))
	if err != nil {
		t.Fatal(err)
	}
	notes := map[string]int{}
	for _, dataset := range report.Datasets {
		for _, c := range dataset.Cases {
			for _, expectation := range c.Expectations {
				if expectation.RuleID == "probe.note.short_enough" {
					notes[c.Class+" "+expectation.Expected]++
				}
			}
		}
	}
	if notes["boundary "+modelcases.ExpectSatisfied] != 2 {
		t.Fatalf("boundary cases = %v", notes)
	}
	if notes["abnormal "+modelcases.ExpectNotSatisfied] != 1 {
		t.Fatalf("abnormal cases = %v", notes)
	}
	if notes["undecided "+modelcases.ExpectUndecided] != 1 {
		t.Fatalf("undecided cases = %v", notes)
	}
	if report.Verification.Disagrees != 0 {
		t.Fatalf("verification disproved a case: %+v", report.Findings)
	}
	for _, check := range report.Verification.Checks {
		if check.RuleID == "probe.note.short_enough" && !check.Agrees {
			t.Fatalf("case %s: expected %s got %s detail=%s", check.CaseID, check.Expected, check.Got, check.Detail)
		}
	}
	// The counterexample must actually carry six characters: a case that says
	// "one more" while writing a different text would be an empty check.
	for _, dataset := range report.Datasets {
		for _, c := range dataset.Cases {
			for _, expectation := range c.Expectations {
				if expectation.RuleID != "probe.note.short_enough" || expectation.Expected != modelcases.ExpectNotSatisfied {
					continue
				}
				found := false
				for _, cell := range c.Cells {
					if len([]rune(cell.Value)) == 6 {
						found = true
					}
				}
				if !found {
					t.Fatalf("counterexample cells = %+v, want a six-character text", c.Cells)
				}
			}
		}
	}
}

// TestTextAtMostLengthAttributeReferenceIsReported is the negative control:
// a limit read from another attribute is named as not derived instead of being
// silently treated as a constant.
func TestTextAtMostLengthAttributeReferenceIsReported(t *testing.T) {
	report, err := modelcases.Generate(atMostLengthFixture("probe.note.length"))
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, finding := range report.Findings {
		if finding.Code == modelcases.FindingRuleNotDerived && finding.Subject == "probe.note.short_enough" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("attribute-reference limit was not reported: %+v", report.Findings)
	}
	for _, dataset := range report.Datasets {
		for _, c := range dataset.Cases {
			for _, expectation := range c.Expectations {
				if expectation.RuleID == "probe.note.short_enough" && expectation.Expected != modelcases.ExpectNotDerived {
					t.Fatalf("attribute-reference limit produced a derived case: %+v", expectation)
				}
			}
		}
	}
}
