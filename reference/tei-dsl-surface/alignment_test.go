package dslsurface

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// The implementation names this reference carries for the shipped checks are
// the product's own names. The test proves it against BuiltinImplementations,
// so a rename here is caught as drift rather than discovered at evaluation.
// referenceOnlyNames are implementation names this reference carries that the
// product does not ship. They are the Reference-only aggregates (D6 keeps them
// reference-local), the reference-only date alias, and the stock fixture's own
// implementation name. The guard reads every name the evaluator can look up,
// so a new name added to a reference map cannot slip past it.
var referenceOnlyNames = map[string]bool{
	"tei.number.sum-at-most":   true,
	"tei.number.mean-at-most":  true,
	"tei.number.min-at-least":  true,
	"tei.number.max-at-most":   true,
	"tei.number.count-at-most": true,
	"tei.any.distinct-at-most": true,
	"sales.sum-at-most":        true,
	"stock.at_most_limit":      true,
	"tei.date.not_after":       true,
}

func referenceNameProblem(name string, builtin, referenceOnly map[string]bool) bool {
	return !builtin[name] && !referenceOnly[name]
}

func TestReferenceImplementationNamesMatchProductBuiltins(t *testing.T) {
	builtin := map[string]bool{}
	for _, impl := range validationeval.BuiltinImplementations() {
		builtin[impl.ID] = true
	}
	names := ReferenceImplementationNames()
	if len(names) == 0 {
		t.Fatalf("the reference exposes no implementation names")
	}
	var problems []string
	for name := range names {
		if referenceNameProblem(name, builtin, referenceOnlyNames) {
			problems = append(problems, name)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("reference implementation names neither shipped nor explicitly reference-only: %v", problems)
	}
	for name := range referenceOnlyNames {
		if builtin[name] {
			t.Fatalf("%q is now a product builtin; the reference-only classification is stale", name)
		}
	}
}

// The guard is exercised with synthetic names: a name neither shipped nor
// reference-only is reported, while a shipped name and an allowed reference-only
// name pass. This is how the guard is shown to fire, not merely to exist.
func TestReferenceNameGuardFires(t *testing.T) {
	builtin := map[string]bool{"tei.number.within": true}
	referenceOnly := map[string]bool{"tei.number.sum-at-most": true}
	if referenceNameProblem("tei.number.within", builtin, referenceOnly) {
		t.Fatalf("a shipped name was reported")
	}
	if referenceNameProblem("tei.number.sum-at-most", builtin, referenceOnly) {
		t.Fatalf("an allowed reference-only name was reported")
	}
	if !referenceNameProblem("tei.example.unknown", builtin, referenceOnly) {
		t.Fatalf("an unknown name was not reported")
	}
} // The product's selection resolver accepts a shipped name and refuses an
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
