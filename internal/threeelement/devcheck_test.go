package threeelement

import (
	"encoding/json"
	"testing"
)

// The dev check runs the whole development-support cycle on one model. These
// expectations are written from what a gate a team runs repeatedly needs — a clear
// verdict, a reason for it, and an honest list of what it did not judge — not from
// the function's output.

// A sound model runs every step and reports clean.
func TestDevCheckRunsEveryStepOnASoundModel(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if len(report.Steps) != len(DevCheckSteps()) {
		t.Fatalf("%d step(s), want %d", len(report.Steps), len(DevCheckSteps()))
	}
	// The steps run in cycle order, so a reader knows what happened in what order.
	for i, step := range DevCheckSteps() {
		if report.Steps[i].Step != step {
			t.Fatalf("step %d is %q, want %q", i, report.Steps[i].Step, step)
		}
	}
	for _, step := range report.Steps {
		if !step.OK {
			t.Fatalf("a sound model failed the %s step: %s", step.Step, step.Detail)
		}
		if step.Detail == "" {
			t.Fatalf("the %s step states no detail", step.Step)
		}
	}
	if !report.Clean {
		t.Fatalf("a sound model is not reported as clean")
	}
	if report.ErrorFindings != 0 || report.RowViolations != 0 {
		t.Fatalf("errorFindings %d, rowViolations %d, want 0 each",
			report.ErrorFindings, report.RowViolations)
	}
	if report.SchemaVersion == "" {
		t.Fatalf("the report names no schema version")
	}
}

// A model with an error makes the gate fail, and the failing step is named.
func TestDevCheckFailsOnAModelWithAnError(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.Clean {
		t.Fatalf("a model with an unresolvable operation target is reported as clean")
	}
	if report.ErrorFindings == 0 {
		t.Fatalf("the error is not counted")
	}
	// The validate step is the one that carries the error verdict.
	for _, step := range report.Steps {
		if step.Step != DevCheckStepValidate {
			continue
		}
		if step.OK {
			t.Fatalf("validate reports OK on a model with an error")
		}
	}
}

// The row step runs on the generator's own output, so it proves nothing about
// uniqueness, and the report says so rather than counting it as a pass.
func TestDevCheckSaysTheRowStepProvesNothing(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	var rowStep *DevCheckStepResult
	for i := range report.Steps {
		if report.Steps[i].Step == DevCheckStepCheckRows {
			rowStep = &report.Steps[i]
		}
	}
	if rowStep == nil {
		t.Fatalf("the check-rows step did not run")
	}
	if !rowStep.ProvesNothing {
		t.Fatalf("the row step on a generated set is marked as proving something")
	}
	// And the run's limits say the clean flag rests on validation alone.
	stated := false
	for _, limit := range report.AuthorityLimits {
		if limit == "the-row-step-proved-nothing-about-uniqueness-so-clean-rests-on-validation-alone" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the run does not say the row step proved nothing: %v", report.AuthorityLimits)
	}
}

// A blocked obligation is counted separately: it is a declaration that needs data,
// not a structural defect, so it must not clear the clean flag on its own.
func TestDevCheckCountsBlockedObligationsSeparately(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "r", TargetID: "ghost", Kind: "many-to-one"},
		},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	// The dangling relation is a warning, not an error, so the gate stays clean; the
	// blocked obligation is reported separately.
	if report.ErrorFindings != 0 {
		t.Fatalf("errorFindings = %d, want 0 (a dangling relation is a warning)",
			report.ErrorFindings)
	}
	if report.BlockedObligations == 0 {
		t.Fatalf("a dangling relation produced no blocked obligation")
	}
}

// Every step must be recorded even when a later step could not run: the report is
// all-or-nothing on error, so a caller never sees a half-run that looks complete.
func TestDevCheckRefusesANonPositiveRowCount(t *testing.T) {
	for _, count := range []int{0, -1} {
		if _, err := RunDevCheck(NewThreeElementModel("probe", "Probe"), count); err == nil {
			t.Fatalf("row count %d was accepted", count)
		}
	}
}

