package threeelement

import (
	"fmt"
)

// Developer check: one report that runs the development-support cycle on one model.
//
// #4134's cycle is: the model states obligations, a candidate dataset is produced,
// that dataset is judged against the obligations a row can settle, and the model is
// diagnosed. Each step exists as its own projection, so a developer who wants the
// whole picture had to run four commands and read four documents. This runs all of
// them and states, once, what each step found and what none of them can judge.
//
// What it must not be read as: a verdict that the model is correct. The check is a
// gate a team can run repeatedly; it does not accept the model's meaning, it does
// not run a real test, and its row verdict on its own generated set is vacuous.
//
// The one thing this changes in substance: `check-rows` on a generated set is
// vacuous for uniqueness, so this report says that step proved nothing rather than
// counting it as a pass. A gate that silently counted a vacuous step as green would
// be worse than no gate.

// DevCheckStep is the closed vocabulary of the steps the check runs.
const (
	// DevCheckStepValidate: structural validation.
	DevCheckStepValidate = "validate"
	// DevCheckStepDiagnose: each finding with the field to look at.
	DevCheckStepDiagnose = "diagnose"
	// DevCheckStepObligations: the checks the model states.
	DevCheckStepObligations = "obligations"
	// DevCheckStepTestData: candidate rows produced from the declared types.
	DevCheckStepTestData = "test-data"
	// DevCheckStepCheckRows: the candidate rows judged against key obligations.
	DevCheckStepCheckRows = "check-rows"
)

var devCheckStepList = []string{
	DevCheckStepValidate, DevCheckStepDiagnose, DevCheckStepObligations,
	DevCheckStepTestData, DevCheckStepCheckRows,
}

// DevCheckSteps returns the closed set of steps.
func DevCheckSteps() []string {
	return append([]string(nil), devCheckStepList...)
}

// DevCheckStepResult is one step's outcome.
type DevCheckStepResult struct {
	Step string `json:"step"` // one of DevCheckSteps()
	// OK says the step itself completed. It is NOT a verdict about the model: a
	// diagnose step with findings still reports OK=true, because the step ran.
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	// ProvesNothing is true when the step completed but established nothing. The
	// row check on a generated set is the case that matters: its uniqueness verdict
	// is vacuous because the generator made the keys distinct.
	ProvesNothing bool `json:"provesNothing"`
}

