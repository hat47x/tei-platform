package main

import (
	"testing"

	"tei/internal/threeelement"
)

// Dogfooding: the development-support projections are applied to TEI's own
// shipped models, and the measured outcome is pinned.
//
// This is the 適用 step of the #4134 loop, not a registration step. A projection
// that exists but is never run on the models this repository ships is a feature
// nobody has used. Running it here means a change to a shipped fixture that
// breaks a key, loses an obligation or makes a row unfillable fails TEI's own
// test run rather than waiting for a reader to notice.
//
// The pinned numbers are MEASURED, not asserted into existence: each expectation
// below was taken from a run on the shipped fixture and must be re-measured when
// the fixture is edited deliberately.

// shippedFixtures are the two three-element models this repository ships.
var shippedFixtures = []struct {
	name string
	path string
}{
	{"order-system", "../../testdata/three-element/order-system/model.json"},
	{"tei-self-model", "../../testdata/three-element/tei-self-model/model.json"},
}

// Every shipped fixture derives obligations, and none of them is blocked. A
// blocked obligation would mean the model states a check its own declaration
// cannot settle, which would make the fixture useless as documentation.
func TestDogfoodShippedFixturesDeriveNoBlockedObligation(t *testing.T) {
	for _, fixture := range shippedFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model, err := loadThreeElementModel(fixture.path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			report := threeelement.DiscoverObligations(model)
			if len(report.Obligations) == 0 {
				t.Fatalf("%s derives no obligation; a shipped model must state something to check", fixture.name)
			}
			for _, obligation := range report.Obligations {
				if obligation.Status == threeelement.ObligationBlocked {
					t.Errorf("%s: %s %s:%s is blocked: %s",
						fixture.name, obligation.Kind, obligation.SubjectKind,
						obligation.SubjectID, obligation.Claim)
				}
			}
		})
	}
}

// Diagnosing a shipped fixture yields no finding: the model this repository
// documents itself with is structurally sound, and the diagnose view agrees with
// validate rather than inventing a finding of its own.
func TestDogfoodShippedFixturesDiagnoseNothing(t *testing.T) {
	for _, fixture := range shippedFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model, err := loadThreeElementModel(fixture.path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			report := threeelement.DiagnoseModel(model)
			if !report.OK {
				t.Errorf("%s: diagnose reports ok=false", fixture.name)
			}
			if len(report.Diagnoses) != 0 {
				for _, diagnosis := range report.Diagnoses {
					t.Errorf("%s: %s (%s)", fixture.name, diagnosis.Code, diagnosis.NextAction)
				}
			}
			// The diagnose counts are derived from validate, so they must agree.
			validation := threeelement.ValidateModel(model)
			if report.ErrorCount != validation.ErrorCount || report.WarningCount != validation.WarningCount {
				t.Fatalf("%s: diagnose counts %d/%d, validate %d/%d",
					fixture.name, report.ErrorCount, report.WarningCount,
					validation.ErrorCount, validation.WarningCount)
			}
		})
	}
}

// Generating rows for a shipped fixture fills at least one Data element, and
// checking them never reports a key violation — because the generator makes keys
// distinct. The test states that this is vacuous, so a passing run is not read as
// evidence about the business.
func TestDogfoodShippedFixturesGenerateAndCheck(t *testing.T) {
	for _, fixture := range shippedFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model, err := loadThreeElementModel(fixture.path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			dataset, err := threeelement.GenerateTestData(model, 3)
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			if len(dataset.Rows) == 0 {
				t.Fatalf("%s generated no row; a shipped model must declare at least one fillable Data element",
					fixture.name)
			}
			// A Data element the generator skipped would mean the fixture declares
			// one with no attribute, which is worth knowing.
			for _, skipped := range dataset.Skipped {
				t.Errorf("%s: skipped %q: %s", fixture.name, skipped.DataID, skipped.Reason)
			}

			report := threeelement.CheckRows(model, dataset)
			if report.Violated != 0 {
				for _, finding := range report.Findings {
					if finding.Verdict == threeelement.RowVerdictViolated {
						t.Errorf("%s: %s at rows %v", fixture.name, finding.Obligation, finding.Rows)
					}
				}
			}
			// The set is the generator's own output, so the report must say the
			// uniqueness verdict is vacuous.
			if !report.GeneratorOutput {
				t.Errorf("%s: the generated set is not marked as generator output", fixture.name)
			}
			stated := false
			for _, limit := range report.AuthorityLimits {
				if limit == threeelement.RowCheckAuthorityVacuousOnGeneratedSet {
					stated = true
				}
			}
			if !stated {
				t.Errorf("%s: the report does not say the uniqueness verdict is vacuous", fixture.name)
			}
		})
	}
}

// The obligation regression between a fixture and itself is empty on a shipped
// model, and the empty answer says it is not a proof of equivalence. A non-empty
// answer would mean DiscoverObligations is not deterministic.
func TestDogfoodShippedFixturesRegressToNothingAgainstThemselves(t *testing.T) {
	for _, fixture := range shippedFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model, err := loadThreeElementModel(fixture.path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			regression := threeelement.CompareObligations(model, model)
			if len(regression.Changes) != 0 {
				t.Errorf("%s: comparing the model with itself reported %d change(s)",
					fixture.name, len(regression.Changes))
			}
			if regression.EmptyMeans == "" {
				t.Errorf("%s: the empty comparison carries no statement about what it means", fixture.name)
			}
		})
	}
}