// The limits are stated as data, so a caller can compare two runs without prose.
func TestDevCheckStatesItsLimits(t *testing.T) {
	report, err := RunDevCheck(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	published := DevCheckNotCoveredValues()
	if len(report.NotCovered) != len(published) {
		t.Fatalf("notCovered = %v, want %d values", report.NotCovered, len(published))
	}
	for _, want := range published {
		found := false
		for _, stated := range report.NotCovered {
			if stated == want {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered does not name %q", want)
		}
	}
	// The claim that matters most, named by its literal.
	if DevCheckNotCoveredMeaning != "model-meaning" {
		t.Fatalf("unexpected meaning limit %q", DevCheckNotCoveredMeaning)
	}
	if DevCheckNotCoveredTestExecution != "test-execution" {
		t.Fatalf("unexpected test-execution limit %q", DevCheckNotCoveredTestExecution)
	}
	if DevCheckNotCoveredRuntime != "runtime-state" {
		t.Fatalf("unexpected runtime limit %q", DevCheckNotCoveredRuntime)
	}
	if DevCheckNotCoveredRowEvidence != "row-evidence-from-real-data" {
		t.Fatalf("unexpected row-evidence limit %q", DevCheckNotCoveredRowEvidence)
	}
	if DevCheckNotCoveredNonKeyObligations != "declaration-obligations" {
		t.Fatalf("unexpected non-key limit %q", DevCheckNotCoveredNonKeyObligations)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatalf("the run states no authority limit")
	}
}

// The cycle's own document version is pinned by its literal.
func TestDevCheckDocumentVersionIsPinned(t *testing.T) {
	report, err := RunDevCheck(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.SchemaVersion != "tei.three-element.dev-check/v0" {
		t.Fatalf("schemaVersion = %q", report.SchemaVersion)
	}
}

// The step vocabulary is closed and every step is run.
func TestDevCheckStepsAreClosedAndAllRun(t *testing.T) {
	published := map[string]bool{}
	for _, step := range DevCheckSteps() {
		published[step] = true
	}
	if len(published) != 5 {
		t.Fatalf("DevCheckSteps has %d values, want 5", len(published))
	}
	// The five literals, named so a rename is visible.
	if DevCheckStepValidate != "validate" || DevCheckStepDiagnose != "diagnose" ||
		DevCheckStepObligations != "obligations" || DevCheckStepTestData != "test-data" ||
		DevCheckStepCheckRows != "check-rows" {
		t.Fatalf("unexpected step vocabulary")
	}

	report, err := RunDevCheck(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	seen := map[string]bool{}
	for _, step := range report.Steps {
		if !published[step.Step] {
			t.Errorf("emitted step %q is not in DevCheckSteps()", step.Step)
		}
		seen[step.Step] = true
	}
	for _, step := range DevCheckSteps() {
		if !seen[step] {
			t.Errorf("published step %q never ran", step)
		}
	}
}

// The steps are an array on the wire, and the report is deterministic across runs.
func TestDevCheckIsDeterministicAndArraysAreArrays(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	first, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	second, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if first.Clean != second.Clean || first.ErrorFindings != second.ErrorFindings ||
		first.RowViolations != second.RowViolations {
		t.Fatalf("two runs disagree: %+v vs %+v", first, second)
	}
	if len(first.Steps) != len(second.Steps) {
		t.Fatalf("two runs disagree in step count")
	}

	encoded, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["steps"].([]any)
	if !ok || len(list) != len(first.Steps) {
		t.Fatalf("steps is %v, want an array of %d", decoded["steps"], len(first.Steps))
	}
}

// The check does not modify the model it reads.
func TestDevCheckLeavesTheModelUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	before := ModelFingerprint(model)
	if _, err := RunDevCheck(model, 2); err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if after := ModelFingerprint(model); after != before {
		t.Fatalf("the model changed: %s -> %s", before, after)
	}
}

// A supplied row set makes the row step evidence: it judges data the generator did
// not produce, so its key verdict is about that data rather than about the
// generator. This is the difference the generated form cannot give.
func TestDevCheckOnSuppliedRowsMakesTheRowStepEvidence(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	// A set the developer wrote, with a duplicate key the generator would never make.
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
		},
	}

	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.RowViolations == 0 {
		t.Fatalf("a duplicate key in a supplied set was not detected")
	}
	if report.Clean {
		t.Fatalf("a run with a row violation is reported as clean")
	}
	// The row step ran and established something: it is NOT marked vacuous.
	for _, step := range report.Steps {
		if step.Step != DevCheckStepCheckRows {
			continue
		}
		if step.ProvesNothing {
			t.Fatalf("a supplied-set row step is marked as proving nothing")
		}
	}
	// The test-data step says it read a supplied set rather than generating one.
	for _, step := range report.Steps {
		if step.Step != DevCheckStepTestData {
			continue
		}
		if !containsStr(step.Detail, "supplied") {
			t.Fatalf("the test-data step does not say the set was supplied: %q", step.Detail)
		}
	}
	// And the limit says which claim the row step now supports.
	stated := false
	for _, limit := range report.AuthorityLimits {
		if limit == "the-row-step-judged-a-supplied-set-so-its-key-verdict-is-evidence-about-that-data" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the run does not say the row step judged a supplied set: %v", report.AuthorityLimits)
	}
}

// Supplying the generator's own output does not launder provenance: the row step
// remains vacuous, because the generator made the keys distinct.
func TestDevCheckOnSuppliedGeneratorOutputStaysVacuous(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	generated, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	report, err := RunDevCheckOnRows(model, 2, generated)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	for _, step := range report.Steps {
		if step.Step != DevCheckStepCheckRows {
			continue
		}
		if !step.ProvesNothing {
			t.Fatalf("a pasted generator set is marked as proving something")
		}
	}
}

// The supplied form refuses a non-positive row count like the generated form.
func TestDevCheckOnRowsRefusesANonPositiveRowCount(t *testing.T) {
	for _, count := range []int{0, -1} {
		if _, err := RunDevCheckOnRows(NewThreeElementModel("probe", "Probe"), count,
			GeneratedDataset{}); err == nil {
			t.Fatalf("row count %d was accepted", count)
		}
	}
}

// A supplied set that settles nothing because it has no rows must not read as clean
// evidence: the obligations are not evaluable and the report says so.
func TestDevCheckOnEmptySuppliedSetSettlesNothing(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	report, err := RunDevCheckOnRows(model, 2, GeneratedDataset{SchemaVersion: "hand-written"})
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	for _, step := range report.Steps {
		if step.Step != DevCheckStepCheckRows {
			continue
		}
		if !containsStr(step.Detail, "0 not evaluable") &&
			!containsStr(step.Detail, "not evaluable") {
			t.Fatalf("an empty supplied set does not report not-evaluable obligations: %q", step.Detail)
		}
	}
}

// `clean` means nothing blocks a merge, not that nothing was reported. A model with
// a warning and a blocked obligation is clean by that definition, so the report must
// disclose both counts — otherwise a consumer reading only the flag believes nothing
// was found.
func TestDevCheckDisclosesWhatCleanIgnores(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		// A relation with no target resolves to nothing: a warning, and a blocked
		// obligation. Neither is an error, so neither clears `clean`.
		Relations: []DataRelation{{ID: "r", TargetID: "ghost", Kind: "many-to-one"}},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.ErrorFindings != 0 {
		t.Fatalf("errorFindings = %d, want 0 (a dangling relation is a warning)", report.ErrorFindings)
	}
	if report.WarningFindings == 0 {
		t.Fatalf("warningFindings = 0, but the model has a warning")
	}
	sawValidate := ""
	for _, step := range report.Steps {
		if step.Step == DevCheckStepValidate {
			sawValidate = step.Detail
		}
	}
	if sawValidate == "" {
		t.Fatalf("the validate step states nothing")
	}
	if !report.Clean {
		t.Fatalf("a model with only a warning and a blocked obligation is not clean; " +
			"clean is about errors and row violations")
	}
	if report.BlockedObligations == 0 {
		t.Fatalf("blockedObligations = 0, but the model states one")
	}
	// The meaning of the flag is stated as data, so a consumer that reads only the
	// limits learns what it does not cover.
	stated := false
	for _, limit := range report.AuthorityLimits {
		if limit == "clean-means-nothing-blocks-a-merge-not-that-nothing-was-reported" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the report does not state what clean means: %v", report.AuthorityLimits)
	}
}

// A model with an error is not clean, and the error count is what says so.
func TestDevCheckCleanRestsOnErrorsNotWarnings(t *testing.T) {
	clean := NewThreeElementModel("clean", "Clean")
	cleanReport, err := RunDevCheck(clean, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if !cleanReport.Clean || cleanReport.WarningFindings != 0 {
		t.Fatalf("an empty model: clean=%v warnings=%d", cleanReport.Clean, cleanReport.WarningFindings)
	}

	broken := NewThreeElementModel("broken", "Broken")
	broken.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}
	brokenReport, err := RunDevCheck(broken, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if brokenReport.Clean {
		t.Fatalf("a model with an error is clean")
	}
	if brokenReport.ErrorFindings == 0 {
		t.Fatalf("the error is not counted")
	}
}

// The two count fields are derived from validate, so they cannot disagree with it.
func TestDevCheckCountsMatchValidate(t *testing.T) {
	for _, model := range []ThreeElementModel{
		NewThreeElementModel("empty", "Empty"),
		func() ThreeElementModel {
			m := NewThreeElementModel("warn", "Warn")
			m.DataElements = []DataElement{{ID: "order", Name: "Order",
				Relations: []DataRelation{{ID: "r", TargetID: "ghost", Kind: "many-to-one"}}}}
			return m
		}(),
		func() ThreeElementModel {
			m := NewThreeElementModel("err", "Err")
			m.FunctionElements = []FunctionElement{{ID: "f", Name: "F",
				Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}
			return m
		}(),
	} {
		report, err := RunDevCheck(model, 2)
		if err != nil {
			t.Fatalf("%s: dev check: %v", model.ModelID, err)
		}
		validation := ValidateModel(model)
		if report.ErrorFindings != validation.ErrorCount {
			t.Errorf("%s: errorFindings %d, validate %d",
				model.ModelID, report.ErrorFindings, validation.ErrorCount)
		}
		if report.WarningFindings != validation.WarningCount {
			t.Errorf("%s: warningFindings %d, validate %d",
				model.ModelID, report.WarningFindings, validation.WarningCount)
		}
	}
}

// The report must not carry two opposite claims about the same step. The vacuity
// limit was once stated unconditionally, so a run that judged a supplied set carried
// both "the row check runs on generated candidates so its verdict is vacuous" and
// "the row step judged a supplied set so its verdict is evidence". A consumer reading
// the limits was told both things at once.
func TestDevCheckDoesNotStateOppositeClaimsAboutTheRowStep(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	// Generated form: the row verdict is vacuous, and the report must say exactly that.
	generated, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	for _, limit := range generated.AuthorityLimits {
		if containsStr(limit, "evidence-about-that-data") {
			t.Fatalf("the generated form claims the row step judged a supplied set: %q", limit)
		}
	}
	// Supplied form: the row verdict is evidence, and the report must NOT say vacuous.
	supplied := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-2"}}},
		},
	}
	report, err := RunDevCheckOnRows(model, 2, supplied)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	for _, limit := range report.AuthorityLimits {
		// Check the CLAIM, not a spelling: any limit saying the verdict was vacuous is
		// the contradiction here, whatever word it uses for "run".
		if containsStr(limit, "vacuous") {
			t.Fatalf("the supplied form still claims the row verdict was vacuous: %q", limit)
		}
	}

	// And the two sets are exactly one of each: a run never carries both, and a run
	// always carries one, so a consumer cannot read silence as "nothing to know".
	for _, tc := range []struct {
		name   string
		limits []string
	}{
		{"generated", generated.AuthorityLimits},
		{"supplied", report.AuthorityLimits},
	} {
		vacuous := false
		for _, limit := range tc.limits {
			if containsStr(limit, "vacuous") {
				vacuous = true
			}
		}
		evidence := false
		for _, limit := range tc.limits {
			if containsStr(limit, "evidence-about-that-data") {
				evidence = true
			}
		}
		if vacuous && evidence {
			t.Fatalf("%s: both claims present", tc.name)
		}
		if !vacuous && !evidence {
			t.Fatalf("%s: neither claim present, so the row step's standing is unstated", tc.name)
		}
	}
}

// The test-data step counts values from the rows, not from the generator's Summary.
// A supplied document carries whatever Summary it carries — for the flat shape,
// nothing — so reading it reported "0 value(s)" for a set that plainly had values.
func TestDevCheckCountsSuppliedValuesFromTheRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
			{ID: "name", Name: "Name", Type: "text"},
		},
		CompositeKey: []string{"customerId"},
	}}
	// A supplied set with two rows of two attributes each: four values. The Summary is
	// left empty, which is what the flat loader produces.
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-1"}, {Attribute: "name", Value: "Ada"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-2"}, {Attribute: "name", Value: "Bob"}}},
		},
	}

	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	detail := ""
	for _, step := range report.Steps {
		if step.Step == DevCheckStepTestData {
			detail = step.Detail
		}
	}
	if !containsStr(detail, "4 value(s)") {
		t.Fatalf("the test-data step says %q, want it to count 4 values from the rows", detail)
	}
}

