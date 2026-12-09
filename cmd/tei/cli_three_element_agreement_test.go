package main

import (
	"testing"

	"tei/internal/threeelement"
)

// Cross-projection agreement: the development-support projections must agree with
// each other and with validate on the shipped models.
//
// Each projection is built from a different walk of the same model, so two of them
// can disagree without either reporting an error. A developer who reads the
// obligation list and then the row check would otherwise have to notice a
// contradiction themselves. These tests make the contradiction a test failure.
//
// The expectations are properties, not counts: they must hold for every shipped
// fixture and would fail if either projection drifted.

// agreementFixtures are the models this agreement test compares. They are declared
// here rather than shared with the dogfood test, so this file stands on its own and
// can be run against a revision of the projection code whose sibling tests would not
// compile — which is how this test is proved to catch the fault it is written for.
var agreementFixtures = []struct {
	name string
	path string
}{
	{"order-system", "../../testdata/three-element/order-system/model.json"},
	{"tei-self-model", "../../testdata/three-element/tei-self-model/model.json"},
}

func loadShippedFixture(t *testing.T, path string) threeelement.ThreeElementModel {
	t.Helper()
	model, err := loadThreeElementModel(path)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return model
}

// The row check must name exactly the Data elements the obligation list names key
// obligations for. A row check that judged an element the obligations do not
// cover, or skipped one they do, would be two answers to the same question.
func TestAgreementRowCheckCoversTheKeyObligations(t *testing.T) {
	for _, fixture := range agreementFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model := loadShippedFixture(t, fixture.path)
			obligations := threeelement.DiscoverObligations(model)
			dataset, err := threeelement.GenerateTestData(model, 2)
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			check := threeelement.CheckRows(model, dataset)

			// The Data elements the obligations name a key obligation for.
			wanted := map[string]bool{}
			for _, obligation := range obligations.Obligations {
				if obligation.SubjectKind != "data" {
					continue
				}
				if obligation.Kind != threeelement.ObligationKeyUnique &&
					obligation.Kind != threeelement.ObligationKeyPresent {
					continue
				}
				wanted[obligation.SubjectID] = true
			}

			// Every finding the row check reports about a key obligation must correspond
			// to an obligation the model actually states.
			//
			// The earlier version of this test skipped not-evaluable findings, on the
			// reasoning that they were consistent with a `needs-data` obligation. That
			// escape hatch hid a real fault: check-rows invented two not-evaluable
			// findings for a Data element that states no key obligation at all, and the
			// test passed. A finding against an obligation the model does not state is
			// exactly the fault this agreement test exists to catch, whatever its verdict.
			for _, finding := range check.Findings {
				if finding.Obligation != threeelement.ObligationKeyUnique &&
					finding.Obligation != threeelement.ObligationKeyPresent {
					continue
				}
				if !wanted[finding.DataID] {
					t.Errorf("%s: the row check reports %s for %q, but the obligation list states no key obligation for it",
						fixture.name, finding.Obligation, finding.DataID)
				}
			}

			// And every element the obligations name a key obligation for is judged.
			judged := map[string]bool{}
			for _, finding := range check.Findings {
				if finding.Obligation != threeelement.ObligationKeyUnique &&
					finding.Obligation != threeelement.ObligationKeyPresent {
					continue
				}
				judged[finding.DataID] = true
			}
			for id := range wanted {
				if !judged[id] {
					t.Errorf("%s: the obligation list states a key obligation for %q, but the row check judged nothing",
						fixture.name, id)
				}
			}
			for id := range judged {
				if !wanted[id] {
					t.Errorf("%s: the row check judged %q, but the obligation list states no key obligation for it",
						fixture.name, id)
				}
			}
		})
	}
}

// The diagnose report and the obligation list must agree on whether a model is
// structurally sound enough to derive obligations: a model with error diagnostics
// must not claim `stated` obligations as if it were accepted.
func TestAgreementDiagnoseAndObligationsOnASoundModel(t *testing.T) {
	for _, fixture := range agreementFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model := loadShippedFixture(t, fixture.path)
			diagnosis := threeelement.DiagnoseModel(model)
			obligations := threeelement.DiscoverObligations(model)

			if !diagnosis.OK {
				t.Fatalf("%s: diagnose rejects a shipped fixture", fixture.name)
			}
			// A sound model must not be reported as blocked by the obligation walk,
			// because blocked means the model's own declaration cannot settle a
			// check rather than that the model is malformed.
			for _, obligation := range obligations.Obligations {
				if obligation.Status == threeelement.ObligationBlocked {
					t.Errorf("%s: %s is blocked on a structurally sound model: %s",
						fixture.name, obligation.Kind, obligation.Claim)
				}
			}
		})
	}
}

// Impact and obligations must agree on which Function elements the model declares:
// impact reports the declarations that reference a subject, and the obligations
// report the declarations that must resolve. If impact omitted a Function the
// obligations cover, a developer would miss the reader of a Data element.
func TestAgreementImpactNamesDeclaredFunctions(t *testing.T) {
	for _, fixture := range agreementFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model := loadShippedFixture(t, fixture.path)
			// Every Function the model declares is a subject impact can be asked
			// about, so an unsupported kind would be a gap in the walk.
			for _, function := range model.FunctionElements {
				_, err := threeelement.AnalyzeChangeImpact(model, function.ID, "function")
				if err != nil {
					t.Fatalf("%s: impact cannot be asked about declared function %q: %v",
						fixture.name, function.ID, err)
				}
			}
			// And the kind is advertised, so a caller can discover it.
			published := false
			for _, kind := range threeelement.ImpactSubjectKinds() {
				if kind == "function" {
					published = true
				}
			}
			if !published {
				t.Fatalf("%s: the function subject kind is not advertised", fixture.name)
			}
		})
	}
}

