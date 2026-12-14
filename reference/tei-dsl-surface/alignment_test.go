package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// The implementation names this reference carries for the shipped checks are
// the product's own names. The test proves it against BuiltinImplementations,
// so a rename here is caught as drift rather than discovered at evaluation.
func TestReferenceImplementationNamesMatchProductBuiltins(t *testing.T) {
	builtin := map[string]bool{}
	for _, impl := range validationeval.BuiltinImplementations() {
		builtin[impl.ID] = true
	}
	for _, name := range []string{
		"tei.number.non-negative",
		"tei.number.within",
		"tei.number.every-at-most",
		"tei.number.every-within",
		"tei.number.some-above",
		"tei.number.some-below",
		"tei.number.some-outside",
		"tei.text.non-empty",
		"tei.text.every-non-empty",
		"tei.any.every-same-as",
		"tei.any.some-same-as",
	} {
		if !builtin[name] {
			t.Fatalf("reference implementation %q is not a product builtin", name)
		}
	}
}

// The product's selection resolver accepts a shipped name and refuses an
// unavailable one and a duplicate selection. Those are the same three facts
// this reference reports, with the product's error vocabulary.
func TestProductSelectionVocabularyMatchesTheReference(t *testing.T) {
	available := validationeval.BuiltinImplementations()
	called := func(validationeval.ImplementationCall) {}

	ok := []validationeval.ImplementationSelection{{Operator: "sales.op", Implementation: "tei.number.non-negative"}}
	if _, err := validationeval.ResolveImplementations(ok, available, called); err != nil {
		t.Fatalf("shipped selection refused: %v", err)
	}

	unavailable := []validationeval.ImplementationSelection{{Operator: "sales.op", Implementation: "tei.number.sum-at-most"}}
	if _, err := validationeval.ResolveImplementations(unavailable, available, called); err == nil ||
		!strings.Contains(err.Error(), "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE") {
		t.Fatalf("unavailable selection err = %v", err)
	}

	duplicate := []validationeval.ImplementationSelection{
		{Operator: "sales.op", Implementation: "tei.number.non-negative"},
		{Operator: "sales.op", Implementation: "tei.number.within"},
	}
	if _, err := validationeval.ResolveImplementations(duplicate, available, called); err == nil ||
		!strings.Contains(err.Error(), "TEI_OPERATOR_IMPLEMENTATION_AMBIGUOUS") {
		t.Fatalf("duplicate selection err = %v", err)
	}
}

// The demo fixture selects a shipped implementation, so the same source could
// be read by the product side without renaming the implementation.
func TestDemoFixtureSelectsAShippedImplementation(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	if got := w.Implementations["sales.non_negative"]; got != "tei.number.non-negative" {
		t.Fatalf("selection = %q", got)
	}
}