// RowsPerData is zero for a supplied set, because that number was never used, and the
// report states which form ran so zero is not read as "no rows requested".
func TestDevCheckStatesWhichRowFormRan(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	generated, err := RunDevCheck(model, 4)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if generated.RowSetSupplied {
		t.Fatalf("the generated form reports a supplied set")
	}
	if generated.RowsPerData != 4 {
		t.Fatalf("rowsPerData = %d, want 4", generated.RowsPerData)
	}

	supplied := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
		},
	}
	report, err := RunDevCheckOnRows(model, 4, supplied)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if !report.RowSetSupplied {
		t.Fatalf("the supplied form does not report itself")
	}
	if report.RowsPerData != 0 {
		t.Fatalf("rowsPerData = %d for a supplied set, want 0: that count shaped nothing",
			report.RowsPerData)
	}
}

// The counts and the form are independent: a supplied set still records the
// obligations it judged, so zero RowsPerData does not mean the run did nothing.
func TestDevCheckSuppliedStillJudgesObligations(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	supplied := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
		},
	}
	report, err := RunDevCheckOnRows(model, 2, supplied)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.RowsPerData != 0 {
		t.Fatalf("rowsPerData = %d, want 0", report.RowsPerData)
	}
	// The duplicate key must still be found, so the zero did not disable the check.
	if report.RowViolations == 0 {
		t.Fatalf("a duplicate key in a supplied set was not detected")
	}
}

