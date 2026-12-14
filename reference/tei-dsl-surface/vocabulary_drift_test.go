package dslsurface

import (
	"testing"

	"tei/internal/semantic/validationeval"
)

// vocabularyProblems classifies every id into carried or deliberately not
// carried and returns the ids that are neither, plus the ids classified as not
// carried while the reference carries them. It is separate from the live
// registry so the detection itself can be exercised with synthetic ids: a drift
// guard that has never been shown to fire is only a hope.
func vocabularyProblems(ids []string, carried func(string) bool, notCarried map[string]bool) (unclassified, stale []string) {
	for _, id := range ids {
		if carried(id) {
			if notCarried[id] {
				stale = append(stale, id)
			}
			continue
		}
		if !notCarried[id] {
			unclassified = append(unclassified, id)
		}
	}
	return unclassified, stale
}

// The product registry grows over time (#7154 added the existential duals,
// #6485 the typed predicates, and so on). This reference is a minimal片, not a
// full port, so it carries only a subset of the product builtins. To keep that
// boundary honest rather than silently drifting, every product builtin must be
// either carried by the reference (present in referenceOperators,
// rowReferenceOperators or presenceReferenceOperators) or explicitly classified
// as not carried below. A new product builtin that is neither fails this test
// until someone classifies it: carry it, or mark it as a deliberate scope
// decision.
func TestProductBuiltinVocabularyIsClassified(t *testing.T) {
	// Product builtins the minimal reference does not carry. This is the
	// documented scope boundary, not an oversight: the reference carries every
	// shipped builtin now, so this list is empty; it stays as the place a later
	// scope decision is recorded.
	notCarried := map[string]bool{}

	ids := make([]string, 0, len(validationeval.BuiltinImplementations()))
	for _, impl := range validationeval.BuiltinImplementations() {
		ids = append(ids, impl.ID)
	}
	carried := func(id string) bool {
		_, perRecord := referenceOperators[id]
		_, rowScoped := rowReferenceOperators[id]
		_, presence := presenceReferenceOperators[id]
		return perRecord || rowScoped || presence
	}
	unclassified, stale := vocabularyProblems(ids, carried, notCarried)
	if len(stale) > 0 {
		t.Fatalf("%q is carried but also listed as not carried; remove the stale classification", stale[0])
	}
	if len(unclassified) > 0 {
		t.Fatalf("product builtin %q is neither carried nor classified; carry it or add it to the not-carried scope list", unclassified[0])
	}
	if len(ids) == 0 {
		t.Fatalf("the product registry is empty; the vocabulary check is not covering anything")
	}
}

// The detection is exercised with synthetic ids: an unknown builtin is reported,
// a stale classification is reported, and a clean set passes. The live registry
// cannot be made to grow here, so this is the only way to show the guard fires.
func TestVocabularyDriftDetectionFires(t *testing.T) {
	carried := func(id string) bool { return id == "tei.example.carried" }

	unclassified, stale := vocabularyProblems(
		[]string{"tei.example.carried", "tei.example.new-builtin"},
		carried, map[string]bool{},
	)
	if len(unclassified) != 1 || unclassified[0] != "tei.example.new-builtin" {
		t.Fatalf("unclassified = %v, want the synthetic builtin", unclassified)
	}
	if len(stale) != 0 {
		t.Fatalf("stale = %v, want none", stale)
	}

	unclassified, stale = vocabularyProblems(
		[]string{"tei.example.carried"},
		carried, map[string]bool{"tei.example.carried": true},
	)
	if len(unclassified) != 0 {
		t.Fatalf("unclassified = %v, want none", unclassified)
	}
	if len(stale) != 1 || stale[0] != "tei.example.carried" {
		t.Fatalf("stale = %v, want the carried-but-classified id", stale)
	}

	unclassified, stale = vocabularyProblems(
		[]string{"tei.example.carried"},
		carried, map[string]bool{},
	)
	if len(unclassified) != 0 || len(stale) != 0 {
		t.Fatalf("clean set reported unclassified=%v stale=%v", unclassified, stale)
	}
}
