package threeelement

import "testing"

// #6228: notCovered returned four values in one flat list, but the four are not
// one kind of limit. Two name concepts the model document cannot express at
// all, one names a check that is not performed, and one names a check that is
// only partly performed. A reader could take all four as equally weak claims.
//
// The reasons below are the measured ones: a probe model was written for each
// concept and validated with the real CLI, and every model field was checked for
// a place that could carry the concept.

// Every notCovered value carries a reason, and the two lists name the same
// values in the same order, so a caller can zip them without a lookup.
func TestEveryNotCoveredValueCarriesAReason(t *testing.T) {
	report := ValidateModel(NewThreeElementModel("probe", "Probe"))
	if len(report.NotCovered) != len(report.NotCoveredReasons) {
		t.Fatalf("notCovered=%d reasons=%d", len(report.NotCovered), len(report.NotCoveredReasons))
	}
	for i, value := range report.NotCovered {
		if report.NotCoveredReasons[i].Value != value {
			t.Fatalf("reason %d names %q, notCovered has %q", i, report.NotCoveredReasons[i].Value, value)
		}
		if report.NotCoveredReasons[i].Reason == "" {
			t.Fatalf("no reason for %q", value)
		}
	}
}

// A concept the model document cannot express is "not-representable". This is
// the distinction that was missing: these two are not checks that could be
// added to Validate, because there is no field to read.
func TestConceptsWithNoModelFieldAreNotRepresentable(t *testing.T) {
	report := ValidateModel(NewThreeElementModel("probe", "Probe"))
	reasons := map[string]string{}
	for _, r := range report.NotCoveredReasons {
		reasons[r.Value] = r.Reason
	}
	for _, value := range []string{NotCoveredValuePresence, NotCoveredSourcePosition} {
		if reasons[value] != NotCoveredReasonNotRepresentable {
			t.Fatalf("%s reason = %q, want %q", value, reasons[value], NotCoveredReasonNotRepresentable)
		}
	}
}

// Disclosure can be declared through AuthorityLimits, and this report does not
// evaluate it, so the limit is "not-judged" rather than "not-representable".
func TestDeclarableButUnjudgedConceptIsNotJudged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		AuthorityLimits: []string{"owner-approval-required"}}}
	report := ValidateModel(model)
	for _, r := range report.NotCoveredReasons {
		if r.Value == NotCoveredDisclosure && r.Reason != NotCoveredReasonNotJudged {
			t.Fatalf("disclosure reason = %q, want %q", r.Reason, NotCoveredReasonNotJudged)
		}
	}
	// The declaration itself is carried, not dropped.
	if report.AuthorityLimits == nil && len(model.DataElements[0].AuthorityLimits) > 0 {
		t.Fatalf("the declarable field was lost")
	}
}

// Runtime use is the mixed one: the document part is judged (unusedData), the
// application part is not. It must not be reported as either pure extreme.
func TestRuntimeUseIsPartiallyJudged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	report := ValidateModel(model)
	for _, r := range report.NotCoveredReasons {
		if r.Value != NotCoveredRuntimeUse {
			continue
		}
		if r.Reason != NotCoveredReasonPartiallyJudged {
			t.Fatalf("runtime-use reason = %q, want %q", r.Reason, NotCoveredReasonPartiallyJudged)
		}
	}
	// The judged half is visible: the element has no declared reference.
	if len(report.UnusedData) == 0 {
		t.Fatalf("the judged half produced no statement: %+v", report.UnusedData)
	}
}

// The reasons are the closed set, so a caller may branch on them.
func TestNotCoveredReasonsAreAClosedSet(t *testing.T) {
	allowed := map[string]bool{
		NotCoveredReasonNotRepresentable: true,
		NotCoveredReasonNotJudged:        true,
		NotCoveredReasonPartiallyJudged:  true,
	}
	for _, r := range notCoveredReasonsAlways {
		if !allowed[r.Reason] {
			t.Fatalf("%q has a reason outside the closed set: %q", r.Value, r.Reason)
		}
	}
	// Both lists stay in step, which is what lets a caller zip them.
	if len(notCoveredReasonsAlways) != len(notCoveredAlways) {
		t.Fatalf("lists have different lengths")
	}
	for i, value := range notCoveredAlways {
		if notCoveredReasonsAlways[i].Value != value {
			t.Fatalf("position %d: %q vs %q", i, notCoveredReasonsAlways[i].Value, value)
		}
	}
}

// Adding the new field does not change the existing field or the verdict, so
// callers reading `notCovered` alone see the same document.
func TestNotCoveredReasonsLeaveExistingFieldsUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	report := ValidateModel(model)
	if !report.OK || report.OKScope != "structural-diagnostics-only" {
		t.Fatalf("verdict changed: ok=%v scope=%q", report.OK, report.OKScope)
	}
	if len(report.NotCovered) != 4 {
		t.Fatalf("notCovered was changed: %+v", report.NotCovered)
	}
	for i, value := range notCoveredAlways {
		if report.NotCovered[i] != value {
			t.Fatalf("notCovered order changed at %d", i)
		}
	}
}