// Clean and MergeBlocking answer different questions, and a gate needs both. A model
// whose cross reference names an element that does not exist is not "broken" — no
// error diagnostic — but merging it would land a claim that resolves to nothing. The
// earlier version of this report only had `clean` plus a separate count, leaving a
// consumer to decide for itself what the count meant.
func TestDevCheckSeparatesCleanFromMergeBlocking(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CrossReferences = []CrossReference{
		{ID: "x-bad", Kind: "function-to-data", FromKind: "function", FromID: "submit",
			ToKind: "data", ToID: "absent", Directed: true},
	}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	// A dangling cross reference is a warning, not an error, so nothing is broken.
	if report.ErrorFindings != 0 {
		t.Fatalf("a dangling cross reference is reported as an error: %d", report.ErrorFindings)
	}
	if !report.Clean {
		t.Fatalf("a model with no error is not clean")
	}
	// But it does state a declaration it cannot settle, so merging it lands a claim
	// that resolves to nothing.
	if report.BlockedObligations == 0 {
		t.Fatalf("a dangling cross reference produced no blocked obligation")
	}
	if !report.MergeBlocking {
		t.Fatalf("a model with a blocked obligation is not merge-blocking; " +
			"a gate branching on clean alone would merge it")
	}
	// The two fields differ on this model — clean is true and mergeBlocking is true —
	// which is the case the distinction exists for: not broken, but not mergeable
	// either.
	if report.Clean != true || report.MergeBlocking != true {
		t.Fatalf("clean=%v mergeBlocking=%v, want both true on a model that is not broken "+
			"but states a claim it cannot settle", report.Clean, report.MergeBlocking)
	}
}

