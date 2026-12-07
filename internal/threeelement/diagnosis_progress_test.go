package threeelement

import (
	"encoding/json"
	"testing"
)

// Comparing two diagnosis reports answers what a fix achieved. These expectations
// are written from the three facts a developer needs after an edit — what went
// away, what stayed, what appeared — not from the function's output.

// Fixing the only finding reports it as fixed and the model as sound afterwards.
func TestDiagnosisProgressReportsAFixedFinding(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "number"}},
	}}

	comparison := CompareDiagnoses(before, after)
	if comparison.Fixed != 1 {
		t.Fatalf("fixed = %d, want 1: %+v", comparison.Fixed, comparison.Progress)
	}
	if comparison.Remaining != 0 || comparison.Introduced != 0 {
		t.Fatalf("remaining = %d, introduced = %d, want 0 each",
			comparison.Remaining, comparison.Introduced)
	}
	// A warning does not make the model structurally unsound: `ok` is about errors.
	// What must hold is that the finding went away, which the fixed count states.
	// (The earlier version of this test asserted BeforeOK was false and was wrong:
	// UNKNOWN_ATTRIBUTE_TYPE is a warning.)
	if !comparison.AfterOK {
		t.Fatalf("the fixed model is not reported as sound")
	}
	// The fixed finding keeps the earlier next action, so a reader sees what was
	// done.
	for _, progress := range comparison.Progress {
		if progress.Kind != DiagnosisProgressFixed {
			continue
		}
		if progress.NextAction == "" {
			t.Fatalf("a fixed finding states no next action")
		}
		if progress.Code != "UNKNOWN_ATTRIBUTE_TYPE" {
			t.Fatalf("fixed code = %q", progress.Code)
		}
	}
}

// An edit that changes nothing about a finding reports it as remaining, not fixed.
func TestDiagnosisProgressReportsARemainingFinding(t *testing.T) {
	build := func() ThreeElementModel {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{
			ID: "order", Name: "Order",
			Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
		}}
		return model
	}
	comparison := CompareDiagnoses(build(), build())
	if comparison.Remaining != 1 {
		t.Fatalf("remaining = %d, want 1: %+v", comparison.Remaining, comparison.Progress)
	}
	if comparison.Fixed != 0 || comparison.Introduced != 0 {
		t.Fatalf("fixed = %d, introduced = %d, want 0 each",
			comparison.Fixed, comparison.Introduced)
	}
}

// An edit can fix one finding and introduce another. The report names both, so a
// smaller count is never mistaken for progress.
func TestDiagnosisProgressNamesFixAndIntroductionTogether(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "number"}},
	}}
	after.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	comparison := CompareDiagnoses(before, after)
	if comparison.Fixed != 1 || comparison.Introduced != 1 {
		t.Fatalf("fixed = %d, introduced = %d, want 1 each: %+v",
			comparison.Fixed, comparison.Introduced, comparison.Progress)
	}
	// One fixed and one introduced leaves the count the same, and the report does
	// not present that as no change.
	if comparison.Remaining != 0 {
		t.Fatalf("remaining = %d, want 0", comparison.Remaining)
	}
	// The two are distinguishable by kind.
	seen := map[string]bool{}
	for _, progress := range comparison.Progress {
		seen[progress.Kind] = true
	}
	if !seen[DiagnosisProgressFixed] || !seen[DiagnosisProgressIntroduced] {
		t.Fatalf("the two kinds are not both present: %+v", comparison.Progress)
	}
}

