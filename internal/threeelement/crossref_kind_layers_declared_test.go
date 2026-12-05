package threeelement

import (
	"strings"
	"testing"
)

// The positive case has to state the pairs independently of the map it checks.
// Iterating `crossReferenceKindLayers` and validating each entry proves only
// that the map agrees with itself: I rewrote every pair to data/data and the
// suite still passed, so a Kind could stop distinguishing
// business-to-function from function-to-data without any test noticing.
//
// These expectations are written out from the closed vocabulary the method
// contract states, and the map must match them.
func TestCrossReferenceKindLayersAreTheDeclaredPairs(t *testing.T) {
	want := map[string]struct{ from, to string }{
		"business-to-function": {"business", "function"},
		"function-to-data":     {"function", "data"},
		"data-to-data":         {"data", "data"},
		"business-to-data":     {"business", "data"},
	}
	// The Kind set and the layer map have to cover the same names: a Kind in
	// one and not the other is either a missing pair (the check cannot judge it)
	// or dead data.
	for _, kind := range crossReferenceKindList {
		pair, ok := crossReferenceKindLayers[kind]
		if !ok {
			t.Errorf("kind %q is declared but has no layer pair, so Validate cannot judge its endpoints", kind)
			continue
		}
		w, ok := want[kind]
		if !ok {
			t.Errorf("kind %q has a layer pair but this test states none; state it from the contract", kind)
			continue
		}
		if pair.from != w.from || pair.to != w.to {
			t.Errorf("kind %q connects %s to %s, want %s to %s", kind, pair.from, pair.to, w.from, w.to)
		}
	}
	for kind := range crossReferenceKindLayers {
		if _, ok := crossReferenceKinds[kind]; !ok {
			t.Errorf("kind %q has a layer pair but is not in the declared vocabulary", kind)
		}
	}
	if len(crossReferenceKindLayers) != len(want) {
		t.Errorf("the map has %d pair(s), the contract states %d", len(crossReferenceKindLayers), len(want))
	}
}

// A Kind whose endpoints name other layers is an error, and the message names
// both declarations so a reader can see which one to change. A check that
// refused every reference would satisfy a code-only assertion, so this also
// requires the message to carry the Kind and both endpoint layers.
func TestCrossReferenceKindContradictionNamesBothDeclarations(t *testing.T) {
	model := ThreeElementModel{
		ModelID:          "crossref-kind-message",
		Name:             "Cross-ref kind message",
		DataElements:     []DataElement{{ID: "d1", Name: "D1"}},
		FunctionElements: []FunctionElement{{ID: "f1", Name: "F1", Description: "a function"}},
		CrossReferences: []CrossReference{{
			ID: "x1", Kind: "business-to-function",
			FromKind: "function", FromID: "f1", ToKind: "data", ToID: "d1",
		}},
	}
	report := ValidateModel(model)
	message := ""
	for _, diag := range report.Diagnostics {
		if diag.Code == "CROSS_REF_KIND_CONTRADICTS_ENDPOINTS" {
			message = diag.Message
		}
	}
	if message == "" {
		t.Fatalf("no CROSS_REF_KIND_CONTRADICTS_ENDPOINTS diagnostic; got %+v", report.Diagnostics)
	}
	for _, fragment := range []string{"business-to-function", "function", "data"} {
		if !strings.Contains(message, fragment) {
			t.Errorf("the message does not name %q: %q", fragment, message)
		}
	}
}