// DevCheckReport is the whole cycle's outcome for one model.
type DevCheckReport struct {
	SchemaVersion    string               `json:"schemaVersion"`
	ModelID          string               `json:"modelId"`
	ModelFingerprint string               `json:"modelFingerprint"`
	RowsPerData      int                  `json:"rowsPerData"`
	Steps            []DevCheckStepResult `json:"steps"`
	// RowSetSupplied is true when the caller supplied the rows instead of asking this
	// gate to generate them. It is stated because RowsPerData is zero in that case and
	// a consumer reading only the count could not tell "zero rows requested" from
	// "rows supplied".
	RowSetSupplied bool `json:"rowSetSupplied"`
	// ErrorFindings is the number of error diagnostics, so a gate can branch on it
	// without reading the diagnose document.
	ErrorFindings int `json:"errorFindings"`
	// WarningFindings is the number of warning diagnostics. It is stated separately
	// because `clean` does not include it: a consumer reading only the flag must be
	// able to see that findings existed.
	WarningFindings int `json:"warningFindings"`
	// BlockedObligations is the number of obligations the model states but cannot
	// settle. A nonzero count is not a structural defect; it is a declaration that
	// needs data.
	BlockedObligations int `json:"blockedObligations"`
	// RowViolations is the number of key obligations the candidate set violates.
	// Together with ProvesNothing it tells a reader whether that number means
	// anything.
	RowViolations int `json:"rowViolations"`
	// UndeclaredAttributes is how many row cells name an attribute the model does not
	// declare. A misspelled key column is the common cause, and counting it separately
	// from RowViolations keeps "the key value is missing" from standing in for it.
	UndeclaredAttributes int `json:"undeclaredAttributes"`
	// TypeMismatches is how many row cells carry a value that cannot be read as the
	// attribute's declared type.
	TypeMismatches int `json:"typeMismatches"`
	// NullsInNonNullable is how many row cells carry no value for an attribute the model
	// declares non-nullable.
	NullsInNonNullable int `json:"nullsInNonNullable"`
	// UndeclaredData is how many Data elements the set carries rows for that the model
	// does not declare. It is the same mismatch as UndeclaredAttributes one level up, and
	// it was the one case that reached check-rows but not this report.
	UndeclaredData int `json:"undeclaredData"`
	// Clean is true when no step found an error and no row violated a key. It does
	// NOT mean the model is accepted; NotCovered and AuthorityLimits say what is
	// outside the check.
	Clean bool `json:"clean"`
	// MergeBlocking is true when the model states a declaration its own contents cannot
	// settle — a blocked obligation — so merging it would land a model whose claims
	// resolve to nothing. It is separate from Clean because the two questions differ:
	// Clean asks "is anything broken", MergeBlocking asks "would this land a claim that
	// cannot be kept". A dangling cross reference makes MergeBlocking true while Clean
	// stays true, which is exactly the case a gate needs to see.
	MergeBlocking   bool     `json:"mergeBlocking"`
	NotCovered      []string `json:"notCovered"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// Dev check schema version, distinct from the model's own version.
const devCheckSchemaVersion = "tei.three-element.dev-check/v0"

// What one run of the cycle does not establish. They are values, not prose.
const (
	// DevCheckNotCoveredMeaning: a clean run does not mean the model is right.
	DevCheckNotCoveredMeaning = "model-meaning"
	// DevCheckNotCoveredTestExecution: nothing here runs the tests the obligations
	// describe.
	DevCheckNotCoveredTestExecution = "test-execution"
	// DevCheckNotCoveredRuntime: no database or provider is read.
	DevCheckNotCoveredRuntime = "runtime-state"
	// DevCheckNotCoveredRowEvidence: the row verdict is about generated candidates,
	// not about data a developer supplied.
	DevCheckNotCoveredRowEvidence = "row-evidence-from-real-data"
	// DevCheckNotCoveredNonKeyObligations: the obligations a row cannot settle.
	DevCheckNotCoveredNonKeyObligations = "declaration-obligations"
)

// DevCheckNotCoveredValues returns the closed list of what one run does not judge.
func DevCheckNotCoveredValues() []string {
	return []string{
		DevCheckNotCoveredMeaning, DevCheckNotCoveredTestExecution, DevCheckNotCoveredRuntime,
		DevCheckNotCoveredRowEvidence, DevCheckNotCoveredNonKeyObligations,
	}
}

// RunDevCheck runs the development-support cycle on one model, generating
// rowsPerData candidate rows itself.
//
// rowsPerData must be positive: the caller decides how many candidates to make.
//
// The generated set makes the row step vacuous, which this function states rather
// than hides. Use RunDevCheckOnRows to supply data a developer wrote or read — the
// only way the row step becomes evidence.
func RunDevCheck(model ThreeElementModel, rowsPerData int) (DevCheckReport, error) {
	if rowsPerData <= 0 {
		return DevCheckReport{}, fmt.Errorf("dev check needs a positive row count, got %d", rowsPerData)
	}
	dataset, err := GenerateTestData(model, rowsPerData)
	if err != nil {
		return DevCheckReport{}, fmt.Errorf("test-data step: %w", err)
	}
	return runDevCheckSteps(model, rowsPerData, dataset, false)
}

// RunDevCheckOnRows runs the cycle on a row set the caller supplies, so the row
// step judges data the generator did not produce and its verdict is evidence.
//
// rowsPerData is carried for the report's own record only; the supplied set's size
// is what the row step reads. When the supplied set carries the generator's schema
// version the row step is still marked vacuous: this does not launder provenance.
func RunDevCheckOnRows(model ThreeElementModel, rowsPerData int, dataset GeneratedDataset) (DevCheckReport, error) {
	if rowsPerData <= 0 {
		return DevCheckReport{}, fmt.Errorf("dev check needs a positive row count, got %d", rowsPerData)
	}
	return runDevCheckSteps(model, rowsPerData, dataset, true)
}

// rowsPerDataOrZero reports the generated form's row count and zero for a supplied
// set, where that count was never used.
func rowsPerDataOrZero(supplied bool, rowsPerData int) int {
	if supplied {
		return 0
	}
	return rowsPerData
}

// runDevCheckSteps is the shared walk. supplied says the caller provided the row
// set, which changes how the test-data step describes itself and whether RowsPerData
// means anything.
func runDevCheckSteps(model ThreeElementModel, rowsPerData int, dataset GeneratedDataset, supplied bool) (DevCheckReport, error) {

	out := DevCheckReport{
		SchemaVersion:    devCheckSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: ModelFingerprint(model),
		// RowsPerData is the number of candidates per Data element. It is meaningful
		// only for the generated form; for a supplied set the document's own rows are
		// what was judged, so the field is zero and the report says which form ran.
		RowsPerData:    rowsPerDataOrZero(supplied, rowsPerData),
		RowSetSupplied: supplied,
		Steps:          []DevCheckStepResult{},
		NotCovered:     DevCheckNotCoveredValues(),
		AuthorityLimits: []string{
			"a-clean-run-does-not-mean-the-model-is-accepted",
			"clean-means-nothing-blocks-a-merge-not-that-nothing-was-reported",
			"the-obligations-a-row-cannot-settle-are-not-judged-here",
			"this-is-a-gate-a-team-runs-repeatedly-not-a-verdict",
		},
	}

	// 1. validate
	validation := ValidateModel(model)
	out.ErrorFindings = validation.ErrorCount
	out.WarningFindings = validation.WarningCount
	detail := fmt.Sprintf("errorCount %d, warningCount %d",
		validation.ErrorCount, validation.WarningCount)
	ok := validation.OK
	// A validation step "failed" only when it reports errors; a warning is a finding,
	// not a failure of the step.
	out.Steps = append(out.Steps, DevCheckStepResult{
		Step: DevCheckStepValidate, OK: ok, Detail: detail,
	})

	// 2. diagnose
	diagnosis := DiagnoseModel(model)
	out.Steps = append(out.Steps, DevCheckStepResult{
		Step:   DevCheckStepDiagnose,
		OK:     true,
		Detail: fmt.Sprintf("%d finding(s)", len(diagnosis.Diagnoses)),
	})

	// 3. obligations
	obligations := DiscoverObligations(model)
	for _, obligation := range obligations.Obligations {
		if obligation.Status == ObligationBlocked {
			out.BlockedObligations++
		}
	}
	out.Steps = append(out.Steps, DevCheckStepResult{
		Step: DevCheckStepObligations, OK: true,
		Detail: fmt.Sprintf("%d obligation(s), %d blocked",
			len(obligations.Obligations), out.BlockedObligations),
	})

	// 4. test-data. When the caller supplied the set, this step reports what it read
	// rather than claiming to have generated it.
	// The values are counted from the rows, not read from Summary: Summary is filled by
	// GenerateTestData, and a supplied document carries whatever it carries — for the
	// flat shape, nothing. Reading it reported "0 value(s)" for a set with values.
	valueCount := 0
	for _, row := range dataset.Rows {
		valueCount += len(row.Values)
	}
	detailText := fmt.Sprintf("%d row(s), %d value(s)", len(dataset.Rows), valueCount)
	if supplied {
		detailText = "supplied: " + detailText
	}
	out.Steps = append(out.Steps, DevCheckStepResult{
		Step:   DevCheckStepTestData,
		OK:     true,
		Detail: detailText,
	})

	// 5. check-rows
	rows := CheckRows(model, dataset)
	out.RowViolations = rows.Violated
	// The step ran; whether it established anything is a different field. On a
	// generated set its uniqueness verdict is vacuous, and this report says so.
	vacuous := rows.GeneratorOutput
	// The row check also names cells whose attribute the model does not declare, cells
	// whose value cannot be read as the declared type, and cells carrying no value for a
	// non-nullable attribute. None of them was reaching this report: dev-check called a
	// set with a type mismatch `clean: true` while the check-rows step said only
	// "0 violated". A gate that cannot see a finding its own child step produced is the
	// failure this report exists to avoid.
	out.UndeclaredAttributes = len(rows.UndeclaredAttributes)
	out.UndeclaredData = len(rows.UndeclaredData)
	out.TypeMismatches = len(rows.TypeMismatches)
	out.NullsInNonNullable = len(rows.NullsInNonNullable)
	rowDetail := fmt.Sprintf("%d satisfied, %d violated, %d not evaluable",
		rows.Satisfied, rows.Violated, rows.NotEvaluable)
	if out.UndeclaredAttributes > 0 {
		rowDetail += fmt.Sprintf(", %d undeclared attribute cell(s)", out.UndeclaredAttributes)
	}
	if out.UndeclaredData > 0 {
		rowDetail += fmt.Sprintf(", %d undeclared Data element(s)", out.UndeclaredData)
	}
	if out.TypeMismatches > 0 {
		rowDetail += fmt.Sprintf(", %d type mismatch(es)", out.TypeMismatches)
	}
	if out.NullsInNonNullable > 0 {
		rowDetail += fmt.Sprintf(", %d null(s) in a non-nullable column", out.NullsInNonNullable)
	}
	out.Steps = append(out.Steps, DevCheckStepResult{
		Step: DevCheckStepCheckRows, OK: true,
		Detail:        rowDetail,
		ProvesNothing: vacuous,
	})

	// The cycle is clean when validation found no error and no row carries a defect the
	// row check names. A blocked obligation is a declaration that needs data, not a
	// defect, and a warning is a finding rather than an error, so neither clears the flag.
	// Both are counted separately — WarningFindings and BlockedObligations — so a
	// consumer reading only `clean` can still see that they were found.
	//
	// A row defect is one class, so it gets one treatment. A key violation cleared the
	// flag while a type mismatch, an undeclared cell and a null in a non-nullable column
	// did not — four defects of the same kind giving two opposite verdicts, with nothing
	// saying why. Either all four clear it or none does; they all name something wrong
	// with the set that was judged, so all four clear it. A vacuous generated set cannot
	// reach here with a violation, and the vacuity is stated separately.
	//
	// What `clean` therefore means: nothing here found a defect. What it does not mean:
	// nothing was reported, or that the model is accepted.
	rowDefect := rows.Violated > 0 || len(rows.TypeMismatches) > 0 ||
		len(rows.UndeclaredAttributes) > 0 || len(rows.NullsInNonNullable) > 0 ||
		len(rows.UndeclaredData) > 0
	out.Clean = validation.ErrorCount == 0 && !rowDefect
	// A blocked obligation is a declaration the model states but cannot settle, so the
	// model would land a claim that resolves to nothing. A structural ERROR is worse: the
	// model does not hold together at all. Both must refuse the merge.
	//
	// Only BlockedObligations was counted here, so a model with a validation error and no
	// blocked obligation reported MergeBlocking=false and `-gate` exited 0. That is a gate
	// passing a structurally broken model — the failure this field exists to prevent,
	// because `-gate` branches on this field and never reads Clean.
	out.MergeBlocking = out.BlockedObligations > 0 || validation.ErrorCount > 0

	// A vacuous step cannot make the run clean-by-row-evidence. Say so in the limits
	// when it happened, so a reader of the flag learns why.
	if vacuous {
		// The vacuous case. Stated here, where it is decided, rather than
		// unconditionally — a run that judged a supplied set must not also be told its
		// row verdict was vacuous.
		out.AuthorityLimits = append(out.AuthorityLimits,
			"the-row-step-proved-nothing-about-uniqueness-so-clean-rests-on-validation-alone",
			"the-row-check-ran-on-generated-candidates-so-its-uniqueness-verdict-is-vacuous")
	} else if supplied {
		// A supplied set makes the row step real evidence, and the report says which
		// claim it now supports — still not that the data means what the business means.
		out.AuthorityLimits = append(out.AuthorityLimits,
			"the-row-step-judged-a-supplied-set-so-its-key-verdict-is-evidence-about-that-data")
	}

	// The gate refuses on a blocked obligation, which is a claim the MODEL states and
	// cannot settle. A row finding is a fact about the DATA that was judged, so it does
	// not refuse the model — correct, but silent. A caller running
	// `-gate -rows-file my-data.json` who sees exit 0 beside a named type mismatch has no
	// way to know the gate did not weigh it, so the report says which side of that line
	// the row findings fall on.
	if out.TypeMismatches > 0 || out.UndeclaredAttributes > 0 ||
		out.NullsInNonNullable > 0 || out.UndeclaredData > 0 {
		out.AuthorityLimits = append(out.AuthorityLimits,
			"the-gate-refuses-a-blocked-obligation-not-a-row-finding-the-row-findings-name-a-problem-in-the-supplied-data")
	}

	// Deterministic order: the steps are appended in cycle order, which is stable.
	return out, nil
}