// A model whose declarations all resolve is neither broken nor merge-blocking.
func TestDevCheckASoundModelIsNotMergeBlocking(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if !report.Clean {
		t.Fatalf("a sound model is not clean")
	}
	if report.MergeBlocking {
		t.Fatalf("a sound model is merge-blocking")
	}
	if report.BlockedObligations != 0 {
		t.Fatalf("blockedObligations = %d, want 0", report.BlockedObligations)
	}
}

// An error makes the model both unclean and merge-blocking: a broken model must not be
// merged either.
func TestDevCheckAnErrorIsMergeBlockingToo(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.Clean {
		t.Fatalf("a model with an error is clean")
	}
	// The operation's target does not resolve, so the model also states a blocked
	// obligation. Either way it must not be mergeable.
	if !report.MergeBlocking {
		t.Fatalf("a model with an unresolvable declaration is not merge-blocking")
	}
}

// A gate that cannot see a finding its own child step produced is the failure this
// report exists to avoid. The row check names cells whose attribute the model does not
// declare and cells whose value cannot be read as the declared type; neither was
// reaching dev-check, so a set with a type mismatch was reported as `clean: true` and
// the check-rows line said only "0 violated".
func TestDevCheckCarriesTheRowCheckFindingsIntoItsReport(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: "not-a-number"},
				{Attribute: "nickname", Value: "x"}, // not declared
			}},
		},
	}

	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.TypeMismatches == 0 {
		t.Fatalf("the type mismatch the row check found does not reach the report")
	}
	if report.UndeclaredAttributes == 0 {
		t.Fatalf("the undeclared attribute the row check found does not reach the report")
	}

	// The check-rows step line must name them, because a reader comparing that line to
	// the row check would otherwise see "0 violated" and conclude the set was fine.
	var detail string
	for _, step := range report.Steps {
		if step.Step == DevCheckStepCheckRows {
			detail = step.Detail
		}
	}
	if detail == "" {
		t.Fatalf("the report has no check-rows step")
	}
	if !containsStr(detail, "type mismatch") {
		t.Fatalf("the check-rows line does not name the type mismatch: %q", detail)
	}
	if !containsStr(detail, "undeclared attribute") {
		t.Fatalf("the check-rows line does not name the undeclared attribute: %q", detail)
	}
}