// Rewording a message is not a fix: the comparison is by code and subjects.
// Rewording a message is not a fix. The identity is code plus resolved subjects; the
// message is prose the projection only forwards. This test changes the declared type
// from one unknown spelling to another, which rewords the diagnostic's message (it
// quotes the type) while leaving the code and the subjects identical — so the finding
// must still be reported as remaining, not as fixed-and-introduced.
//
// The earlier version of this test compared a model with itself, so it never reworded
// anything: it passed on the same vacuity the severity test had.
func TestDiagnosisProgressIgnoresAMessageRewording(t *testing.T) {
	build := func(t *testing.T, declaredType string) ThreeElementModel {
		t.Helper()
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{
			ID: "order", Name: "Order",
			Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: declaredType}},
		}}
		return model
	}
	before := build(t, "not-a-type")
	after := build(t, "also-bad")

	// The messages really do differ, so the identity must be what decides.
	beforeReport := DiagnoseModel(before)
	afterReport := DiagnoseModel(after)
	if len(beforeReport.Diagnoses) != 1 || len(afterReport.Diagnoses) != 1 {
		t.Fatalf("each side must produce exactly one finding, got %d and %d",
			len(beforeReport.Diagnoses), len(afterReport.Diagnoses))
	}
	if beforeReport.Diagnoses[0].Message == afterReport.Diagnoses[0].Message {
		t.Fatalf("the two messages are identical, so this test does not reword anything: %q",
			beforeReport.Diagnoses[0].Message)
	}

	comparison := CompareDiagnoses(before, after)
	if comparison.Fixed != 0 || comparison.Introduced != 0 {
		t.Fatalf("a reworded finding is reported as fixed=%d introduced=%d; it is one finding",
			comparison.Fixed, comparison.Introduced)
	}
	if comparison.Remaining != 1 {
		t.Fatalf("remaining = %d, want 1: the finding is still there", comparison.Remaining)
	}
}

// The counts are derived from the progress list, so they cannot disagree.
func TestDiagnosisProgressCountsAreDerived(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{
		{ID: "a", Name: "A", Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "bad"}}},
	}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{
		{ID: "b", Name: "B", Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "also-bad"}}},
	}

	comparison := CompareDiagnoses(before, after)
	sum := comparison.Fixed + comparison.Remaining + comparison.Introduced
	if sum != len(comparison.Progress) {
		t.Fatalf("counts sum to %d, list has %d", sum, len(comparison.Progress))
	}
}

// Two models with the same findings produce an empty comparison, and it says what
// empty does not mean.
func TestDiagnosisProgressEmptyComparisonIsExplicit(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	comparison := CompareDiagnoses(model, model)
	if len(comparison.Progress) != 0 {
		t.Fatalf("two sound models reported %d difference(s)", len(comparison.Progress))
	}
	if comparison.EmptyMeans == "" {
		t.Fatalf("an empty comparison carries no statement about what it means")
	}
	if !comparison.BeforeOK || !comparison.AfterOK {
		t.Fatalf("a sound model is not reported as sound")
	}

	encoded, err := json.Marshal(comparison)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["progress"].([]any)
	if !ok || len(list) != 0 {
		t.Fatalf("progress is %v, want an empty array", decoded["progress"])
	}
}

// The vocabulary is closed and every emitted kind is a member.
func TestDiagnosisProgressKindsAreClosedAndEmitted(t *testing.T) {
	published := map[string]bool{}
	for _, kind := range DiagnosisProgressKinds() {
		published[kind] = true
	}
	if len(published) != 3 {
		t.Fatalf("DiagnosisProgressKinds has %d values, want 3", len(published))
	}
	// The three words a reader acts on, named by their literals so a rename is a
	// visible change to the vocabulary rather than a silent one.
	if DiagnosisProgressFixed != "fixed" {
		t.Fatalf("DiagnosisProgressFixed = %q", DiagnosisProgressFixed)
	}
	if DiagnosisProgressRemaining != "remaining" {
		t.Fatalf("DiagnosisProgressRemaining = %q", DiagnosisProgressRemaining)
	}
	if DiagnosisProgressIntroduced != "introduced" {
		t.Fatalf("DiagnosisProgressIntroduced = %q", DiagnosisProgressIntroduced)
	}

	// Before: a dangling relation on `a` (will be fixed) and a note attribute with
	// a warning that stays. After: the relation resolves, the note warning remains,
	// and an operation naming a missing Data element appears.
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{
		{ID: "a", Name: "A",
			Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "bad"}},
			Relations:  []DataRelation{{ID: "r", TargetID: "ghost", Kind: "many-to-one"}}},
	}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{
		{ID: "a", Name: "A",
			Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "bad"}},
			Relations:  []DataRelation{{ID: "r", TargetID: "c", Kind: "many-to-one"}}},
		{ID: "c", Name: "C"},
	}
	after.FunctionElements = []FunctionElement{{ID: "f", Name: "F",
		Operations: []FunctionOperation{{DataID: "nowhere", Operations: "C"}}}}

	comparison := CompareDiagnoses(before, after)
	seen := map[string]bool{}
	for _, progress := range comparison.Progress {
		if !published[progress.Kind] {
			t.Errorf("emitted kind %q is not in DiagnosisProgressKinds()", progress.Kind)
		}
		seen[progress.Kind] = true
	}
	// The comparison must emit all three: a remaining attribute-type finding, a
	// fixed relation finding, and an introduced operation-target finding.
	for _, kind := range DiagnosisProgressKinds() {
		if !seen[kind] {
			t.Errorf("published kind %q is never emitted: %+v", kind, comparison.Progress)
		}
	}
}