// The order-system fixture declares three Data elements with keys, and the
// shipped model therefore satisfies six key obligations (present and unique for
// each). The count is measured from the fixture, so an edit that adds or removes
// a keyed Data element fails here.
func TestDogfoodOrderSystemSatisfiesItsSixKeyObligations(t *testing.T) {
	model, err := loadThreeElementModel("../../testdata/three-element/order-system/model.json")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	dataset, err := threeelement.GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := threeelement.CheckRows(model, dataset)

	if report.Satisfied != 6 {
		t.Fatalf("order-system satisfies %d key obligation(s), want 6 (present and unique for customer, order and orderLine)",
			report.Satisfied)
	}
	if report.NotEvaluable != 0 {
		t.Fatalf("order-system reports %d not-evaluable obligation(s), want 0: every Data element declares a key",
			report.NotEvaluable)
	}
	if report.Violated != 0 {
		t.Fatalf("order-system reports %d violation(s)", report.Violated)
	}
}

// The obligation fixture is the counter-example the shipped models do not carry:
// one Data element declares no key, so its obligations are not evaluable rather
// than silently satisfied. This pins the distinction on a fixture built for it.
func TestDogfoodObligationFixtureKeepsOneUnkeyedElement(t *testing.T) {
	model, err := loadThreeElementModel("../../testdata/three-element/obligation-fixture/model.json")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	dataset, err := threeelement.GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := threeelement.CheckRows(model, dataset)

	// The unkeyed element states no key obligation, so the row check reports no
	// finding against it. What it must do is record that it looked and found
	// nothing to settle, so an empty finding list is not read as "all keys fine".
	if len(report.InspectedNoKey) != 1 || report.InspectedNoKey[0] != "orphan" {
		t.Fatalf("inspectedNoKey = %v, want [orphan]", report.InspectedNoKey)
	}
	// And no finding may name an obligation for it, because the model states none.
	for _, finding := range report.Findings {
		if finding.DataID == "orphan" {
			t.Fatalf("a finding was invented for the unkeyed element: %+v", finding)
		}
	}
	// The four findings that do exist are the two key obligations for each of the
	// two keyed Data elements.
	if len(report.Findings) != 4 {
		t.Fatalf("%d finding(s), want 4 (two key obligations for customer and order)",
			len(report.Findings))
	}
}

// The development-support gate is part of TEI's own test run: every shipped model
// must pass `dev-check`.
//
// This is the 適用 step at its most direct. dev-check existed and could be run by
// hand, but nothing in this repository required it to pass, so a fixture edit that
// broke one of the five steps would land without a failing test. Running the gate
// here makes the cycle's own exit condition part of TEI's build.
//
// The expectation is measured, not asserted into existence: the counts below were
// taken from a run on each shipped fixture, and an edit that changes them
// deliberately must re-measure.
func TestDogfoodShippedFixturesPassDevCheck(t *testing.T) {
	// The three-element fixture directory holds two models the package documents
	// itself with, and one built to exercise an unkeyed Data element. All three are
	// shipped, so all three are gated.
	for _, fixture := range []struct {
		name string
		path string
		// wantBlocked is the number of obligations the model states but cannot settle.
		// It is measured per fixture because the obligation fixture declares an unkeyed
		// element on purpose.
		wantBlocked int
	}{
		{"order-system", "../../testdata/three-element/order-system/model.json", 0},
		{"tei-self-model", "../../testdata/three-element/tei-self-model/model.json", 0},
		{"obligation-fixture", "../../testdata/three-element/obligation-fixture/model.json", 0},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			model, err := loadThreeElementModel(fixture.path)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			report, err := threeelement.RunDevCheck(model, 2)
			if err != nil {
				t.Fatalf("dev check: %v", err)
			}
			if !report.Clean {
				for _, step := range report.Steps {
					if !step.OK {
						t.Errorf("%s: the %s step failed: %s", fixture.name, step.Step, step.Detail)
					}
				}
				t.Fatalf("%s: a shipped model does not pass dev-check (errors %d, rowViolations %d)",
					fixture.name, report.ErrorFindings, report.RowViolations)
			}
			if report.ErrorFindings != 0 {
				t.Errorf("%s: %d error finding(s) on a shipped model", fixture.name, report.ErrorFindings)
			}
			if report.RowViolations != 0 {
				t.Errorf("%s: %d row violation(s) on a shipped model", fixture.name, report.RowViolations)
			}
			if report.BlockedObligations != fixture.wantBlocked {
				t.Errorf("%s: %d blocked obligation(s), want %d",
					fixture.name, report.BlockedObligations, fixture.wantBlocked)
			}
			// Every step recorded, so a reader of the report sees the whole cycle.
			if len(report.Steps) != len(threeelement.DevCheckSteps()) {
				t.Fatalf("%s: %d step(s), want %d",
					fixture.name, len(report.Steps), len(threeelement.DevCheckSteps()))
			}
		})
	}
}

// A fixture that is deliberately broken must fail the same gate, so the gate is not
// passing because it checks nothing.
func TestDogfoodDevCheckFailsADeliberatelyBrokenModel(t *testing.T) {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []threeelement.FunctionElement{{ID: "place", Name: "Place",
		Operations: []threeelement.FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report, err := threeelement.RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if report.Clean {
		t.Fatalf("a model with an unresolvable operation target passes the gate")
	}
	if report.ErrorFindings == 0 {
		t.Fatalf("the gate reports no error on a model with one")
	}
}