// A set with none of these findings says nothing about them, so a clean run stays
// readable and the counts are meaningful rather than always present.
func TestDevCheckReportsNoRowFindingsForASoundSet(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
			{ID: "name", Name: "Name", Type: "text"},
		},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.TypeMismatches != 0 || report.UndeclaredAttributes != 0 {
		t.Fatalf("a sound set reported findings: mismatches=%d undeclared=%d",
			report.TypeMismatches, report.UndeclaredAttributes)
	}
	for _, step := range report.Steps {
		if step.Step == DevCheckStepCheckRows && containsStr(step.Detail, "mismatch") {
			t.Fatalf("a sound set's step line names a mismatch: %q", step.Detail)
		}
	}
}

// The gate refuses on a blocked obligation — a claim the MODEL states and cannot
// settle. A row finding is a fact about the DATA that was judged, so it does not refuse
// the model. That is defensible, but silent: a caller running
// `-gate -rows-file my-data.json` who sees exit 0 beside a named type mismatch has no
// way to know the gate did not weigh it. The report has to say which side of that line
// the row findings fall on.
func TestDevCheckSaysTheGateDoesNotWeighRowFindings(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: "not-a-number"},
			}},
		},
	}

	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	// The model itself is sound, so the gate would NOT refuse it: that is the point.
	if report.MergeBlocking {
		t.Fatalf("a sound model with bad data is reported as merge-blocking")
	}
	found := false
	for _, limit := range report.AuthorityLimits {
		if containsStr(limit, "gate-refuses-a-blocked-obligation-not-a-row-finding") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the report does not say the gate ignores row findings: %v", report.AuthorityLimits)
	}
	if report.TypeMismatches == 0 {
		t.Fatalf("the fixture produced no type mismatch, so the limit was not exercised")
	}
}

// A run with no row finding must not carry the limit: a clean answer stays clean.
func TestDevCheckDoesNotCarryTheRowFindingLimitForASoundSet(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	for _, limit := range report.AuthorityLimits {
		if containsStr(limit, "gate-refuses-a-blocked-obligation-not-a-row-finding") {
			t.Fatalf("a sound set carries the row-finding limit: %v", report.AuthorityLimits)
		}
	}
}

