package dslsurface

import (
	"testing"

	"tei/internal/semantic/validationeval"
)

// The product registry grows over time (#7154 added the existential duals,
// #6485 the typed predicates, and so on). This reference is a minimal片, not a
// full port, so it carries only a subset of the product builtins. To keep that
// boundary honest rather than silently drifting, every product builtin must be
// either carried by the reference (present in referenceOperators or
// rowReferenceOperators) or explicitly classified as not carried below. A new
// product builtin that is neither fails this test until someone classifies it:
// carry it, or add it to the not-carried list as a deliberate scope decision.
func TestProductBuiltinVocabularyIsClassified(t *testing.T) {
	// Product builtins the minimal reference does not carry. This is the
	// documented scope boundary, not an oversight: the reference demonstrates
	// the common foundation with a representative subset (number/text/any
	// per-record and row-scoped forms plus the existential duals), and does not
	// port the day/presence/truth families or the remaining one-sided forms.
	notCarried := map[string]bool{
		"tei.any.different-from":        true,
		"tei.any.same-as":               true,
		"tei.day.before":                true,
		"tei.day.every-not-after":       true,
		"tei.day.every-not-before":      true,
		"tei.day.not-after":             true,
		"tei.day.not-before":            true,
		"tei.day.some-after":            true,
		"tei.day.some-before":           true,
		"tei.number.at-least":           true,
		"tei.number.at-most":            true,
		"tei.number.every-at-least":     true,
		"tei.number.every-non-negative": true,
		"tei.number.every-non-zero":     true,
		"tei.number.non-zero":           true,
		"tei.number.some-negative":      true,
		"tei.number.some-zero":          true,
		"tei.presence.every-absent":     true,
		"tei.presence.every-present":    true,
		"tei.presence.is-absent":        true,
		"tei.presence.is-present":       true,
		"tei.presence.some-absent":      true,
		"tei.presence.some-present":     true,
		"tei.text.at-most-length":       true,
		"tei.text.every-same-as":        true,
		"tei.text.same-as":              true,
		"tei.text.some-different-from":  true,
		"tei.text.some-empty":           true,
		"tei.truth.every-is-false":      true,
		"tei.truth.every-is-true":       true,
		"tei.truth.is-false":            true,
		"tei.truth.is-true":             true,
		"tei.truth.some-is-false":       true,
		"tei.truth.some-is-true":        true,
	}
	carried := 0
	for _, impl := range validationeval.BuiltinImplementations() {
		_, perRecord := referenceOperators[impl.ID]
		_, rowScoped := rowReferenceOperators[impl.ID]
		if perRecord || rowScoped {
			carried++
			if notCarried[impl.ID] {
				t.Fatalf("%q is carried but also listed as not carried; remove the stale classification", impl.ID)
			}
			continue
		}
		if !notCarried[impl.ID] {
			t.Fatalf("product builtin %q is neither carried nor classified; carry it or add it to the not-carried scope list", impl.ID)
		}
	}
	if carried == 0 {
		t.Fatalf("the reference carries no product builtin; the vocabulary check is not covering anything")
	}
}