// A model the row check judges must produce a deterministic answer: two runs give
// the same verdicts, so a report can be compared across time.
func TestAgreementRowCheckIsDeterministic(t *testing.T) {
	for _, fixture := range agreementFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			model := loadShippedFixture(t, fixture.path)
			firstDataset, err := threeelement.GenerateTestData(model, 2)
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			secondDataset, err := threeelement.GenerateTestData(model, 2)
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			first := threeelement.CheckRows(model, firstDataset)
			second := threeelement.CheckRows(model, secondDataset)

			if len(first.Findings) != len(second.Findings) {
				t.Fatalf("%s: two runs disagree in finding count", fixture.name)
			}
			for i := range first.Findings {
				a, b := first.Findings[i], second.Findings[i]
				if a.DataID != b.DataID || a.Obligation != b.Obligation || a.Verdict != b.Verdict {
					t.Fatalf("%s: finding %d differs: %+v vs %+v", fixture.name, i, a, b)
				}
			}
		})
	}
}

// The obligation regression between two different shipped models is non-empty, and
// its reverse swaps add and remove. That is a property the two fixtures make
// possible, and it would fail if the comparison stopped distinguishing
// directions.
func TestAgreementRegressionDirectionOnTwoFixtures(t *testing.T) {
	orderSystem := loadShippedFixture(t, "../../testdata/three-element/order-system/model.json")
	selfModel := loadShippedFixture(t, "../../testdata/three-element/tei-self-model/model.json")

	forward := threeelement.CompareObligations(orderSystem, selfModel)
	reverse := threeelement.CompareObligations(selfModel, orderSystem)

	if len(forward.Changes) == 0 || len(reverse.Changes) == 0 {
		t.Fatalf("comparing two different shipped models reported no change")
	}
	if forward.Summary.Total != reverse.Summary.Total {
		t.Fatalf("forward has %d change(s), reverse has %d; the count must be symmetric",
			forward.Summary.Total, reverse.Summary.Total)
	}
	// The direction flips: an obligation the self-model added is one the order-system
	// lost when read backwards.
	if forward.Summary.ByKind[threeelement.ObligationChangeAdded] !=
		reverse.Summary.ByKind[threeelement.ObligationChangeRemoved] {
		t.Fatalf("added/removed are not swapped by the reverse: forward %v, reverse %v",
			forward.Summary.ByKind, reverse.Summary.ByKind)
	}
}

// Impact on a shipped model must answer with CONTENT, not merely without error. The
// earlier agreement test only called AnalyzeChangeImpact and checked the error, so a
// walk that returned an empty impact list would have passed it. This pins what the
// answer must contain, measured from the shipped fixture.
//
// order-system declares the Data element `order`, which four Functions operate on, four
// CRUD definitions name, one cross reference points at, and one relation connects to
// `customer`. Both directions therefore appear in the answer.
func TestAgreementImpactNamesTheDeclarationsAroundOrder(t *testing.T) {
	model := loadShippedFixture(t, "../../testdata/three-element/order-system/model.json")
	analysis, err := threeelement.AnalyzeChangeImpact(model, "order", "data")
	if err != nil {
		t.Fatalf("impact on the declared Data element: %v", err)
	}

	// The answer must not be empty: `order` is referenced by several declarations.
	if len(analysis.Impacts) == 0 {
		t.Fatalf("impact on `order` returned no edge, so a walk that finds nothing would pass")
	}

	kindSeen := map[string]bool{}
	directionSeen := map[string]bool{}
	for _, impact := range analysis.Impacts {
		kindSeen[impact.Impact] = true
		directionSeen[impact.Direction] = true
	}

	// Both directions appear, because `order` has outgoing and incoming declarations.
	if !directionSeen["referenced-by"] {
		t.Errorf("no incoming edge is named: %+v", analysis.Impacts)
	}
	if !directionSeen["references"] {
		t.Errorf("no outgoing edge is named: %+v", analysis.Impacts)
	}

	// The Functions that operate on `order` must be named as referencing it.
	wantFunctions := map[string]bool{}
	for _, function := range model.FunctionElements {
		for _, operation := range function.Operations {
			if operation.DataID == "order" {
				wantFunctions[function.ID] = true
			}
		}
	}
	named := map[string]bool{}
	for _, impact := range analysis.Impacts {
		if impact.Impact == "operation" && impact.Direction == "referenced-by" {
			named[impact.SubjectID] = true
		}
	}
	for id := range wantFunctions {
		if !named[id] {
			t.Errorf("the Function %q operates on `order` but impact does not name it: %+v",
				id, analysis.Impacts)
		}
	}

	// The limits travel with the answer, so a consumer that reads only the list learns
	// what was not derived.
	if len(analysis.NotCovered) == 0 {
		t.Fatalf("the impact answer states no notCovered limit")
	}
}