// A row defect is one class of thing, so it gets one treatment. A key violation cleared
// `clean` while a type mismatch, an undeclared cell and a null in a non-nullable column
// did not — four defects of the same kind giving two opposite verdicts, with nothing
// saying why. This pins that all four now clear the flag and that a sound set still
// reads clean.
func TestDevCheckTreatsEveryRowDefectTheSameWay(t *testing.T) {
	base := func() ThreeElementModel {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{
			ID: "order", Name: "Order",
			Attributes: []DataAttribute{
				{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
				{ID: "amount", Name: "Amount", Type: "number"},
			},
			CompositeKey: []string{"orderId"},
		}}
		return model
	}

	cases := []struct {
		name string
		rows []GeneratedRow
	}{
		{
			// A key violation: the case that already cleared the flag.
			name: "key violation",
			rows: []GeneratedRow{
				{DataID: "order", Index: 0, Values: []GeneratedValue{
					{Attribute: "orderId", Value: "o-1"}, {Attribute: "amount", Value: "1"}}},
				{DataID: "order", Index: 1, Values: []GeneratedValue{
					{Attribute: "orderId", Value: "o-1"}, {Attribute: "amount", Value: "2"}}},
			},
		},
		{
			// A type mismatch.
			name: "type mismatch",
			rows: []GeneratedRow{
				{DataID: "order", Index: 0, Values: []GeneratedValue{
					{Attribute: "orderId", Value: "o-1"}, {Attribute: "amount", Value: "not-a-number"}}},
			},
		},
		{
			// An undeclared attribute cell.
			name: "undeclared attribute",
			rows: []GeneratedRow{
				{DataID: "order", Index: 0, Values: []GeneratedValue{
					{Attribute: "orderId", Value: "o-1"}, {Attribute: "nickname", Value: "x"}}},
			},
		},
		{
			// A null in a non-nullable column.
			name: "null in a non-nullable column",
			rows: []GeneratedRow{
				{DataID: "order", Index: 0, Values: []GeneratedValue{
					{Attribute: "orderId", Value: "o-1"}, {Attribute: "amount", Value: ""}}},
			},
		},
	}

	for _, testCase := range cases {
		report, err := RunDevCheckOnRows(base(), 1, GeneratedDataset{
			SchemaVersion: "hand-written", Rows: testCase.rows,
		})
		if err != nil {
			t.Fatalf("%s: dev check: %v", testCase.name, err)
		}
		// Each case must actually have produced the finding it is named for, or the
		// assertion below would pass for the wrong reason.
		switch testCase.name {
		case "key violation":
			if report.RowViolations == 0 {
				t.Fatalf("%s: the fixture produced no key violation", testCase.name)
			}
		case "type mismatch":
			if report.TypeMismatches == 0 {
				t.Fatalf("%s: the fixture produced no type mismatch", testCase.name)
			}
		case "undeclared attribute":
			if report.UndeclaredAttributes == 0 {
				t.Fatalf("%s: the fixture produced no undeclared attribute", testCase.name)
			}
		case "null in a non-nullable column":
			if report.NullsInNonNullable == 0 {
				t.Fatalf("%s: the fixture produced no null", testCase.name)
			}
		}
		if report.Clean {
			t.Errorf("%s: clean is true although the set carries the defect", testCase.name)
		}
	}
}

// A sound supplied set still reads clean, so clearing the flag did not become its
// default.
func TestDevCheckASoundSuppliedSetIsStillClean(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
			{ID: "note", Name: "Note", Type: "text", Nullable: true},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: "12.50"},
				// A nullable column with no value is allowed.
				{Attribute: "note", Value: ""},
			}},
		},
	}
	report, err := RunDevCheckOnRows(model, 1, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if !report.Clean {
		t.Fatalf("a sound supplied set is not clean: nulls=%d mismatches=%d undeclared=%d violations=%d",
			report.NullsInNonNullable, report.TypeMismatches,
			report.UndeclaredAttributes, report.RowViolations)
	}
}