// The comparison states what it does not judge.
func TestDiagnosisProgressStatesItsLimits(t *testing.T) {
	comparison := CompareDiagnoses(NewThreeElementModel("a", "A"), NewThreeElementModel("b", "B"))
	published := DiagnosisProgressNotCoveredValues()
	if len(comparison.NotCovered) != len(published) {
		t.Fatalf("notCovered = %v, want %d values", comparison.NotCovered, len(published))
	}
	for _, want := range published {
		found := false
		for _, stated := range comparison.NotCovered {
			if stated == want {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered does not name %q", want)
		}
	}
	// The three claims that matter, named by their literals.
	if DiagnosisProgressNotCoveredBetterModel != "model-quality" {
		t.Fatalf("unexpected better-model limit %q", DiagnosisProgressNotCoveredBetterModel)
	}
	if DiagnosisProgressNotCoveredIntent != "the-developers-intent" {
		t.Fatalf("unexpected intent limit %q", DiagnosisProgressNotCoveredIntent)
	}
	if DiagnosisProgressNotCoveredSourceEdit != "the-edit-itself" {
		t.Fatalf("unexpected source-edit limit %q", DiagnosisProgressNotCoveredSourceEdit)
	}
	if DiagnosisProgressNotCoveredRuntime != "runtime-state" {
		t.Fatalf("unexpected runtime limit %q", DiagnosisProgressNotCoveredRuntime)
	}
	if len(comparison.AuthorityLimits) == 0 {
		t.Fatalf("the comparison states no authority limit")
	}
}

// The comparison's own document version is pinned by its literal.
func TestDiagnosisProgressDocumentVersionIsPinned(t *testing.T) {
	comparison := CompareDiagnoses(NewThreeElementModel("a", "A"), NewThreeElementModel("b", "B"))
	if comparison.SchemaVersion != "tei.three-element.diagnosis-progress/v0" {
		t.Fatalf("schemaVersion = %q", comparison.SchemaVersion)
	}
}

// A finding's severity cannot differ between two models: every diagnostic code is
// emitted with a fixed severity, so the comparison has no severity-change case to
// report. This test states that fact rather than pretending to exercise a branch —
// the earlier version of it was named for a severity change and passed on an
// unedited model, which is exactly the kind of test that guards nothing.
func TestDiagnosisProgressHasNoSeverityChangeCase(t *testing.T) {
	// The same code on both sides is reported as remaining, never as a severity change,
	// because its severity is fixed at emission.
	build := func() ThreeElementModel {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{{
			ID: "order", Name: "Order",
			Relations: []DataRelation{{ID: "r", TargetID: "ghost"}},
		}}
		return model
	}
	comparison := CompareDiagnoses(build(), build())
	if comparison.Remaining != len(comparison.Progress) {
		t.Fatalf("an unedited model must report every finding as remaining")
	}
	// No progress entry may claim a severity changed, because the vocabulary has no
	// such kind and the data cannot produce one.
	for _, progress := range comparison.Progress {
		if containsStr(progress.NextAction, "severity changed") {
			t.Fatalf("a progress entry claims a severity change: %+v", progress)
		}
	}
	// And the vocabulary is exactly the three cases the data can produce.
	if len(DiagnosisProgressKinds()) != 3 {
		t.Fatalf("DiagnosisProgressKinds has %d values", len(DiagnosisProgressKinds()))
	}
}

// Comparing does not modify either model.
func TestDiagnosisProgressLeavesTheModelsUnchanged(t *testing.T) {
	before := NewThreeElementModel("a", "A")
	before.DataElements = []DataElement{{ID: "x", Name: "X",
		Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "bad"}}}}
	after := NewThreeElementModel("a", "A")
	after.DataElements = []DataElement{{ID: "x", Name: "X",
		Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "text"}}}}

	beforeFingerprint := ModelFingerprint(before)
	afterFingerprint := ModelFingerprint(after)
	CompareDiagnoses(before, after)
	if got := ModelFingerprint(before); got != beforeFingerprint {
		t.Fatalf("the before model changed")
	}
	if got := ModelFingerprint(after); got != afterFingerprint {
		t.Fatalf("the after model changed")
	}
}