// `-gate` branches on MergeBlocking, never on Clean. MergeBlocking counted only blocked
// obligations, so a model with a structural ERROR and no blocked obligation reported
// MergeBlocking=false and the gate exited 0 — a gate passing a structurally broken model,
// which is the failure that field exists to prevent.
func TestDevCheckAnErrorAloneIsMergeBlocking(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		// A composite key naming an attribute the element does not declare: a structural
		// error that states no obligation, so BlockedObligations stays zero.
		CompositeKey: []string{"missing"},
		Attributes:   []DataAttribute{{ID: "a", Name: "A", Type: "text"}},
	}}

	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.ErrorFindings == 0 {
		t.Fatalf("the fixture produced no validation error, so it cannot exercise the case")
	}
	if report.BlockedObligations != 0 {
		t.Fatalf("the fixture produced a blocked obligation, so the no-obligation case is not tested")
	}
	if !report.MergeBlocking {
		t.Fatalf("a model with a structural error is not merge-blocking; `-gate` would pass it")
	}
	if report.Clean {
		t.Fatalf("a model with a structural error is clean")
	}
}

// A row defect alone does NOT make the model merge-blocking: the defect is in the data
// that was judged, not in the model the gate refuses. That is the line the report states.
func TestDevCheckARowDefectAloneIsNotMergeBlocking(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: ""}, // null in a non-nullable column
			}},
		},
	}
	report, err := RunDevCheckOnRows(model, 1, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.Clean {
		t.Fatalf("the row defect did not clear clean")
	}
	if report.MergeBlocking {
		t.Fatalf("a data defect made the MODEL merge-blocking; the gate would refuse a sound model")
	}
}

// Both sources of refusal at once is still one verdict.
func TestDevCheckAnErrorAndABlockedObligationAreBothMergeBlocking(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		CompositeKey: []string{"orderId"},
		Attributes:   []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: false}},
		Relations:    []DataRelation{{ID: "r", TargetID: "ghost", Kind: "many-to-one"}},
	}}
	report, err := RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.BlockedObligations == 0 && report.ErrorFindings == 0 {
		t.Fatalf("the fixture produced neither a blocked obligation nor an error")
	}
	if !report.MergeBlocking {
		t.Fatalf("a model with an error and/or a blocked obligation is not merge-blocking")
	}
}

// `undeclaredData` is the same kind of mismatch as `undeclaredAttributes`, one level up:
// rows for a Data element the model does not declare. It reached check-rows but never this
// report, so a supplied set whose ONLY problem was such a row came back `clean: true` with
// nothing naming it — the earlier fix covered attributes and stopped there.
func TestDevCheckCarriesUndeclaredDataIntoItsReport(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			// A valid row for the declared element.
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-1"}}},
			// A row for an element the model does not declare: the only defect.
			{DataID: "ghost", Index: 0, Values: []GeneratedValue{
				{Attribute: "x", Value: "1"}}},
		},
	}

	report, err := RunDevCheckOnRows(model, 1, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.UndeclaredData == 0 {
		t.Fatalf("the undeclared Data element does not reach the report, so a set whose " +
			"only defect is that row would read clean")
	}
	if report.RowViolations != 0 {
		t.Fatalf("the fixture produced a key violation, so the undeclared-Data case is masked")
	}
	if report.Clean {
		t.Fatalf("a set carrying rows for an undeclared Data element is clean")
	}
	// The step line has to name it, or the count and the line disagree.
	var detail string
	for _, step := range report.Steps {
		if step.Step == DevCheckStepCheckRows {
			detail = step.Detail
		}
	}
	if !containsStr(detail, "undeclared Data element") {
		t.Fatalf("the check-rows line does not name the undeclared Data element: %q", detail)
	}
	// And the gate stance covers this class too.
	gated := false
	for _, limit := range report.AuthorityLimits {
		if containsStr(limit, "gate-refuses-a-blocked-obligation-not-a-row-finding") {
			gated = true
		}
	}
	if !gated {
		t.Fatalf("the report does not state the gate's stance on this row finding: %v",
			report.AuthorityLimits)
	}
}

// A set whose rows all name declared elements reports zero and stays clean.
func TestDevCheckReportsNoUndeclaredDataForASoundSet(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report, err := RunDevCheckOnRows(model, 2, dataset)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.UndeclaredData != 0 {
		t.Fatalf("a sound set reports undeclared Data: %d", report.UndeclaredData)
	}
	if !report.Clean {
		t.Fatalf("a sound set is not clean")
	}
}
